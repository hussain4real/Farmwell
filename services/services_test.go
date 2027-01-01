package services_test

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	webpush "github.com/SherClockHolmes/webpush-go"
	pdf "github.com/spatie/laravel-pdf-go"
	"github.com/xuri/excelize/v2"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/storage"

	"app/resources"
	"app/services"
)

func strPtr(s string) *string     { return &s }
func intPtr(i int) *int           { return &i }
func int64Ptr(i int64) *int64     { return &i }
func floatPtr(f float64) *float64 { return &f }

func newServiceTestClient(t *testing.T, opts laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	base := []laraveltest.Option{
		laraveltest.Env(map[string]string{
			"DATABASE_URL":         "",
			"DB_URL":               "",
			"DB_CONNECTION":        "",
			"SESSION_DRIVER":       "memory",
			"CACHE_STORE":          "memory",
			"QUEUE_CONNECTION":     "sync",
			"BROADCAST_CONNECTION": "discard",
			"MAIL_MAILER":          "log",
		}),
	}
	return laraveltest.New(t, opts, append(base, with...)...)
}

func TestServicesNewDefaultsAndOverrides(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_URL":               "https://farmwell.test",
		"CLOUDFLARE_ACCOUNT_ID": "acc-1",
		"CLOUDFLARE_KEY":        "cf-secret",
	})
	svc := services.New(env, nil)

	if svc.PhoneLogin.Provider != "infobip" {
		t.Fatalf("got phone provider %q, want infobip", svc.PhoneLogin.Provider)
	}
	if svc.PhoneLogin.PilotSMSDailyLimit != 5 {
		t.Fatalf("got pilot daily limit %d, want 5", svc.PhoneLogin.PilotSMSDailyLimit)
	}
	if svc.WebPushConfig.Subject != "https://farmwell.test" {
		t.Fatalf("got webpush subject %q, want APP_URL fallback", svc.WebPushConfig.Subject)
	}
	if svc.WhatsAppConfig.APIVersion != services.WhatsAppDefaultAPIVersion {
		t.Fatalf("got WA API version %q, want %s", svc.WhatsAppConfig.APIVersion, services.WhatsAppDefaultAPIVersion)
	}
	if !svc.WhatsAppConfig.VoiceRepliesEnabled {
		t.Fatal("expected VoiceRepliesEnabled to default to true")
	}
	if svc.AIConfig.AudioProvider != "openai" || svc.AIConfig.AudioVoice != "female" || svc.AIConfig.TranscriptionProvider != "openai" {
		t.Fatalf("unexpected AI audio/transcription defaults: %+v", svc.AIConfig)
	}
	if svc.AIConfig.ModelsDevURL != services.DefaultModelsDevURL {
		t.Fatalf("got models.dev URL %q, want default", svc.AIConfig.ModelsDevURL)
	}
	if svc.Infobip == nil || svc.KudiSMS == nil || svc.WhatsApp == nil || svc.WebPush == nil || svc.AIPricing == nil {
		t.Fatal("expected all service clients to be initialized")
	}

	overrideEnv := config.NewEnv(map[string]string{
		"WHATSAPP_VOICE_REPLIES_ENABLED": "false",
		"AI_AUDIO_PROVIDER":              "eleven",
		"AI_AUDIO_MODEL":                 "eleven_multilingual_v2",
		"AI_AUDIO_VOICE":                 "male",
		"AI_TRANSCRIPTION_PROVIDER":      "gemini",
		"AI_TRANSCRIPTION_MODEL":         "gemini-2.5-flash",
	})
	overrideSvc := services.New(overrideEnv, nil)
	if overrideSvc.WhatsAppConfig.VoiceRepliesEnabled {
		t.Fatal("expected VoiceRepliesEnabled override false")
	}
	if overrideSvc.AIConfig.AudioProvider != "eleven" ||
		overrideSvc.AIConfig.AudioModel != "eleven_multilingual_v2" ||
		overrideSvc.AIConfig.AudioVoice != "male" ||
		overrideSvc.AIConfig.TranscriptionProvider != "gemini" ||
		overrideSvc.AIConfig.TranscriptionModel != "gemini-2.5-flash" {
		t.Fatalf("unexpected AI audio/transcription overrides: %+v", overrideSvc.AIConfig)
	}
}

func TestCloudflareMailer(t *testing.T) {
	t.Run("missing credentials fails before HTTP request", func(t *testing.T) {
		client := newServiceTestClient(t, laravel.Options{})
		m := services.NewCloudflareMailer("", "")
		err := m.Send(client.Context(), &mail.Email{
			From:    mail.Addr("noreply@farmwell.test"),
			To:      []mail.Address{mail.Addr("user@example.test")},
			Subject: "Hello",
			Text:    "Body",
		})
		if err == nil {
			t.Fatal("expected error for missing credentials")
		}
	})

	t.Run("sends expected Cloudflare Email Sending payload including attachments and inline images", func(t *testing.T) {
		var captured map[string]any
		client := newServiceTestClient(t, laravel.Options{
			Register: func(app *laravel.Registrar) error {
				app.Mailer("cloudflare", services.NewCloudflareMailer("test-account", "test-token"))
				return nil
			},
		}, laraveltest.Env(map[string]string{
			"MAIL_MAILER":       "cloudflare",
			"MAIL_FROM_ADDRESS": "noreply@farmwell.test",
		}))

		fakeHTTP := httpclienttest.New(client).Respond(
			"api.cloudflare.com/*",
			httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
				if req.Method != http.MethodPost {
					t.Errorf("got method %s, want POST", req.Method)
				}
				if req.URL != "https://api.cloudflare.com/client/v4/accounts/test-account/email/sending/send" {
					t.Errorf("got URL %s", req.URL)
				}
				if !req.HasHeader("Authorization", "Bearer test-token") {
					t.Errorf("missing bearer auth header: %v", req.Header)
				}
				if err := json.Unmarshal(req.Body, &captured); err != nil {
					t.Errorf("invalid JSON body: %v", err)
				}
				return httpclienttest.JSON(map[string]any{
					"success": true,
					"result":  map[string]any{"message_id": "msg-1"},
				})
			}),
		)

		err := mail.Use("cloudflare").
			To(mail.Addr("recipient@example.test")).
			CC(mail.Addr("cc@example.test", "CC Name")).
			BCC(mail.Addr("bcc@example.test")).
			Send(client.Context(), mail.Message{
				ReplyTo: []mail.Address{mail.Addr("reply@farmwell.test", "Support")},
				Subject: "Staging verification",
				HTML:    "<p>Hello <img src=\"cid:logo\"></p>",
				Text:    "Test message",
				Headers: map[string]string{"X-Farmwell-Trace": "abc"},
				Attachments: []mail.Attachment{
					mail.AttachData([]byte("%PDF-test"), "report.pdf").WithMime("application/pdf"),
				},
				Inline: map[string]mail.Attachment{
					"logo": mail.AttachData([]byte("PNGDATA"), "logo.png").WithMime("image/png"),
				},
			})
		if err != nil {
			t.Fatalf("unexpected send error: %v", err)
		}
		fakeHTTP.AssertSentCount(1)

		if captured["subject"] != "Staging verification" {
			t.Fatalf("subject mismatch: %#v", captured["subject"])
		}
		toList, ok := captured["to"].([]any)
		if !ok || len(toList) != 1 || toList[0] != "recipient@example.test" {
			t.Fatalf("to mismatch: %#v", captured["to"])
		}
		ccList := captured["cc"].([]any)
		ccObj := ccList[0].(map[string]any)
		if ccObj["address"] != "cc@example.test" || ccObj["name"] != "CC Name" {
			t.Fatalf("cc mismatch: %#v", ccObj)
		}
		replyObj := captured["reply_to"].(map[string]any)
		if replyObj["address"] != "reply@farmwell.test" || replyObj["name"] != "Support" {
			t.Fatalf("reply_to mismatch: %#v", replyObj)
		}
		attachments := captured["attachments"].([]any)
		if len(attachments) != 2 {
			t.Fatalf("got %d attachments, want 2", len(attachments))
		}
		var sawFile, sawInline bool
		for _, item := range attachments {
			att := item.(map[string]any)
			switch att["disposition"] {
			case "attachment":
				sawFile = att["filename"] == "report.pdf" &&
					att["type"] == "application/pdf" &&
					att["content"] == base64.StdEncoding.EncodeToString([]byte("%PDF-test"))
			case "inline":
				sawInline = att["content_id"] == "logo" &&
					att["filename"] == "logo.png" &&
					att["type"] == "image/png"
			}
		}
		if !sawFile || !sawInline {
			t.Fatalf("attachments mismatch: %#v", attachments)
		}
	})

	t.Run("returns RejectedError on non-2xx and on success=false", func(t *testing.T) {
		client := newServiceTestClient(t, laravel.Options{})
		httpclienttest.New(client).Respond(
			"api.cloudflare.com/*",
			httpclienttest.NewSequence(
				httpclienttest.JSON(map[string]any{
					"success": false,
					"errors":  []map[string]any{{"code": 1001, "message": "sender not configured"}},
				}).WithStatus(403),
				httpclienttest.JSON(map[string]any{
					"success": false,
					"errors":  []map[string]any{{"code": 1002, "message": "suppressed"}},
				}).WithStatus(200),
			),
		)

		m := services.NewCloudflareMailer("acc", "tok")
		email := &mail.Email{
			From:    mail.Addr("a@farmwell.test"),
			To:      []mail.Address{mail.Addr("b@example.test")},
			Subject: "Sub",
			Text:    "Body",
		}

		err := m.Send(client.Context(), email)
		var rej *mail.RejectedError
		if !errors.As(err, &rej) || rej.Status != 403 || !rej.Permanent() {
			t.Fatalf("expected permanent 403 RejectedError, got %T %v", err, err)
		}
		if !strings.Contains(err.Error(), "sender not configured") {
			t.Fatalf("expected error message detail, got %q", err.Error())
		}

		err = m.Send(client.Context(), email)
		if !errors.As(err, &rej) || !strings.Contains(err.Error(), "suppressed") {
			t.Fatalf("expected RejectedError on success=false, got %v", err)
		}
	})
}

