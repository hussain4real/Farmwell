package services

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/ai"
)

const (
	WhatsAppVoiceModeAuto   = "auto"
	WhatsAppVoiceModeAlways = "always"
	WhatsAppVoiceModeOff    = "off"

	WhatsAppVoicePrefFemale = "female"
	WhatsAppVoicePrefMale   = "male"

	waVoiceScriptMaxRunes = 650
)

// WhatsAppSynthesizedAudio holds TTS output ready to upload via WhatsApp Cloud API.
type WhatsAppSynthesizedAudio struct {
	Bytes     []byte
	MimeType  string
	Filename  string
	VoiceNote bool
	Provider  string
	Model     string
}

var (
	waVoiceCodeBlockRe     = regexp.MustCompile("(?s)```.*?```")
	waVoiceTableSepRe      = regexp.MustCompile(`(?m)^\s*\|?(?:\s*:?-{3,}:?\s*\|)+\s*:?-{3,}:?\s*\|?\s*$`)
	waVoiceMDLinkRe        = regexp.MustCompile(`\[([^\]]+)\]\((?:https?://|www\.)[^)\s]+\)`)
	waVoiceRawURLRe        = regexp.MustCompile(`(?:https?://|www\.)[^\s)\]>]+`)
	waVoiceHeadingRe       = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	waVoiceBlockquoteRe    = regexp.MustCompile(`(?m)^\s*>\s?`)
	waVoiceBulletRe        = regexp.MustCompile(`(?m)^\s*(?:[-*•+]|\d+[.)])\s+`)
	waVoiceNairaRe         = regexp.MustCompile(`₦\s*([0-9][0-9,]*(?:\.[0-9]+)?)`)
	waVoiceNGNRe           = regexp.MustCompile(`(?i)\bNGN\s*([0-9][0-9,]*(?:\.[0-9]+)?)`)
	waVoiceDollarRe        = regexp.MustCompile(`\$\s*([0-9][0-9,]*(?:\.[0-9]+)?)`)
	waVoiceUSDRe           = regexp.MustCompile(`(?i)\bUSD\s*([0-9][0-9,]*(?:\.[0-9]+)?)`)
	waVoiceSpaceBeforePunc = regexp.MustCompile(`\s+([,.;:!?])`)
	waVoiceMultiSpaceRe    = regexp.MustCompile(`\s+`)

	waVoiceRequestPhrases = []string{
		"reply with voice",
		"voice note",
		"voice reply",
		"reply in voice",
		"respond with voice",
		"respond in voice",
		"send voice",
		"send a voice",
		"audio reply",
		"read this aloud",
		"read aloud",
		"speak it",
	}
)

// NormalizeWhatsAppVoiceMode maps user/config voice mode values to auto, always, or off.
func NormalizeWhatsAppVoiceMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "on", "always":
		return WhatsAppVoiceModeAlways
	case "off":
		return WhatsAppVoiceModeOff
	default:
		return WhatsAppVoiceModeAuto
	}
}

// NormalizeWhatsAppVoicePref maps voice preference values to female, male, or a trimmed custom voice name.
func NormalizeWhatsAppVoicePref(pref string) string {
	trimmed := strings.TrimSpace(pref)
	if trimmed == "" {
		return WhatsAppVoicePrefFemale
	}
	switch strings.ToLower(trimmed) {
	case "male":
		return WhatsAppVoicePrefMale
	case "female":
		return WhatsAppVoicePrefFemale
	default:
		return trimmed
	}
}

