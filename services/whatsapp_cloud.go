package services

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/httpclient"
	"go.laravel.com/storage"
)

const (
	WhatsAppMaxMediaBytes      = 10_485_760
	WhatsAppMaxAudioBytes      = 2 * 1024 * 1024
	WhatsAppMaxTextChunkLength = 3_800
	WhatsAppDefaultAPIVersion  = "v25.0"
	defaultGraphBaseURL        = "https://graph.facebook.com"
)

type whatsAppMimeSpec struct {
	Ext  string
	Kind string // "image", "document", or "audio"
}

var whatsAppAllowedMimeMap = map[string]whatsAppMimeSpec{
	"image/jpeg":      {Ext: "jpg", Kind: "image"},
	"image/png":       {Ext: "png", Kind: "image"},
	"image/webp":      {Ext: "webp", Kind: "image"},
	"application/pdf": {Ext: "pdf", Kind: "document"},
	"text/csv":        {Ext: "csv", Kind: "document"},
	"text/plain":      {Ext: "txt", Kind: "document"},
	"audio/ogg":       {Ext: "ogg", Kind: "audio"},
	"audio/mpeg":      {Ext: "mp3", Kind: "audio"},
	"audio/mp4":       {Ext: "m4a", Kind: "audio"},
	"audio/aac":       {Ext: "aac", Kind: "audio"},
	"audio/amr":       {Ext: "amr", Kind: "audio"},
}

var (
	waNonDigitPattern    = regexp.MustCompile(`\D+`)
	waCodeBlockPattern   = regexp.MustCompile("(?s)(```.*?```)")
	waHeadingPattern     = regexp.MustCompile(`(?m)^#{1,6}\s+(.+)$`)
	waBoldPattern        = regexp.MustCompile(`\*\*(.+?)\*\*`)
	waInlineNairaPattern = regexp.MustCompile("`(₦[^`\\n]+)`")
	waWhitespacePattern  = regexp.MustCompile(`\s+`)
)

type WhatsAppConfig struct {
	Enabled                      bool
	AccessToken                  string
	PhoneNumberID                string
	VerifyToken                  string
	AppSecret                    string
	DisplayPhone                 string
	APIVersion                   string
	NotificationTemplate         string
	NotificationTemplateLanguage string
	GraphBaseURL                 string
	VoiceRepliesEnabled          bool
}

type WhatsAppReplyButton struct {
	ID    string
	Title string
}

type WhatsAppListRow struct {
	ID          string
	Title       string
	Description string
}

type WhatsAppMediaPayload struct {
	Bytes []byte
	Mime  string
	Ext   string
	Kind  string
}

type WhatsAppDownloadedMedia struct {
	Path string
	Mime string
	Kind string
	Name string
}

// WhatsAppAPIError reports an error returned by the Meta WhatsApp Cloud API.
type WhatsAppAPIError struct {
	Status int
	Code   int
	Msg    string
}

func (e *WhatsAppAPIError) Error() string {
	return e.Msg
}

type WhatsappCloudClient struct {
	config WhatsAppConfig
}

func NewWhatsappCloudClient(cfg WhatsAppConfig) *WhatsappCloudClient {
	return &WhatsappCloudClient{config: cfg}
}

// ResolveWhatsAppSenderID extracts a digits-only phone number or trimmed BSUID from an inbound webhook message.
func ResolveWhatsAppSenderID(message map[string]any) string {
	if from, ok := message["from"].(string); ok {
		digits := waNonDigitPattern.ReplaceAllString(from, "")
		if digits != "" {
			return digits
		}
	}
	if fromUserID, ok := message["from_user_id"].(string); ok {
		return strings.TrimSpace(fromUserID)
	}
	return ""
}