func TestInfobipClient(t *testing.T) {
	c := services.NewInfobipClient(services.InfobipConfig{
		BaseURL:       "https://pilot1.api.infobip.com",
		Key:           "infobip-secret",
		ApplicationID: "app-id-1",
		MessageID:     "msg-id-1",
	}, services.PhoneLoginConfig{
		Enabled:       true,
		Provider:      "infobip",
		AllowedNumber: "+2348012345678",
	})
	if !c.Enabled() {
		t.Fatal("expected Infobip client to be enabled")
	}

	disabled := services.NewInfobipClient(services.InfobipConfig{}, services.PhoneLoginConfig{
		Enabled:       true,
		Provider:      "infobip",
		AllowedNumber: "invalid",
	})
	if disabled.Enabled() {
		t.Fatal("expected Infobip client with invalid phone and no pilot host to be disabled")
	}

	client := newServiceTestClient(t, laravel.Options{})
	fakeHTTP := httpclienttest.New(client).Respond(
		"pilot1.api.infobip.com/2fa/2/pin?ncNeeded=false",
		httpclienttest.JSON(map[string]any{"smsStatus": "MESSAGE_SENT", "pinId": "pin-42"}),
	).Respond(
		"pilot1.api.infobip.com/2fa/2/pin/pin%2042/verify",
		httpclienttest.JSON(map[string]any{"verified": true}),
	)

	pinID, err := c.Send(client.Context(), "+2348012345678")
	if err != nil || pinID != "pin-42" {
		t.Fatalf("got pinID=%q err=%v, want pin-42, nil", pinID, err)
	}

	verified, err := c.Verify(client.Context(), "pin 42", "123456")
	if err != nil || !verified {
		t.Fatalf("got verified=%v err=%v, want true, nil", verified, err)
	}

	fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Authorization", "App infobip-secret") &&
			req.Data()["to"] == "2348012345678" &&
			req.Data()["applicationId"] == "app-id-1" &&
			req.Data()["messageId"] == "msg-id-1"
	})

	badHost := services.NewInfobipClient(services.InfobipConfig{
		BaseURL: "http://evil.example.com",
		Key:     "k",
	}, services.PhoneLoginConfig{})
	if _, err := badHost.Send(client.Context(), "+2348012345678"); !errors.Is(err, services.ErrPhoneVerificationUnavailable) {
		t.Fatalf("expected ErrPhoneVerificationUnavailable for invalid host, got %v", err)
	}
}

func TestKudiSMSClient(t *testing.T) {
	client := newServiceTestClient(t, laravel.Options{})
	var seenFields map[string]string

	httpclienttest.New(client).Respond(
		"my.kudisms.net/api/sendotp",
		httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if !strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/form-data;") {
				t.Errorf("expected multipart/form-data content type, got %q", req.Header.Get("Content-Type"))
			}
			seenFields = make(map[string]string)
			for k, v := range req.Data() {
				if s, ok := v.(string); ok {
					seenFields[k] = s
				}
			}
			return httpclienttest.JSON(map[string]any{
				"status":          "success",
				"error_code":      "000",
				"verification_id": "ver-99",
			})
		}),
	).Respond(
		"my.kudisms.net/api/verifyotp",
		httpclienttest.JSON(map[string]any{
			"status":          "success",
			"error_code":      "000",
			"verification_id": "ver-99",
		}),
	)

	c := services.NewKudiSMSClient(services.KudiSMSConfig{
		Key:             "kudi-token",
		Sender:          "Farmwell",
		ApplicationCode: "app-code",
		TemplateCode:    "tpl-code",
	})

	id, err := c.Send(client.Context(), "+2348099999999")
	if err != nil || id != "ver-99" {
		t.Fatalf("got id=%q err=%v, want ver-99, nil", id, err)
	}
	if seenFields["token"] != "kudi-token" ||
		seenFields["senderID"] != "Farmwell" ||
		seenFields["recipients"] != "2348099999999" ||
		seenFields["otp_length"] != "6" ||
		seenFields["otp_duration"] != "10" {
		t.Fatalf("unexpected multipart fields: %#v", seenFields)
	}

	ok, err := c.Verify(client.Context(), "ver-99", "654321")
	if err != nil || !ok {
		t.Fatalf("expected Verify=true, got %v, %v", ok, err)
	}
	mismatch, err := c.Verify(client.Context(), "ver-other", "654321")
	if err != nil || mismatch {
		t.Fatalf("expected Verify=false for mismatched verification_id, got %v, %v", mismatch, err)
	}

	incomplete := services.NewKudiSMSClient(services.KudiSMSConfig{Key: "k"})
	if _, err := incomplete.Send(client.Context(), "+2348099999999"); !errors.Is(err, services.ErrPhoneVerificationUnavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}
}