// UserRequestedVoiceReply reports whether the user explicitly asked for a spoken reply.
func UserRequestedVoiceReply(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range waVoiceRequestPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// ShouldReplyWithVoice decides whether an outbound WhatsApp reply should be synthesized as audio.
func ShouldReplyWithVoice(mode string, inboundWasVoice bool, userText string, enabled bool) bool {
	if !enabled {
		return false
	}
	normalized := NormalizeWhatsAppVoiceMode(mode)
	if normalized == WhatsAppVoiceModeOff {
		return false
	}
	return normalized == WhatsAppVoiceModeAlways || inboundWasVoice || UserRequestedVoiceReply(userText)
}

// PrepareVoiceScript converts a WhatsApp/Markdown reply into concise, natural spoken text for TTS.
func PrepareVoiceScript(ctx context.Context, replyText string) string {
	hasCodeOrTable := waVoiceCodeBlockRe.MatchString(replyText) || waVoiceTableSepRe.MatchString(replyText)
	cleaned := cleanVoiceText(replyText)
	if cleaned == "" {
		return ""
	}

	if hasCodeOrTable || utf8.RuneCountInString(cleaned) > waVoiceScriptMaxRunes {
		prompt := "Rewrite the following Farmwell assistant reply into a concise, natural spoken voice note of 2 to 4 short sentences (under 500 characters). Preserve key numbers, farm names, dates, and status accurately. Output only the spoken script with no markdown or emojis:\n\n" + cleaned
		if resp, err := ai.Prompt(prompt).Model(ai.Cheapest).Timeout(15 * time.Second).Run(ctx); err == nil && resp != nil {
			if rewritten := cleanVoiceText(resp.Text); rewritten != "" {
				return rewritten
			}
		}
		return truncateVoiceAtSentence(cleaned, waVoiceScriptMaxRunes)
	}

	return cleaned
}

// TranscribeWhatsAppAudio transcribes inbound WhatsApp voice/audio bytes using the configured AI provider.
func TranscribeWhatsAppAudio(ctx context.Context, audioBytes []byte, mimeType, filename string) (string, error) {
	if len(audioBytes) == 0 {
		return "", errors.New("audio payload is empty")
	}

	var cfg AIConfig
	if svc := From(ctx); svc != nil {
		cfg = svc.AIConfig
	}
	provider := cmp.Or(strings.TrimSpace(cfg.TranscriptionProvider), "openai")
	model := strings.TrimSpace(cfg.TranscriptionModel)

	if strings.TrimSpace(filename) == "" {
		filename = "voice.ogg"
	}

	req := ai.Transcribe(ai.FromBytes(audioBytes, mimeType).Name(filename)).
		Provider(ai.Provider(provider)).
		Timeout(25 * time.Second)
	if model != "" {
		req = req.Model(model)
	}

	resp, err := req.Run(ctx)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.Text), nil
}

// SynthesizeWhatsAppVoice synthesizes spoken text into WhatsApp-compatible audio bytes.
func SynthesizeWhatsAppVoice(ctx context.Context, spokenText, voicePref string) (*WhatsAppSynthesizedAudio, error) {
	text := strings.TrimSpace(spokenText)
	if text == "" {
		return nil, errors.New("spoken text is empty")
	}

	var cfg AIConfig
	if svc := From(ctx); svc != nil {
		cfg = svc.AIConfig
	}
	provider := cmp.Or(strings.TrimSpace(cfg.AudioProvider), "openai")
	model := strings.TrimSpace(cfg.AudioModel)
	defaultVoice := cmp.Or(strings.TrimSpace(cfg.AudioVoice), WhatsAppVoicePrefFemale)

	req := ai.Audio(text).
		Provider(ai.Provider(provider)).
		Instructions("Speak clearly, warmly, and concisely at a natural conversational pace.").
		Timeout(30 * time.Second)
	if model != "" {
		req = req.Model(model)
	}

	resolvedVoice := NormalizeWhatsAppVoicePref(cmp.Or(voicePref, defaultVoice))
	switch resolvedVoice {
	case WhatsAppVoicePrefMale:
		req = req.Male()
	case WhatsAppVoicePrefFemale:
		req = req.Female()
	default:
		req = req.Voice(resolvedVoice)
	}

	switch strings.ToLower(provider) {
	case "", "openai":
		req = req.ProviderOption("openai", "response_format", "opus")
	case "eleven":
		req = req.ProviderOption("eleven", "output_format", "opus_48000_32")
	}

	resp, err := req.Run(ctx)
	if err != nil {
		return nil, err
	}

	outProvider := cmp.Or(resp.Provider, provider)
	outModel := cmp.Or(resp.Model, model)
	mime := strings.ToLower(strings.TrimSpace(strings.Split(resp.MimeType, ";")[0]))

	if mime == "audio/ogg" || mime == "audio/opus" || (len(resp.Bytes) >= 4 && string(resp.Bytes[:4]) == "OggS") {
		return &WhatsAppSynthesizedAudio{
			Bytes:     resp.Bytes,
			MimeType:  "audio/ogg",
			Filename:  "reply.ogg",
			VoiceNote: true,
			Provider:  outProvider,
			Model:     outModel,
		}, nil
	}

	switch mime {
	case "audio/mpeg", "audio/mp3":
		return &WhatsAppSynthesizedAudio{
			Bytes:     resp.Bytes,
			MimeType:  "audio/mpeg",
			Filename:  "reply.mp3",
			VoiceNote: false,
			Provider:  outProvider,
			Model:     outModel,
		}, nil
	case "audio/aac":
		return &WhatsAppSynthesizedAudio{
			Bytes:     resp.Bytes,
			MimeType:  "audio/aac",
			Filename:  "reply.aac",
			VoiceNote: false,
			Provider:  outProvider,
			Model:     outModel,
		}, nil
	case "audio/mp4":
		return &WhatsAppSynthesizedAudio{
			Bytes:     resp.Bytes,
			MimeType:  "audio/mp4",
			Filename:  "reply.m4a",
			VoiceNote: false,
			Provider:  outProvider,
			Model:     outModel,
		}, nil
	case "audio/wav":
		oggBytes, err := transcodeWavToOpusOgg(ctx, resp.Bytes)
		if err != nil {
			return nil, err
		}
		return &WhatsAppSynthesizedAudio{
			Bytes:     oggBytes,
			MimeType:  "audio/ogg",
			Filename:  "reply.ogg",
			VoiceNote: true,
			Provider:  outProvider,
			Model:     outModel,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported synthesized audio format: %q", resp.MimeType)
	}
}

func transcodeWavToOpusOgg(ctx context.Context, wavBytes []byte) ([]byte, error) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("ffmpeg is required to transcode audio/wav to audio/ogg opus: %w", err)
	}

	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-i", "pipe:0",
		"-c:a", "libopus",
		"-b:a", "32k",
		"-ac", "1",
		"-application", "voip",
		"-f", "ogg",
		"pipe:1",
	)
	cmd.Stdin = bytes.NewReader(wavBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg wav-to-opus transcode failed: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("ffmpeg wav-to-opus transcode failed: %w", err)
	}
	if stdout.Len() == 0 {
		return nil, errors.New("ffmpeg wav-to-opus transcode produced empty output")
	}
	return stdout.Bytes(), nil
}