// VerifyWhatsAppWebhookSignature checks Meta's X-Hub-Signature-256 header using constant-time HMAC-SHA256 comparison.
func VerifyWhatsAppWebhookSignature(rawBody []byte, signatureHeader, appSecret string) bool {
	if appSecret == "" || signatureHeader == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

// VerifyWhatsAppWebhookChallenge validates Meta's webhook subscription verification challenge.
func VerifyWhatsAppWebhookChallenge(mode, verifyToken, expectedToken string) bool {
	return mode == "subscribe" &&
		expectedToken != "" &&
		subtle.ConstantTimeCompare([]byte(expectedToken), []byte(verifyToken)) == 1
}

// SendText sends a text message, splitting content safely on UTF-8 rune boundaries at 3800 characters.
func (c *WhatsappCloudClient) SendText(ctx context.Context, toWaID, body string) error {
	for _, chunk := range splitWhatsAppText(body) {
		payload := map[string]any{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"type":              "text",
			"text": map[string]any{
				"preview_url": false,
				"body":        chunk,
			},
		}
		applyWhatsAppRecipient(payload, toWaID)
		if err := c.postMessage(ctx, payload); err != nil {
			return err
		}
	}
	return nil
}

// SendReaction reacts to a WhatsApp message with an emoji.
func (c *WhatsappCloudClient) SendReaction(ctx context.Context, toWaID, messageID, emoji string) error {
	if messageID == "" || emoji == "" {
		return nil
	}
	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "reaction",
		"reaction": map[string]any{
			"message_id": messageID,
			"emoji":      emoji,
		},
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// SendReplyButtons sends an interactive message with up to 3 reply buttons.
func (c *WhatsappCloudClient) SendReplyButtons(
	ctx context.Context,
	toWaID string,
	body string,
	buttons []WhatsAppReplyButton,
	header string,
	footer string,
) error {
	if len(buttons) > 3 {
		buttons = buttons[:3]
	}
	formatted := make([]map[string]any, 0, len(buttons))
	for _, button := range buttons {
		formatted = append(formatted, map[string]any{
			"type": "reply",
			"reply": map[string]any{
				"id":    sanitizeWhatsAppInlineText(button.ID, 256),
				"title": sanitizeWhatsAppInlineText(button.Title, 20),
			},
		})
	}

	interactive := withWhatsAppInteractiveChrome(map[string]any{
		"type":   "button",
		"body":   map[string]any{"text": limitWhatsAppRunes(strings.TrimSpace(body), 1021, "...")},
		"action": map[string]any{"buttons": formatted},
	}, header, footer)

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "interactive",
		"interactive":       interactive,
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// SendListMessage sends an interactive list message with up to 10 rows.
func (c *WhatsappCloudClient) SendListMessage(
	ctx context.Context,
	toWaID string,
	body string,
	buttonLabel string,
	sectionTitle string,
	rows []WhatsAppListRow,
	header string,
	footer string,
) error {
	if len(rows) > 10 {
		rows = rows[:10]
	}
	formatted := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		entry := map[string]any{
			"id":    sanitizeWhatsAppInlineText(row.ID, 200),
			"title": sanitizeWhatsAppInlineText(row.Title, 24),
		}
		if desc := sanitizeWhatsAppInlineText(row.Description, 72); desc != "" {
			entry["description"] = desc
		}
		formatted = append(formatted, entry)
	}

	interactive := withWhatsAppInteractiveChrome(map[string]any{
		"type": "list",
		"body": map[string]any{"text": limitWhatsAppRunes(strings.TrimSpace(body), 1021, "...")},
		"action": map[string]any{
			"button": sanitizeWhatsAppInlineText(buttonLabel, 20),
			"sections": []map[string]any{
				{
					"title": sanitizeWhatsAppInlineText(sectionTitle, 24),
					"rows":  formatted,
				},
			},
		},
	}, header, footer)

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "interactive",
		"interactive":       interactive,
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// UploadMedia uploads bytes to the WhatsApp Cloud Media API and returns the media ID.
func (c *WhatsappCloudClient) UploadMedia(ctx context.Context, data []byte, mimeType, filename string) (string, error) {
	uploadURL := c.graphURL("/" + url.PathEscape(c.config.PhoneNumberID) + "/media")

	res, err := httpclient.Token(c.config.AccessToken).
		Timeout(30*time.Second).
		Attach("file", httpclient.AttachData(data, filename).WithMime(mimeType)).
		Form(url.Values{
			"messaging_product": {"whatsapp"},
			"type":              {mimeType},
		}).
		Post(ctx, uploadURL)
	if err != nil {
		return "", fmt.Errorf("WhatsApp media upload failed: %w", err)
	}
	if res.Failed() {
		return "", &WhatsAppAPIError{
			Status: res.Status,
			Msg:    fmt.Sprintf("WhatsApp media upload failed with status %d", res.Status),
		}
	}

	var decoded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body, &decoded); err != nil || decoded.ID == "" {
		return "", fmt.Errorf("WhatsApp media upload did not return a media ID.")
	}

	return decoded.ID, nil
}

// SendAudio uploads audio bytes and sends them as a WhatsApp audio message.
// Voice-note presentation is enabled only for OGG/Opus payloads when voiceNote is true.
func (c *WhatsappCloudClient) SendAudio(ctx context.Context, toWaID string, data []byte, mimeType, filename string, voiceNote bool) error {
	mediaID, err := c.UploadMedia(ctx, data, mimeType, filename)
	if err != nil {
		return err
	}

	audio := map[string]any{
		"id": mediaID,
	}
	if voiceNote && strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "audio/ogg") {
		audio["voice"] = true
	}

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "audio",
		"audio":             audio,
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// SendDocument uploads a PDF document and sends it as a WhatsApp document message.
func (c *WhatsappCloudClient) SendDocument(ctx context.Context, toWaID string, data []byte, filename, caption string) error {
	return c.SendDocumentWithMime(ctx, toWaID, data, "application/pdf", filename, caption)
}

// SendDocumentWithMime uploads a document with the given MIME type and sends it as a WhatsApp document message.
func (c *WhatsappCloudClient) SendDocumentWithMime(ctx context.Context, toWaID string, data []byte, mimeType, filename, caption string) error {
	mediaID, err := c.UploadMedia(ctx, data, mimeType, filename)
	if err != nil {
		return err
	}

	document := map[string]any{
		"id":       mediaID,
		"filename": filename,
	}
	if trimmed := strings.TrimSpace(caption); trimmed != "" {
		document["caption"] = limitWhatsAppRunes(trimmed, 1021, "...")
	}

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "document",
		"document":          document,
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// SendTemplate sends a pre-approved Meta template message with optional body text parameters.
func (c *WhatsappCloudClient) SendTemplate(
	ctx context.Context,
	toWaID string,
	templateName string,
	languageCode string,
	bodyParameters []string,
) error {
	template := map[string]any{
		"name":     templateName,
		"language": map[string]any{"code": cmp.Or(languageCode, "en")},
	}
	if len(bodyParameters) > 0 {
		params := make([]map[string]any, 0, len(bodyParameters))
		for _, p := range bodyParameters {
			params = append(params, map[string]any{
				"type": "text",
				"text": sanitizeWhatsAppInlineText(p, 1024),
			})
		}
		template["components"] = []map[string]any{
			{
				"type":       "body",
				"parameters": params,
			},
		}
	}

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"type":              "template",
		"template":          template,
	}
	applyWhatsAppRecipient(payload, toWaID)
	return c.postMessage(ctx, payload)
}

// MarkAsRead sends a best-effort read receipt with Meta's typing indicator without surfacing errors.
func (c *WhatsappCloudClient) MarkAsRead(ctx context.Context, wamid string) {
	_ = c.postMessage(ctx, map[string]any{
		"messaging_product": "whatsapp",
		"status":            "read",
		"message_id":        wamid,
		"typing_indicator":  map[string]any{"type": "text"},
	})
}

// FormatForWhatsApp converts markdown headings/bold and inline Naira snippets to WhatsApp formatting.
func FormatForWhatsApp(text string) string {
	matches := waCodeBlockPattern.FindAllStringIndex(text, -1)
	if len(matches) == 0 {
		return formatWhatsAppSegment(text)
	}

	var out strings.Builder
	cursor := 0
	for _, span := range matches {
		if span[0] > cursor {
			out.WriteString(formatWhatsAppSegment(text[cursor:span[0]]))
		}
		block := text[span[0]:span[1]]
		out.WriteString(strings.ReplaceAll(block, "₦", "NGN "))
		cursor = span[1]
	}
	if cursor < len(text) {
		out.WriteString(formatWhatsAppSegment(text[cursor:]))
	}
	return out.String()
}

func formatWhatsAppSegment(segment string) string {
	converted := waHeadingPattern.ReplaceAllString(segment, "*$1*")
	converted = waBoldPattern.ReplaceAllString(converted, "*$1*")
	return waInlineNairaPattern.ReplaceAllString(converted, "*$1*")
}

// DownloadMediaBytes fetches metadata and binary content for a WhatsApp media ID.
// Returns (nil, nil) when the media MIME type is disallowed or exceeds WhatsAppMaxMediaBytes.
func (c *WhatsappCloudClient) DownloadMediaBytes(ctx context.Context, mediaID string) (*WhatsAppMediaPayload, error) {
	metaURL := c.graphURL("/" + url.PathEscape(mediaID))
	metaRes, err := httpclient.Token(c.config.AccessToken).
		Timeout(15*time.Second).
		Get(ctx, metaURL)
	if err != nil {
		return nil, fmt.Errorf("Failed to fetch WhatsApp media metadata: %w", err)
	}
	if metaRes.Failed() {
		return nil, &WhatsAppAPIError{
			Status: metaRes.Status,
			Msg:    "Failed to fetch WhatsApp media metadata.",
		}
	}

	var meta struct {
		URL      string `json:"url"`
		MimeType string `json:"mime_type"`
		FileSize *int64 `json:"file_size"`
	}
	if err := json.Unmarshal(metaRes.Body, &meta); err != nil {
		return nil, fmt.Errorf("Failed to fetch WhatsApp media metadata: %w", err)
	}

	mime := strings.ToLower(strings.TrimSpace(strings.Split(meta.MimeType, ";")[0]))
	spec, allowed := whatsAppAllowedMimeMap[mime]
	if meta.URL == "" || !allowed {
		return nil, nil
	}
	maxBytes := WhatsAppMaxMediaBytes
	if spec.Kind == "audio" {
		maxBytes = WhatsAppMaxAudioBytes
	}
	if meta.FileSize != nil && *meta.FileSize > int64(maxBytes) {
		return nil, nil
	}

	binRes, err := httpclient.Token(c.config.AccessToken).
		Timeout(30*time.Second).
		Get(ctx, meta.URL)
	if err != nil {
		return nil, fmt.Errorf("Failed to download WhatsApp media bytes: %w", err)
	}
	if binRes.Failed() {
		return nil, &WhatsAppAPIError{
			Status: binRes.Status,
			Msg:    "Failed to download WhatsApp media bytes.",
		}
	}
	if len(binRes.Body) > maxBytes {
		return nil, nil
	}

	return &WhatsAppMediaPayload{
		Bytes: binRes.Body,
		Mime:  mime,
		Ext:   spec.Ext,
		Kind:  spec.Kind,
	}, nil
}

// DownloadMedia downloads WhatsApp media and stores it on the farmwell_private disk.
func (c *WhatsappCloudClient) DownloadMedia(
	ctx context.Context,
	mediaID string,
	teamID int64,
	membershipID int64,
	preferredName string,
) (*WhatsAppDownloadedMedia, error) {
	payload, err := c.DownloadMediaBytes(ctx, mediaID)
	if err != nil || payload == nil {
		return nil, err
	}

	filename := newUUIDv7String() + "." + payload.Ext
	path := fmt.Sprintf("assistant-attachments/%d/%d/%s", teamID, membershipID, filename)

	if err := storage.Use("farmwell_private").Put(ctx, path, payload.Bytes); err != nil {
		return nil, fmt.Errorf("Failed to store WhatsApp media: %w", err)
	}

	name := filename
	if preferredName != "" {
		name = preferredName
	}

	return &WhatsAppDownloadedMedia{
		Path: path,
		Mime: payload.Mime,
		Kind: payload.Kind,
		Name: name,
	}, nil
}

func (c *WhatsappCloudClient) postMessage(ctx context.Context, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("WhatsApp Cloud API request encode failed: %w", err)
	}

	messagesURL := c.graphURL("/" + url.PathEscape(c.config.PhoneNumberID) + "/messages")
	res, err := httpclient.Token(c.config.AccessToken).
		Timeout(15*time.Second).
		Body(body, "application/json").
		Post(ctx, messagesURL)
	if err != nil {
		return fmt.Errorf("WhatsApp Cloud API request failed: %w", err)
	}

	if res.Failed() {
		var errBody struct {
			Error struct {
				Code      int    `json:"code"`
				Message   string `json:"message"`
				ErrorData struct {
					Details string `json:"details"`
				} `json:"error_data"`
			} `json:"error"`
		}
		_ = json.Unmarshal(res.Body, &errBody)
		var parts []string
		if errBody.Error.Message != "" {
			parts = append(parts, errBody.Error.Message)
		}
		if errBody.Error.ErrorData.Details != "" {
			parts = append(parts, errBody.Error.ErrorData.Details)
		}
		suffix := ""
		if len(parts) > 0 {
			suffix = ": " + strings.Join(parts, " — ")
		}

		return &WhatsAppAPIError{
			Status: res.Status,
			Code:   errBody.Error.Code,
			Msg:    fmt.Sprintf("WhatsApp Cloud API request failed with status %d%s", res.Status, suffix),
		}
	}

	return nil
}

func (c *WhatsappCloudClient) graphURL(path string) string {
	base := strings.TrimRight(cmp.Or(c.config.GraphBaseURL, defaultGraphBaseURL), "/")
	version := cmp.Or(c.config.APIVersion, WhatsAppDefaultAPIVersion)
	return base + "/" + version + path
}

func withWhatsAppInteractiveChrome(interactive map[string]any, header, footer string) map[string]any {
	if clean := sanitizeWhatsAppInlineText(header, 60); clean != "" {
		interactive["header"] = map[string]any{
			"type": "text",
			"text": clean,
		}
	}
	if clean := sanitizeWhatsAppInlineText(footer, 60); clean != "" {
		interactive["footer"] = map[string]any{
			"text": clean,
		}
	}
	return interactive
}

func applyWhatsAppRecipient(payload map[string]any, toWaID string) {
	if isAllDigits(toWaID) {
		payload["to"] = toWaID
		return
	}
	payload["recipient"] = toWaID
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func sanitizeWhatsAppInlineText(text string, maxRunes int) string {
	normalized := strings.TrimSpace(waWhitespacePattern.ReplaceAllString(text, " "))
	return strings.TrimSpace(limitWhatsAppRunes(normalized, maxRunes, ""))
}

func limitWhatsAppRunes(text string, maxRunes int, suffix string) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return string(runes[:maxRunes]) + suffix
}

func splitWhatsAppText(text string) []string {
	remaining := strings.TrimSpace(text)
	if remaining == "" {
		return nil
	}

	var chunks []string
	for utf8.RuneCountInString(remaining) > WhatsAppMaxTextChunkLength {
		runes := []rune(remaining)
		slice := string(runes[:WhatsAppMaxTextChunkLength])
		splitAt := max(
			lastRuneIndex(slice, "\n\n"),
			lastRuneIndex(slice, "\n"),
			lastRuneIndex(slice, " "),
		)
		cut := WhatsAppMaxTextChunkLength
		if splitAt > 500 {
			cut = splitAt
		}
		chunks = append(chunks, strings.TrimRight(string(runes[:cut]), " \t\r\n"))
		remaining = strings.TrimLeft(string(runes[cut:]), " \t\r\n")
	}
	if remaining != "" {
		chunks = append(chunks, remaining)
	}
	return chunks
}

func lastRuneIndex(s, substr string) int {
	byteIdx := strings.LastIndex(s, substr)
	if byteIdx < 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:byteIdx])
}

func newUUIDv7String() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	_, _ = rand.Read(b[6:])
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