func TestWhatsappCloudClient(t *testing.T) {
	t.Run("sender resolution, formatting, and webhook HMAC verification", func(t *testing.T) {
		if got := services.ResolveWhatsAppSenderID(map[string]any{"from": "+234 801-234-5678", "from_user_id": "bsuid-1"}); got != "2348012345678" {
			t.Fatalf("got %q, want 2348012345678", got)
		}
		if got := services.ResolveWhatsAppSenderID(map[string]any{"from": "", "from_user_id": "  BSUID_42  "}); got != "BSUID_42" {
			t.Fatalf("got %q, want BSUID_42", got)
		}

		body := []byte(`{"entry":[]}`)
		secret := "wh-secret"
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		validSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if !services.VerifyWhatsAppWebhookSignature(body, validSig, secret) {
			t.Fatal("expected valid HMAC signature to pass")
		}
		if services.VerifyWhatsAppWebhookSignature(body, validSig, "wrong") {
			t.Fatal("expected wrong secret to fail")
		}
		if services.VerifyWhatsAppWebhookSignature(body, "sha256=deadbeef", secret) {
			t.Fatal("expected bad signature to fail")
		}
		if services.VerifyWhatsAppWebhookSignature(body, "", secret) {
			t.Fatal("expected empty signature to fail")
		}
		if !services.VerifyWhatsAppWebhookChallenge("subscribe", "tok", "tok") {
			t.Fatal("expected valid challenge to pass")
		}
		if services.VerifyWhatsAppWebhookChallenge("subscribe", "bad", "tok") {
			t.Fatal("expected invalid challenge to fail")
		}

		formatted := services.FormatForWhatsApp("## Summary\n**Profit**: `₦50,000`\n```\n₦1,000\n```")
		if !strings.Contains(formatted, "*Summary*") ||
			!strings.Contains(formatted, "*Profit*") ||
			!strings.Contains(formatted, "*₦50,000*") ||
			!strings.Contains(formatted, "NGN 1,000") {
			t.Fatalf("unexpected WhatsApp formatted output: %q", formatted)
		}
	})

	t.Run("messaging, media upload/document send, media download, and API errors", func(t *testing.T) {
		client := newServiceTestClient(t, laravel.Options{
			Configure: func(cfg *config.Config, env *config.Env) {
				if cfg.Filesystems.Disks == nil {
					cfg.Filesystems.Disks = make(map[string]config.Disk)
				}
				cfg.Filesystems.Disks["farmwell_private"] = config.LocalDisk{Root: "storage/app/private/farmwell"}
			},
		}, laraveltest.FakeDisk("farmwell_private"))

		var lastMsgPayload map[string]any
		var msgCount atomic.Int32

		fakeHTTP := httpclienttest.New(client).Respond(
			"graph.facebook.com/v25.0/12345/messages",
			httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
				msgCount.Add(1)
				_ = json.Unmarshal(req.Body, &lastMsgPayload)
				if strings.Contains(string(req.Body), "TRIGGER_ERROR") {
					return httpclienttest.JSON(map[string]any{
						"error": map[string]any{
							"code":       131030,
							"message":    "Recipient not allowed",
							"error_data": map[string]any{"details": "Add to test list"},
						},
					}).WithStatus(400)
				}
				return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.out"}}})
			}),
		).Respond(
			"graph.facebook.com/v25.0/12345/media",
			httpclienttest.JSON(map[string]any{"id": "media-77"}),
		).Respond(
			"graph.facebook.com/v25.0/dl-ok",
			httpclienttest.JSON(map[string]any{
				"url":       "https://lookaside.fbsbx.com/media/dl-ok",
				"mime_type": "image/jpeg; charset=binary",
				"file_size": 12,
			}),
		).Respond(
			"graph.facebook.com/v25.0/dl-bad-mime",
			httpclienttest.JSON(map[string]any{
				"url":       "https://lookaside.fbsbx.com/media/bad",
				"mime_type": "application/x-executable",
				"file_size": 12,
			}),
		).Respond(
			"lookaside.fbsbx.com/media/dl-ok",
			httpclienttest.Text("JPEG-BYTES-1").WithHeader("Content-Type", "image/jpeg"),
		)

		wa := services.NewWhatsappCloudClient(services.WhatsAppConfig{
			Enabled:       true,
			AccessToken:   "wa-token",
			PhoneNumberID: "12345",
			APIVersion:    "v25.0",
		})

		longText := strings.Repeat("Farm report line with details.\n", 160) // > 4800 chars
		if err := wa.SendText(client.Context(), "2348011111111", longText); err != nil {
			t.Fatalf("SendText failed: %v", err)
		}
		if msgCount.Load() < 2 {
			t.Fatalf("expected long text to split into >= 2 chunks, got %d", msgCount.Load())
		}
		if lastMsgPayload["to"] != "2348011111111" {
			t.Fatalf("expected numeric recipient in 'to', got %#v", lastMsgPayload)
		}

		if err := wa.SendReplyButtons(client.Context(), "BSUID.ABC", "Choose:", []services.WhatsAppReplyButton{
			{ID: "1", Title: "One"}, {ID: "2", Title: "Two"}, {ID: "3", Title: "Three"}, {ID: "4", Title: "Four"},
		}, "Header", "Footer"); err != nil {
			t.Fatalf("SendReplyButtons failed: %v", err)
		}
		if lastMsgPayload["recipient"] != "BSUID.ABC" {
			t.Fatalf("expected BSUID in 'recipient', got %#v", lastMsgPayload)
		}
		buttons := lastMsgPayload["interactive"].(map[string]any)["action"].(map[string]any)["buttons"].([]any)
		if len(buttons) != 3 {
			t.Fatalf("expected max 3 buttons, got %d", len(buttons))
		}

		if err := wa.SendTemplate(client.Context(), "2348011111111", "farm_alert", "en", []string{"Batch A"}); err != nil {
			t.Fatalf("SendTemplate failed: %v", err)
		}
		if err := wa.SendDocument(client.Context(), "2348011111111", []byte("%PDF-1.7"), "summary.pdf", "Cycle summary"); err != nil {
			t.Fatalf("SendDocument failed: %v", err)
		}
		if lastMsgPayload["type"] != "document" || lastMsgPayload["document"].(map[string]any)["id"] != "media-77" {
			t.Fatalf("unexpected document payload: %#v", lastMsgPayload)
		}

		if err := wa.SendDocumentWithMime(client.Context(), "2348011111111", []byte("a,b\n1,2\n"), "text/csv", "sales.csv", "Sales export"); err != nil {
			t.Fatalf("SendDocumentWithMime failed: %v", err)
		}
		if lastMsgPayload["type"] != "document" || lastMsgPayload["document"].(map[string]any)["filename"] != "sales.csv" {
			t.Fatalf("unexpected CSV document payload: %#v", lastMsgPayload)
		}

		if err := wa.SendAudio(client.Context(), "2348011111111", []byte("OggS-audio"), "audio/ogg", "reply.ogg", true); err != nil {
			t.Fatalf("SendAudio ogg failed: %v", err)
		}
		oggAudio, _ := lastMsgPayload["audio"].(map[string]any)
		if lastMsgPayload["type"] != "audio" || oggAudio["id"] != "media-77" || oggAudio["voice"] != true {
			t.Fatalf("expected OGG voice note payload with voice=true, got %#v", lastMsgPayload)
		}

		if err := wa.SendAudio(client.Context(), "2348011111111", []byte("ID3-mp3"), "audio/mpeg", "reply.mp3", true); err != nil {
			t.Fatalf("SendAudio mpeg failed: %v", err)
		}
		mp3Audio, _ := lastMsgPayload["audio"].(map[string]any)
		if _, hasVoice := mp3Audio["voice"]; hasVoice || lastMsgPayload["type"] != "audio" || mp3Audio["id"] != "media-77" {
			t.Fatalf("expected MP3 audio payload without voice field, got %#v", lastMsgPayload)
		}

		downloaded, err := wa.DownloadMedia(client.Context(), "dl-ok", 7, 19, "receipt.jpg")
		if err != nil || downloaded == nil {
			t.Fatalf("DownloadMedia failed: %v (%#v)", err, downloaded)
		}
		if downloaded.Kind != "image" || downloaded.Mime != "image/jpeg" || downloaded.Name != "receipt.jpg" {
			t.Fatalf("unexpected download metadata: %#v", downloaded)
		}
		stored, err := storage.Use("farmwell_private").Get(client.Context(), downloaded.Path)
		if err != nil || string(stored) != "JPEG-BYTES-1" {
			t.Fatalf("stored bytes mismatch: %q (err=%v)", string(stored), err)
		}

		disallowed, err := wa.DownloadMediaBytes(client.Context(), "dl-bad-mime")
		if err != nil || disallowed != nil {
			t.Fatalf("expected nil, nil for disallowed mime, got %#v, %v", disallowed, err)
		}

		err = wa.SendText(client.Context(), "2348011111111", "TRIGGER_ERROR")
		var apiErr *services.WhatsAppAPIError
		if !errors.As(err, &apiErr) || apiErr.Status != 400 || apiErr.Code != 131030 || !strings.Contains(apiErr.Msg, "Add to test list") {
			t.Fatalf("expected structured WhatsAppAPIError, got %T %v", err, err)
		}

		// MarkAsRead is best-effort, must send typing_indicator, and must not return an error.
		wa.MarkAsRead(client.Context(), "wamid.in.1")
		typingIndicator, _ := lastMsgPayload["typing_indicator"].(map[string]any)
		if lastMsgPayload["status"] != "read" || lastMsgPayload["message_id"] != "wamid.in.1" || typingIndicator["type"] != "text" {
			t.Fatalf("expected MarkAsRead typing_indicator payload, got %#v", lastMsgPayload)
		}
		wa.MarkAsRead(client.Context(), "TRIGGER_ERROR")
		fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
			return req.HasFile("file", "summary.pdf")
		})
		fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
			return req.HasFile("file", "sales.csv")
		})
		fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
			return req.HasFile("file", "reply.ogg")
		})
		fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
			return req.HasFile("file", "reply.mp3")
		})
	})
}