func cleanVoiceText(text string) string {
	s := waVoiceCodeBlockRe.ReplaceAllString(text, " ")
	s = waVoiceMDLinkRe.ReplaceAllString(s, "$1")
	s = waVoiceRawURLRe.ReplaceAllString(s, "")
	s = waVoiceTableSepRe.ReplaceAllString(s, " ")
	s = waVoiceHeadingRe.ReplaceAllString(s, "")
	s = waVoiceBlockquoteRe.ReplaceAllString(s, "")
	s = waVoiceBulletRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "|", ", ")
	s = strings.NewReplacer("*", "", "_", "", "~", "", "`", "").Replace(s)

	s = replaceCurrency(waVoiceNairaRe, s, "naira")
	s = replaceCurrency(waVoiceNGNRe, s, "naira")
	s = replaceCurrency(waVoiceDollarRe, s, "dollars")
	s = replaceCurrency(waVoiceUSDRe, s, "dollars")

	s = stripDecorativeEmojis(s)
	s = waVoiceMultiSpaceRe.ReplaceAllString(s, " ")
	s = waVoiceSpaceBeforePunc.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

func replaceCurrency(re *regexp.Regexp, s, unit string) string {
	return re.ReplaceAllStringFunc(s, func(match string) string {
		parts := re.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		amount := strings.TrimSuffix(parts[1], ".00")
		return amount + " " + unit
	})
}

func stripDecorativeEmojis(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if isDecorativeEmojiRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isDecorativeEmojiRune(r rune) bool {
	switch {
	case r == 0x200D || r == 0x20E3 || r == 0xFE0E || r == 0xFE0F:
		return true
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x2300 && r <= 0x23FF:
		return true
	case r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r >= 0x25AA && r <= 0x25FE:
		return true
	case r >= 0x2194 && r <= 0x21AA:
		return true
	case r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139 ||
		r == 0x2934 || r == 0x2935 || r == 0x3030 || r == 0x303D ||
		r == 0x3297 || r == 0x3299:
		return true
	default:
		return false
	}
}

func truncateVoiceAtSentence(text string, maxRunes int) string {
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}

	window := string(runes[:maxRunes])
	minCut := maxRunes / 3
	best := -1
	for _, sep := range []string{". ", "! ", "? "} {
		if idx := strings.LastIndex(window, sep); idx >= 0 {
			runeIdx := utf8.RuneCountInString(window[:idx]) + 1
			if runeIdx > best && runeIdx >= minCut {
				best = runeIdx
			}
		}
	}
	if best > 0 {
		return strings.TrimSpace(string(runes[:best]))
	}

	if idx := strings.LastIndex(window, " "); idx > 0 {
		runeIdx := utf8.RuneCountInString(window[:idx])
		if runeIdx >= minCut {
			return strings.TrimRight(string(runes[:runeIdx]), " ,;:-") + "..."
		}
	}
	return strings.TrimRight(window, " ,;:-") + "..."
}