func TestWebPushClient(t *testing.T) {
	if got := services.NotificationTitle("approval.created"); got != "New request ready for review" {
		t.Fatalf("unexpected title: %q", got)
	}
	if got := services.NotificationTitle("operations.digest"); got != "Daily farm digest" {
		t.Fatalf("unexpected title: %q", got)
	}

	privKey, pubKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}

	// Generate valid P-256 browser subscription keys and 16-byte auth secret.
	subKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)
	sub := services.PushSubscriptionInput{
		PublicKey: base64.RawURLEncoding.EncodeToString(subKey.PublicKey().Bytes()),
		AuthToken: base64.RawURLEncoding.EncodeToString(authSecret),
	}

	var statusCode atomic.Int32
	var gotTTL, gotTopic, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTTL = r.Header.Get("TTL")
		gotTopic = r.Header.Get("Topic")
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(int(statusCode.Load()))
	}))
	t.Cleanup(srv.Close)
	sub.Endpoint = srv.URL

	wp := services.NewWebPushClient(services.WebPushConfig{
		Subject:    "https://farmwell.test",
		PublicKey:  pubKey,
		PrivateKey: privKey,
	})

	statusCode.Store(http.StatusCreated)
	outcome, status, err := wp.SendWorkspaceNotice(t.Context(), sub, 42, "task.assigned", "https://farmwell.test/tasks/42")
	if err != nil || outcome != services.PushOutcomeSent || status != http.StatusCreated {
		t.Fatalf("got outcome=%q status=%d err=%v, want sent/201/nil", outcome, status, err)
	}
	if gotTTL != "86400" || gotTopic != "farmwell-42" || !strings.HasPrefix(gotAuth, "vapid ") {
		t.Fatalf("unexpected headers ttl=%q topic=%q auth=%q", gotTTL, gotTopic, gotAuth)
	}

	for _, expiredStatus := range []int{http.StatusNotFound, http.StatusGone} {
		statusCode.Store(int32(expiredStatus))
		outcome, status, err = wp.SendWorkspaceNotice(t.Context(), sub, 42, "task.assigned", "https://farmwell.test/tasks/42")
		if err != nil || outcome != services.PushOutcomeSkipped || status != expiredStatus {
			t.Fatalf("status %d: got outcome=%q status=%d err=%v, want skipped", expiredStatus, outcome, status, err)
		}
	}

	statusCode.Store(http.StatusBadRequest)
	outcome, status, err = wp.SendWorkspaceNotice(t.Context(), sub, 42, "task.assigned", "https://farmwell.test/tasks/42")
	if err != nil || outcome != services.PushOutcomeFailed || status != http.StatusBadRequest {
		t.Fatalf("400: got outcome=%q status=%d err=%v, want failed", outcome, status, err)
	}

	statusCode.Store(http.StatusServiceUnavailable)
	_, status, err = wp.SendWorkspaceNotice(t.Context(), sub, 42, "task.assigned", "https://farmwell.test/tasks/42")
	var pushErr *services.WebPushError
	if !errors.As(err, &pushErr) || pushErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("503: expected WebPushError(503), got status=%d err=%v", status, err)
	}

	missingKeys := services.NewWebPushClient(services.WebPushConfig{})
	if _, _, err := missingKeys.SendWorkspaceNotice(t.Context(), sub, 1, "task.assigned", "https://farmwell.test"); err == nil {
		t.Fatal("expected error when VAPID keys are missing")
	}
}

func assertStrictStringCell(t *testing.T, f *excelize.File, cell, want string) {
	t.Helper()
	cellType, err := f.GetCellType("Sheet1", cell)
	if err != nil {
		t.Fatalf("GetCellType(%s): %v", cell, err)
	}
	if cellType != excelize.CellTypeSharedString && cellType != excelize.CellTypeInlineString {
		t.Fatalf("cell %s type = %v, want string type", cell, cellType)
	}
	formula, err := f.GetCellFormula("Sheet1", cell)
	if err != nil {
		t.Fatalf("GetCellFormula(%s): %v", cell, err)
	}
	if formula != "" {
		t.Fatalf("cell %s unexpectedly stored formula %q", cell, formula)
	}
	got, err := f.GetCellValue("Sheet1", cell)
	if err != nil {
		t.Fatalf("GetCellValue(%s): %v", cell, err)
	}
	if got != want {
		t.Fatalf("cell %s value = %q, want %q", cell, got, want)
	}
}

func openWorkbook(t *testing.T, data []byte) *excelize.File {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("excelize.OpenReader: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestExcelExports(t *testing.T) {
	t.Run("ActivityLogXLSX strict string binding and row limit", func(t *testing.T) {
		injection := "=CMD|'/C calc'!A0"
		data, err := services.BuildActivityLogXLSX("NGN", []services.ActivityLogExportRow{
			{
				ActivityDate:  "2026-12-01",
				FarmName:      "North Pond",
				ActivityType:  "Feeding",
				Description:   strPtr(injection),
				InputsUsed:    strPtr("00123"),
				Cost:          floatPtr(125.5),
				StatusLabel:   "Approved",
				EvidenceCount: 2,
			},
		})
		if err != nil {
			t.Fatalf("BuildActivityLogXLSX: %v", err)
		}
		f := openWorkbook(t, data)
		assertStrictStringCell(t, f, "I1", "Cost (NGN)")
		assertStrictStringCell(t, f, "F2", injection)
		assertStrictStringCell(t, f, "G2", "00123")
		if v, _ := f.GetCellValue("Sheet1", "C2"); v != "" {
			t.Fatalf("expected nil ProductionUnit to be empty, got %q", v)
		}

		tooMany := make([]services.ActivityLogExportRow, services.MaxExportRows+1)
		if _, err := services.BuildActivityLogXLSX("NGN", tooMany); err == nil {
			t.Fatal("expected row limit error")
		}
	})

	t.Run("BudgetVarianceXLSX exact layout, widths, variance math, and row limit", func(t *testing.T) {
		data, err := services.BuildBudgetVarianceXLSX(services.BudgetVarianceExportInput{
			BudgetName:  "Q4 Feed",
			FarmName:    "East Farm",
			PeriodStart: "2026-10-01",
			PeriodEnd:   "2026-12-31",
			Currency:    "NGN",
			Categories: []services.BudgetVarianceCategory{
				{CategoryID: 2, CategoryName: "Feed", PlannedAmountMinor: 50000},
				{CategoryID: 1, CategoryName: "Fuel", PlannedAmountMinor: 10000},
			},
			Expenses: []services.BudgetVarianceExpense{
				{
					IncurredOn:       "2026-10-05",
					CategoryID:       2,
					AmountMinor:      60000,
					StatusLabel:      "Approved",
					Description:      strPtr("+1+1"),
					FarmActivityID:   int64Ptr(9),
					FarmActivityType: strPtr("Feeding"),
				},
				{
					IncurredOn:  "2026-10-06",
					CategoryID:  0,
					AmountMinor: 5000,
					StatusLabel: "Approved",
				},
			},
		})
		if err != nil {
			t.Fatalf("BuildBudgetVarianceXLSX: %v", err)
		}
		f := openWorkbook(t, data)
		w, _ := f.GetColWidth("Sheet1", "E")
		if w != 45 {
			t.Fatalf("col E width = %v, want 45", w)
		}
		assertStrictStringCell(t, f, "A1", "Budget variance")
		assertStrictStringCell(t, f, "B1", "Q4 Feed")
		assertStrictStringCell(t, f, "A6", "Feed")
		if got, _ := f.GetCellValue("Sheet1", "D6"); got != "-100" {
			t.Fatalf("Feed variance = %q, want -100", got)
		}
		if got, _ := f.GetCellValue("Sheet1", "E6"); got != "0" {
			t.Fatalf("Feed remaining = %q, want 0", got)
		}
		assertStrictStringCell(t, f, "A8", "Uncategorized")
		assertStrictStringCell(t, f, "A9", "Total")
		assertStrictStringCell(t, f, "E12", "+1+1")
		assertStrictStringCell(t, f, "G12", "#9 Feeding")

		if _, err := services.BuildBudgetVarianceXLSX(services.BudgetVarianceExportInput{
			Expenses: make([]services.BudgetVarianceExpense, services.MaxExportRows+1),
		}); err == nil {
			t.Fatal("expected row limit error")
		}
	})

	t.Run("HarvestXLSX, SalesXLSX, and DistributionXLSX", func(t *testing.T) {
		hData, err := services.BuildHarvestXLSX("2026-12-31", []services.HarvestExportRow{
			{
				ID: 1, HarvestedOn: "2026-12-10", FarmName: "Pond 1", CommodityName: "Catfish",
				StageLabel: "Final", SequenceNumber: 1, Quantity: 100.5, QuantityUnit: "kg",
				SoldQuantity: 120.0, StatusLabel: "Approved", LabourCostMinor: 4500, Currency: "NGN",
			},
		})
		if err != nil {
			t.Fatalf("BuildHarvestXLSX: %v", err)
		}
		hf := openWorkbook(t, hData)
		assertStrictStringCell(t, hf, "K1", "Sold through 2026-12-31")
		if unsold, _ := hf.GetCellValue("Sheet1", "L2"); unsold != "0" {
			t.Fatalf("unsold = %q, want 0", unsold)
		}
		if w, _ := hf.GetColWidth("Sheet1", "N"); w != 45 {
			t.Fatalf("harvest col N width = %v, want 45", w)
		}
		if _, err := services.BuildHarvestXLSX("2026-12-31", make([]services.HarvestExportRow, services.MaxExportRows+1)); err == nil {
			t.Fatal("expected harvest row limit error")
		}

		sData, err := services.BuildSalesXLSX("2026-12-01", "2026-12-31", []services.SalesExportRow{
			{ID: 1, SoldOn: "2026-12-02", FarmName: "Farm", CommodityID: 1, CommodityName: "Eggs", BuyerName: "@Alice", Quantity: 1.25, QuantityUnit: "crate", UnitPriceMinor: 5000, GrossAmountMinor: 6250, DeductionAmountMinor: 250, NetAmountMinor: 6000, Currency: "NGN", PaymentStatusLabel: "Paid"},
			{ID: 2, SoldOn: "2026-12-03", FarmName: "Farm", CommodityID: 1, CommodityName: "Eggs", BuyerName: "Bob", Quantity: 2.75, QuantityUnit: "crate", UnitPriceMinor: 5000, GrossAmountMinor: 13750, DeductionAmountMinor: 0, NetAmountMinor: 13750, Currency: "NGN", PaymentStatusLabel: "Paid"},
		})
		if err != nil {
			t.Fatalf("BuildSalesXLSX: %v", err)
		}
		sf := openWorkbook(t, sData)
		assertStrictStringCell(t, sf, "A1", "Sales register")
		assertStrictStringCell(t, sf, "G3", "@Alice")
		assertStrictStringCell(t, sf, "A5", "Totals by commodity, unit and currency")
		if net, _ := sf.GetCellValue("Sheet1", "G7"); net != "197.5" {
			t.Fatalf("sales total net = %q, want 197.5", net)
		}
		if _, err := services.BuildSalesXLSX("2026-12-01", "2026-12-31", make([]services.SalesExportRow, services.MaxExportRows+1)); err == nil {
			t.Fatal("expected sales row limit error")
		}

		dData, err := services.BuildDistributionXLSX("2026-12-01", "2026-12-31", []services.DistributionExportRow{
			{
				ID: 1, CalculatedAt: "2026-12-15 10:00:00", FarmName: "Farm", InvestorAgreementID: 10,
				AgreementTitle: "Season A", AgreementAmountFundedMinor: 100000, AgreementCurrency: "NGN",
				SaleRecordID: 1, Currency: "NGN", SaleNetAmountMinor: 50000, CapitalRecoveredMinor: 20000,
				NetProfitMinor: 30000, InvestorProfitSharePercentage: 60, FarmProfitSharePercentage: 40,
				InvestorShareMinor: 18000, FarmShareMinor: 12000, StatusLabel: "Calculated",
			},
		})
		if err != nil {
			t.Fatalf("BuildDistributionXLSX: %v", err)
		}
		df := openWorkbook(t, dData)
		assertStrictStringCell(t, df, "A1", "Distribution register")
		if alloc, _ := df.GetCellValue("Sheet1", "S3"); alloc != "380" {
			t.Fatalf("investor alloc incl capital = %q, want 380", alloc)
		}
		if w, _ := df.GetColWidth("Sheet1", "S"); w != 32 {
			t.Fatalf("dist col S width = %v, want 32", w)
		}
		if _, err := services.BuildDistributionXLSX("2026-12-01", "2026-12-31", make([]services.DistributionExportRow, services.MaxExportRows+1)); err == nil {
			t.Fatal("expected distribution row limit error")
		}
	})
}

func TestPDFReportsAndTemplates(t *testing.T) {
	summaryHTML, err := services.RenderSummaryMarkdown("## Progress\n\nStrong **yield**.\n\n<script>alert(1)</script>\n\n[link](javascript:alert(2))")
	if err != nil {
		t.Fatalf("RenderSummaryMarkdown: %v", err)
	}
	s := string(summaryHTML)
	if !strings.Contains(s, "<h2>Progress</h2>") || !strings.Contains(s, "<strong>yield</strong>") {
		t.Fatalf("expected allowed markdown tags, got %q", s)
	}
	if strings.Contains(s, "<script") || strings.Contains(s, "alert(1)") || strings.Contains(s, "<a ") || strings.Contains(s, "javascript:") || strings.Contains(s, "<!--") {
		t.Fatalf("unexpected unsafe markup in sanitized summary: %q", s)
	}

	fake := &pdf.FakeDriver{}
	client := newServiceTestClient(t, laravel.Options{
		Views: resources.Views,
		Packages: []laravel.Package{
			pdf.New(func(c *pdf.Config) {
				c.Driver = "cloudflare"
				c.Drivers = map[string]pdf.Driver{"cloudflare": fake}
			}),
		},
	})

	cycleData := services.CycleSummaryData{
		TeamName:       "Green Valley <Team>",
		FarmName:       "North Farm",
		CycleName:      "Batch 1",
		FarmTypeLabel:  "Aquaculture",
		Domain:         "aquaculture",
		StatusLabel:    "Active",
		PlannedStartOn: "2026-10-01",
		Telemetry: services.CycleTelemetryData{
			AgeDays: 45,
			Stock:   services.CycleStockTelemetry{CurrentCount: intPtr(1200)},
			Feeding: services.CycleFeedingTelemetry{TotalFeedKg: "80.5", EstimatedBiomassKg: strPtr("350"), FCR: strPtr("1.4")},
			Aquaculture: services.CycleAquacultureTelemetry{
				LatestPh: strPtr("7.2"), LatestDissolvedOxygen: strPtr("6.1"), WaterStatus: "optimal",
			},
		},
		ActiveWithdrawals: []services.CycleWithdrawalHold{
			{Title: "Oxytetracycline", EndsOn: strPtr("2026-12-28")},
		},
		Profitability: &services.CycleProfitabilityData{
			Currency: "NGN", DirectExpenses: "100.00", InventoryUsage: "50.00", HealthCosts: "10.00",
			HarvestLabour: "20.00", TotalCost: "180.00", NetRevenue: "300.00", GrossProfit: "120.00",
			MarginPercent: strPtr("40"),
		},
		RecentLogs: []services.CycleLogEntry{
			{LogDate: "2026-12-20", FeedUsedKg: strPtr("5.0"), WaterPh: strPtr("7.2"), Notes: "Healthy"},
		},
		GeneratedAt: "2026-12-22 17:00",
	}

	cyclePDF, err := services.GenerateCycleSummaryPDF(client.Context(), cycleData)
	if err != nil || !bytes.HasPrefix(cyclePDF, []byte("%PDF-")) {
		t.Fatalf("GenerateCycleSummaryPDF failed: err=%v prefix=%q", err, string(cyclePDF[:min(5, len(cyclePDF))]))
	}

	investorData := services.InvestorStatementData{
		AgreementTitle:                "Pond Expansion A",
		FarmName:                      "North Farm",
		ProductionCycleName:           strPtr("Batch 1"),
		Start:                         "2026-10-01",
		End:                           "2026-12-31",
		InvestorProfitSharePercentage: "60",
		FarmProfitSharePercentage:     "40",
		CapitalRecoveryRuleLabel:      "Capital first",
		Currency:                      "NGN",
		Amounts: []services.InvestorStatementAmount{
			{Label: "Opening funding balance", Amount: "0.00"},
			{Label: "Funds released", Amount: "1,000.00"},
		},
		Receipts: 3,
		Harvests: []services.InvestorStatementHarvest{
			{HarvestedOn: "2026-12-10", CommodityName: "Catfish", Quantity: "50", QuantityUnit: "kg"},
		},
		SummaryHTML: summaryHTML,
		GeneratedAt: "2026-12-22T17:00:00Z",
	}

	investorPDF, err := services.GenerateInvestorStatementPDF(client.Context(), investorData)
	if err != nil || !bytes.HasPrefix(investorPDF, []byte("%PDF-")) {
		t.Fatalf("GenerateInvestorStatementPDF failed: err=%v", err)
	}

	reqs := fake.Requests()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 PDF requests, got %d", len(reqs))
	}
	if !strings.Contains(reqs[0].HTML, "Green Valley &lt;Team&gt;") ||
		!strings.Contains(reqs[0].HTML, "OPTIMAL") ||
		!strings.Contains(reqs[0].HTML, "Oxytetracycline") {
		t.Fatalf("cycle summary HTML missing expected content: %s", reqs[0].HTML)
	}
	if !strings.Contains(reqs[1].HTML, "Pond Expansion A") ||
		!strings.Contains(reqs[1].HTML, "Opening funding balance") ||
		!strings.Contains(reqs[1].HTML, "<h2>Progress</h2>") {
		t.Fatalf("investor statement HTML missing expected content: %s", reqs[1].HTML)
	}
}

func TestAIPricingAndCostCalculation(t *testing.T) {
	client := newServiceTestClient(t, laravel.Options{})
	httpclienttest.New(client).Respond(
		"models.dev/api.json",
		httpclienttest.JSON(map[string]any{
			"google": map[string]any{
				"models": map[string]any{
					"gemini-2.5-pro": map[string]any{
						"id":   "gemini-2.5-pro",
						"name": "Gemini 2.5 Pro",
						"cost": map[string]any{
							"input":      1.25,
							"output":     10.0,
							"cache_read": 0.31,
							"tiers": []map[string]any{
								{
									"tier":   map[string]any{"type": "context", "size": 200000},
									"input":  2.5,
									"output": 15.0,
								},
							},
						},
						"limit": map[string]any{"context": 1000000, "output": 65536},
					},
					"missing-cost": map[string]any{"id": "missing-cost"},
				},
			},
			"unknown-provider": map[string]any{
				"models": map[string]any{"foo": map[string]any{"cost": map[string]any{"input": 1, "output": 1}}},
			},
		}),
	)

	pricing := services.NewAIPricingClient("https://models.dev/api.json", 15)
	records, err := pricing.FetchCatalog(client.Context())
	if err != nil {
		t.Fatalf("FetchCatalog failed: %v", err)
	}
	if len(records) != 1 || records[0].Provider != "gemini" || records[0].CanonicalID != "gemini/gemini-2.5-pro" {
		t.Fatalf("unexpected catalog records: %#v", records)
	}

	resolved := services.ResolveModelPrice("google", "gemini-2.5-pro-2026-10-01", func(provider, modelID, canonicalID string) *services.AIModelPriceRecord {
		if provider == "gemini" && modelID == "gemini-2.5-pro" {
			return &records[0]
		}
		return nil
	})
	if resolved == nil {
		t.Fatal("expected ResolveModelPrice to normalize provider and strip date suffix")
	}

	normal := services.CalculateAIUsageCost(services.AIUsageCostInput{
		Provider:        "google",
		Model:           "gemini-2.5-pro",
		InputTokens:     100000,
		OutputTokens:    1000,
		CacheReadTokens: 20000,
	}, resolved)
	if normal.PricingStatus != "priced" || normal.UncachedInputTokens != 80000 {
		t.Fatalf("unexpected normal cost result: %#v", normal)
	}
	// uncached: 80000*1.25=100000, cache: 20000*0.31=6200, output: 1000*10=10000, savings: 20000*(1.25-0.31)=18800
	if normal.InputCostMicrodollars != 100000 || normal.CacheCostMicrodollars != 6200 || normal.OutputCostMicrodollars != 10000 || normal.EstimatedCacheSavingsMicrodollars != 18800 {
		t.Fatalf("unexpected normal cost breakdown: %#v", normal)
	}

	tiered := services.CalculateAIUsageCost(services.AIUsageCostInput{
		Provider:     "gemini",
		Model:        "gemini-2.5-pro",
		InputTokens:  250000,
		OutputTokens: 1000,
	}, resolved)
	// Above 200k context threshold: input 2.5, output 15.0
	if tiered.InputCostMicrodollars != 625000 || tiered.OutputCostMicrodollars != 15000 {
		t.Fatalf("unexpected tiered cost breakdown: %#v", tiered)
	}

	fallback := services.CalculateAIUsageCost(services.AIUsageCostInput{
		Provider:    "google",
		Model:       "gemini-decision-1",
		InputTokens: 5000,
	}, nil)
	if fallback.PricingStatus != "priced" || fallback.CostMicrodollars != 500 {
		t.Fatalf("unexpected fallback result: %#v", fallback)
	}

	unpriced := services.CalculateAIUsageCost(services.AIUsageCostInput{
		Provider: "openai",
		Model:    "unknown-model",
	}, nil)
	if unpriced.PricingStatus != "unpriced" || unpriced.CostMicrodollars != 0 {
		t.Fatalf("unexpected unpriced result: %#v", unpriced)
	}
}

func TestWhatsAppVoiceHelpers(t *testing.T) {
	if got := services.NormalizeWhatsAppVoiceMode("ON"); got != services.WhatsAppVoiceModeAlways {
		t.Fatalf("got %q, want always", got)
	}
	if got := services.NormalizeWhatsAppVoiceMode("always"); got != services.WhatsAppVoiceModeAlways {
		t.Fatalf("got %q, want always", got)
	}
	if got := services.NormalizeWhatsAppVoiceMode("off"); got != services.WhatsAppVoiceModeOff {
		t.Fatalf("got %q, want off", got)
	}
	if got := services.NormalizeWhatsAppVoiceMode(""); got != services.WhatsAppVoiceModeAuto {
		t.Fatalf("got %q, want auto", got)
	}

	if got := services.NormalizeWhatsAppVoicePref(""); got != services.WhatsAppVoicePrefFemale {
		t.Fatalf("got %q, want female", got)
	}
	if got := services.NormalizeWhatsAppVoicePref(" MALE "); got != services.WhatsAppVoicePrefMale {
		t.Fatalf("got %q, want male", got)
	}
	if got := services.NormalizeWhatsAppVoicePref("  nova "); got != "nova" {
		t.Fatalf("got %q, want nova", got)
	}

	for _, prompt := range []string{
		"Please reply with voice",
		"Can you send a voice note?",
		"Send voice summary",
		"Read this aloud please",
		"I want an AUDIO REPLY",
	} {
		if !services.UserRequestedVoiceReply(prompt) {
			t.Fatalf("expected UserRequestedVoiceReply(%q) to be true", prompt)
		}
	}
	if services.UserRequestedVoiceReply("Show me today's egg harvest") {
		t.Fatal("expected UserRequestedVoiceReply to be false for normal text query")
	}

	if services.ShouldReplyWithVoice("always", true, "voice note", false) {
		t.Fatal("expected false when disabled")
	}
	if services.ShouldReplyWithVoice("off", true, "reply with voice", true) {
		t.Fatal("expected false when mode is off")
	}
	if !services.ShouldReplyWithVoice("always", false, "hello", true) {
		t.Fatal("expected true when mode is always")
	}
	if !services.ShouldReplyWithVoice("auto", true, "", true) {
		t.Fatal("expected true when inbound was voice in auto mode")
	}
	if !services.ShouldReplyWithVoice("auto", false, "please send a voice note", true) {
		t.Fatal("expected true when user requested voice in auto mode")
	}
	if services.ShouldReplyWithVoice("auto", false, "what is feed stock?", true) {
		t.Fatal("expected false for text turn in auto mode without voice request")
	}

	raw := strings.Join([]string{
		"## *Pond Summary* 🐟",
		"> *Profit*: `₦77,500.00` (bonus ₦77,500.50)",
		"- Feed cost: NGN 50,000 and $250.00 ✅",
		"Details: [View Report](https://farmwell.test/reports/1) https://farmwell.test/raw",
		"~Cancelled~ _draft_ items are excluded.",
	}, "\n")
	client := newServiceTestClient(t, laravel.Options{})
	got := services.PrepareVoiceScript(client.Context(), raw)
	for _, want := range []string{
		"Pond Summary",
		"Profit: 77,500 naira (bonus 77,500.50 naira)",
		"Feed cost: 50,000 naira and 250 dollars",
		"Details: View Report",
		"Cancelled draft items are excluded.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("PrepareVoiceScript missing %q in %q", want, got)
		}
	}
	for _, unwanted := range []string{"*", "_", "~", "`", ">", "₦", "https://", "🐟", "✅", "[View Report]"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("PrepareVoiceScript unexpectedly kept %q in %q", unwanted, got)
		}
	}

	// Ensure fenced table-only replies still produce a spoken fallback (never erased to empty string).
	tableOnly := "```\nItem      Cost\nFeed      NGN 77,500\n```"
	if gotTable := services.PrepareVoiceScript(client.Context(), tableOnly); !strings.Contains(gotTable, "77,500 naira") || strings.Contains(gotTable, "```") {
		t.Fatalf("expected table-only reply to preserve normalized data without fences, got %q", gotTable)
	}
}

func testOggCRC(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		if i >= 22 && i < 26 {
			b = 0
		}
		crc ^= uint32(b) << 24
		for bit := 0; bit < 8; bit++ {
			if crc&0x80000000 != 0 {
				crc = (crc << 1) ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func makeTestOggPagePackets(serial, pageSeq uint32, headerType byte, granule uint64, packets [][]byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("OggS")
	buf.WriteByte(0)
	buf.WriteByte(headerType)
	var gran [8]byte
	binary.LittleEndian.PutUint64(gran[:], granule)
	buf.Write(gran[:])
	var ser [4]byte
	binary.LittleEndian.PutUint32(ser[:], serial)
	buf.Write(ser[:])
	var seq [4]byte
	binary.LittleEndian.PutUint32(seq[:], pageSeq)
	buf.Write(seq[:])
	buf.Write(make([]byte, 4)) // CRC placeholder

	var segs []byte
	var payload bytes.Buffer
	for _, pkt := range packets {
		rem := pkt
		for len(rem) >= 255 {
			segs = append(segs, 255)
			payload.Write(rem[:255])
			rem = rem[255:]
		}
		segs = append(segs, byte(len(rem)))
		payload.Write(rem)
	}
	buf.WriteByte(byte(len(segs)))
	buf.Write(segs)
	buf.Write(payload.Bytes())

	page := buf.Bytes()
	binary.LittleEndian.PutUint32(page[22:26], testOggCRC(page))
	return page
}

func makeTestOggOpusTrimmed(serial uint32, preSkip uint16, num20msPackets int, finalTrim uint64, spoofGranuleCap uint64) []byte {
	opusHead := make([]byte, 19)
	copy(opusHead[0:8], "OpusHead")
	opusHead[8] = 1
	opusHead[9] = 1
	binary.LittleEndian.PutUint16(opusHead[10:12], preSkip)
	opusTags := []byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00")

	var buf bytes.Buffer
	buf.Write(makeTestOggPagePackets(serial, 0, 0x02, 0, [][]byte{opusHead}))
	buf.Write(makeTestOggPagePackets(serial, 1, 0x00, 0, [][]byte{opusTags}))

	pkt := []byte{0x08, 0x00, 0x00} // SILK NB 20ms (960 samples at 48 kHz)
	const perPage = 250
	var seq uint32 = 2
	var granule uint64
	remaining := num20msPackets
	for remaining > 0 {
		n := min(remaining, perPage)
		pkts := make([][]byte, n)
		for i := range pkts {
			pkts[i] = pkt
		}
		remaining -= n
		granule += uint64(n) * 960
		reportedGranule := granule
		var headerType byte
		if remaining == 0 {
			headerType = 0x04 // EOS
			if finalTrim > 0 && reportedGranule >= finalTrim {
				reportedGranule -= finalTrim
			}
		}
		if spoofGranuleCap > 0 && reportedGranule > spoofGranuleCap {
			reportedGranule = spoofGranuleCap
		}
		buf.Write(makeTestOggPagePackets(serial, seq, headerType, reportedGranule, pkts))
		seq++
	}
	return buf.Bytes()
}

func makeTestOggOpusPackets(serial uint32, preSkip uint16, num20msPackets int, spoofGranuleCap uint64) []byte {
	return makeTestOggOpusTrimmed(serial, preSkip, num20msPackets, 0, spoofGranuleCap)
}

func makeTestOggOpus(serial uint32, preSkip uint16, num20msPackets int) []byte {
	return makeTestOggOpusTrimmed(serial, preSkip, num20msPackets, 0, 0)
}

func makeTestMP4Box(boxType string, body []byte) []byte {
	var buf bytes.Buffer
	var sz [4]byte
	binary.BigEndian.PutUint32(sz[:], uint32(8+len(body)))
	buf.Write(sz[:])
	buf.WriteString(boxType)
	buf.Write(body)
	return buf.Bytes()
}

func TestInspectAndValidateWhatsAppAudio(t *testing.T) {
	// 1. OGG/Opus short (30s with pre-skip=312 and finalTrim=648) passes; long (240s) rejected; chained (2 x 120s) rejected.
	shortOgg := makeTestOggOpusTrimmed(1, 312, 1501, 648, 0)
	if dur, ok := services.InspectWhatsAppAudioDuration(shortOgg, "audio/ogg"); !ok || dur != 30*time.Second {
		t.Fatalf("expected 30s OGG/Opus, got dur=%v ok=%v", dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(shortOgg, "audio/ogg"); err != nil {
		t.Fatalf("expected short OGG/Opus valid, got %v", err)
	}

	longOgg := makeTestOggOpus(1, 312, 12000)
	if err := services.ValidateWhatsAppAudioForTranscription(longOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for 240s OGG/Opus, got %v", err)
	}

	chainedOgg := append(
		makeTestOggOpus(1, 312, 6000),
		makeTestOggOpus(1, 312, 6000)...,
	)
	if dur, ok := services.InspectWhatsAppAudioDuration(chainedOgg, "audio/ogg"); !ok || dur <= services.WhatsAppMaxVoiceDuration {
		t.Fatalf("expected chained OGG/Opus > %v, got dur=%v ok=%v", services.WhatsAppMaxVoiceDuration, dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(chainedOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for chained OGG/Opus, got %v", err)
	}

	// 2. AMR-NB short (10s = 500 frames) passes; long (200s = 10,000 frames, ~130 KiB) rejected.
	amrFrame := append([]byte{0x04}, make([]byte, 12)...) // FT=0 (12-byte payload)
	shortAMR := append([]byte("#!AMR\n"), bytes.Repeat(amrFrame, 500)...)
	if dur, ok := services.InspectWhatsAppAudioDuration(shortAMR, "audio/amr"); !ok || dur != 10*time.Second {
		t.Fatalf("expected 10s AMR-NB, got dur=%v ok=%v", dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(shortAMR, "audio/amr"); err != nil {
		t.Fatalf("expected short AMR-NB valid, got %v", err)
	}
	longAMR := append([]byte("#!AMR\n"), bytes.Repeat(amrFrame, 10000)...)
	if err := services.ValidateWhatsAppAudioForTranscription(longAMR, "audio/amr"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for 200s AMR-NB, got %v", err)
	}

	// 3. MP4/M4A with spoofed short mvhd (5s) and long mdhd (240s) is rejected via max(mvhd, mdhd).
	mvhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000)
	binary.BigEndian.PutUint32(mvhd[16:20], 5000)
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:16], 48000)
	binary.BigEndian.PutUint32(mdhd[16:20], 240*48000)
	mp4 := append(
		makeTestMP4Box("ftyp", []byte("M4A ")),
		makeTestMP4Box("moov", append(
			makeTestMP4Box("mvhd", mvhd),
			makeTestMP4Box("trak", makeTestMP4Box("mdia", makeTestMP4Box("mdhd", mdhd)))...,
		))...,
	)
	if dur, ok := services.InspectWhatsAppAudioDuration(mp4, "audio/mp4"); !ok || dur <= services.WhatsAppMaxVoiceDuration {
		t.Fatalf("expected MP4 duration > %v from mdhd, got dur=%v ok=%v", services.WhatsAppMaxVoiceDuration, dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(mp4, "audio/mp4"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for spoofed MP4, got %v", err)
	}

	// 4. Unparseable audio of ANY size fails closed with ErrWhatsAppAudioUnverified; > 2 MiB rejected as too large.
	if err := services.ValidateWhatsAppAudioForTranscription(bytes.Repeat([]byte("x"), 1024), "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for small unparseable audio, got %v", err)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(bytes.Repeat([]byte("x"), 64*1024), "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for larger unparseable audio, got %v", err)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(bytes.Repeat([]byte("x"), services.WhatsAppMaxAudioBytes+1), "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioTooLarge) {
		t.Fatalf("expected ErrWhatsAppAudioTooLarge for audio >2 MiB, got %v", err)
	}
}

func TestTruncateWhatsAppTranscript(t *testing.T) {
	long := strings.Repeat("é", services.WhatsAppMaxTranscriptRunes+500)
	got := services.TruncateWhatsAppTranscript("  "+long+"  ", services.WhatsAppMaxTranscriptRunes)
	if n := utf8.RuneCountInString(got); n != services.WhatsAppMaxTranscriptRunes {
		t.Fatalf("expected %d runes, got %d", services.WhatsAppMaxTranscriptRunes, n)
	}
	if short := services.TruncateWhatsAppTranscript("  hello farm  ", services.WhatsAppMaxTranscriptRunes); short != "hello farm" {
		t.Fatalf("expected trimmed short transcript, got %q", short)
	}
}

func makeTestADTSFrame(sfIdx byte, rawBlocksMinus1 byte, protectionAbsent bool) []byte {
	hdrLen := 7
	if !protectionAbsent {
		hdrLen = 9
	}
	frame := make([]byte, hdrLen)
	frame[0] = 0xFF
	frame[1] = 0xF0 // MPEG-4, layer 00
	if protectionAbsent {
		frame[1] |= 0x01
	}
	frame[2] = (sfIdx & 0x0F) << 2
	frame[3] = byte((hdrLen >> 11) & 0x03)
	frame[4] = byte((hdrLen >> 3) & 0xFF)
	frame[5] = byte((hdrLen & 0x07) << 5)
	frame[6] = rawBlocksMinus1 & 0x03
	return frame
}

func TestInspectWhatsAppAudioADTSAndHardening(t *testing.T) {
	// 1. Short single-block ADTS AAC (~10s at 48 kHz: 469 frames * 1024 / 48000 ≈ 10.005s) passes.
	shortADTS := bytes.Repeat(makeTestADTSFrame(3, 0, true), 469)
	if dur, ok := services.InspectWhatsAppAudioDuration(shortADTS, "audio/aac"); !ok || dur < 9*time.Second || dur > 11*time.Second {
		t.Fatalf("expected ~10s single-block ADTS, got dur=%v ok=%v", dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(shortADTS, "audio/aac"); err != nil {
		t.Fatalf("expected short ADTS valid, got %v", err)
	}

	// 2. Multi-block ADTS AAC (4 raw blocks/frame, b[6]=0x03, ~4 min at 48 kHz: 2813 frames * 4096 / 48000 ≈ 240s)
	// must NOT be undercounted as ~1 min.
	longMultiBlockADTS := bytes.Repeat(makeTestADTSFrame(3, 3, true), 2813)
	if dur, ok := services.InspectWhatsAppAudioDuration(longMultiBlockADTS, "audio/aac"); !ok || dur <= services.WhatsAppMaxVoiceDuration {
		t.Fatalf("expected multi-block ADTS > %v, got dur=%v ok=%v", services.WhatsAppMaxVoiceDuration, dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(longMultiBlockADTS, "audio/aac"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for multi-block ADTS, got %v", err)
	}

	// 3. CRC-protected ADTS frame shorter than 9 bytes is rejected as invalid container.
	badCRCFrame := makeTestADTSFrame(3, 0, false)
	badCRCFrame[3] = 0
	badCRCFrame[4] = 0
	badCRCFrame[5] = 7 << 5
	if _, ok := services.InspectWhatsAppAudioDuration(badCRCFrame, "audio/aac"); ok {
		t.Fatalf("expected CRC-protected ADTS frame with frameLen=7 rejected as unparseable")
	}

	// 4. MP4 with spoofed short mvhd (5s) and short mdhd (5s) but long stts (240s) is rejected.
	mvhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000)
	binary.BigEndian.PutUint32(mvhd[16:20], 5000)
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:16], 48000)
	binary.BigEndian.PutUint32(mdhd[16:20], 5*48000)
	stts := make([]byte, 16)
	binary.BigEndian.PutUint32(stts[4:8], 1)
	binary.BigEndian.PutUint32(stts[8:12], 11250)
	binary.BigEndian.PutUint32(stts[12:16], 1024) // 11,520,000 samples / 48,000 = 240s
	sttsMP4 := append(
		makeTestMP4Box("ftyp", []byte("M4A ")),
		makeTestMP4Box("moov", append(
			makeTestMP4Box("mvhd", mvhd),
			makeTestMP4Box("trak", makeTestMP4Box("mdia", append(
				makeTestMP4Box("mdhd", mdhd),
				makeTestMP4Box("minf", makeTestMP4Box("stbl", makeTestMP4Box("stts", stts)))...,
			)))...,
		))...,
	)
	if dur, ok := services.InspectWhatsAppAudioDuration(sttsMP4, "audio/mp4"); !ok || dur <= services.WhatsAppMaxVoiceDuration {
		t.Fatalf("expected MP4 with long stts > %v, got dur=%v ok=%v", services.WhatsAppMaxVoiceDuration, dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(sttsMP4, "audio/mp4"); !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioTooLong for spoofed stts MP4, got %v", err)
	}

	// 5. Fragmented MP4 (moof box) fails closed as unverified.
	fragMP4 := append(
		append(makeTestMP4Box("ftyp", []byte("M4A ")), makeTestMP4Box("moov", makeTestMP4Box("mvhd", mvhd))...),
		makeTestMP4Box("moof", bytes.Repeat([]byte{0x00}, 1024))...,
	)
	if _, ok := services.InspectWhatsAppAudioDuration(fragMP4, "audio/mp4"); ok {
		t.Fatalf("expected fragmented MP4 with moof rejected as unparseable")
	}
	if err := services.ValidateWhatsAppAudioForTranscription(fragMP4, "audio/mp4"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for fragmented MP4, got %v", err)
	}

	// 6. Short OGG/Opus with trailing non-OGG bytes fails closed as unverified.
	trailingOgg := append(
		makeTestOggOpus(1, 312, 500),
		bytes.Repeat([]byte("Z"), 1024)...,
	)
	if _, ok := services.InspectWhatsAppAudioDuration(trailingOgg, "audio/ogg"); ok {
		t.Fatalf("expected OGG/Opus with trailing garbage rejected as unparseable")
	}
	if err := services.ValidateWhatsAppAudioForTranscription(trailingOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for OGG/Opus with trailing garbage, got %v", err)
	}

	// 7. Exact PoC (#discussion_r5117768631): CRC-valid OGG/Opus with 12,000 x 20ms packets (240s, ~49 KiB)
	// whose page granules are forged to cap at 120s must fail closed.
	spoofedGranuleOgg := makeTestOggOpusPackets(1, 312, 12000, 312+120*48000)
	if dur, ok := services.InspectWhatsAppAudioDuration(spoofedGranuleOgg, "audio/ogg"); ok && dur <= services.WhatsAppMaxVoiceDuration {
		t.Fatalf("expected spoofed-granule 240s OGG/Opus rejected or >3m, got dur=%v ok=%v", dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(spoofedGranuleOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) && !errors.Is(err, services.ErrWhatsAppAudioTooLong) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified or ErrWhatsAppAudioTooLong for spoofed-granule OGG/Opus, got %v", err)
	}

	// 8. Corrupted CRC on OGG/Opus must fail closed as unverified.
	badCRCOgg := makeTestOggOpus(1, 312, 1000)
	badCRCOgg[len(badCRCOgg)-1] ^= 0xFF
	if _, ok := services.InspectWhatsAppAudioDuration(badCRCOgg, "audio/ogg"); ok {
		t.Fatalf("expected bad-CRC OGG/Opus rejected as unparseable")
	}
	if err := services.ValidateWhatsAppAudioForTranscription(badCRCOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for bad-CRC OGG/Opus, got %v", err)
	}

	// 9. Exact 3m0s with RFC 7845 §4.4 EOS end-trimming (9,001 x 20ms, pre-skip=312, finalTrim=648 < 960) passes.
	exact3MinTrimmed := makeTestOggOpusTrimmed(1, 312, 9001, 648, 0)
	if dur, ok := services.InspectWhatsAppAudioDuration(exact3MinTrimmed, "audio/ogg"); !ok || dur != 3*time.Minute {
		t.Fatalf("expected exact 3m0s trimmed OGG/Opus, got dur=%v ok=%v", dur, ok)
	}
	if err := services.ValidateWhatsAppAudioForTranscription(exact3MinTrimmed, "audio/ogg"); err != nil {
		t.Fatalf("expected exact 3m0s trimmed OGG/Opus valid, got %v", err)
	}

	// 10. Over-trimmed EOS page (trim >= lastPacketSamples) must fail closed as unverified.
	overTrimmedOgg := makeTestOggOpusTrimmed(1, 312, 9250, 2000, 0)
	if _, ok := services.InspectWhatsAppAudioDuration(overTrimmedOgg, "audio/ogg"); ok {
		t.Fatalf("expected over-trimmed EOS OGG/Opus rejected as unparseable")
	}
	if err := services.ValidateWhatsAppAudioForTranscription(overTrimmedOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for over-trimmed EOS OGG/Opus, got %v", err)
	}

	// 11. Small non-Opus OGG/Vorbis stream (#discussion_r5117868619) must fail closed with ErrWhatsAppAudioUnverified.
	vorbisID := make([]byte, 30)
	copy(vorbisID[0:7], "\x01vorbis")
	binary.LittleEndian.PutUint32(vorbisID[12:16], 44100)
	smallVorbisOgg := append(
		makeTestOggPagePackets(1, 0, 0x02, 0, [][]byte{vorbisID}),
		makeTestOggPagePackets(1, 1, 0x04, 10*44100, [][]byte{{0x02}})...,
	)
	if _, ok := services.InspectWhatsAppAudioDuration(smallVorbisOgg, "audio/ogg"); ok {
		t.Fatalf("expected non-Opus OGG/Vorbis rejected as unparseable")
	}
	if err := services.ValidateWhatsAppAudioForTranscription(smallVorbisOgg, "audio/ogg"); !errors.Is(err, services.ErrWhatsAppAudioUnverified) {
		t.Fatalf("expected ErrWhatsAppAudioUnverified for small OGG/Vorbis, got %v", err)
	}
}
