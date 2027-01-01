package services

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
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

	WhatsAppMaxVoiceDuration   = 3 * time.Minute
	WhatsAppMaxTranscriptRunes = 4_000

	waVoiceScriptMaxRunes = 650
)

var (
	ErrWhatsAppAudioEmpty      = errors.New("audio payload is empty")
	ErrWhatsAppAudioTooLarge   = errors.New("audio payload exceeds maximum allowed size")
	ErrWhatsAppAudioTooLong    = errors.New("audio duration exceeds maximum allowed limit")
	ErrWhatsAppAudioUnverified = errors.New("audio format or duration could not be verified")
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
	waVoiceCodeFenceMarkRe = regexp.MustCompile("(?m)^\\s*```[a-zA-Z0-9_-]*\\s*$")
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

// ResolveWhatsAppVoicePref returns the effective WhatsApp voice preference, falling back
// to the configured AI_AUDIO_VOICE default (and finally "female") when sessionPref is unset.
func ResolveWhatsAppVoicePref(ctx context.Context, sessionPref *string) string {
	if sessionPref != nil {
		if trimmed := strings.TrimSpace(*sessionPref); trimmed != "" {
			return NormalizeWhatsAppVoicePref(trimmed)
		}
	}
	var defaultVoice string
	if svc := From(ctx); svc != nil {
		defaultVoice = strings.TrimSpace(svc.AIConfig.AudioVoice)
	}
	return NormalizeWhatsAppVoicePref(cmp.Or(defaultVoice, WhatsAppVoicePrefFemale))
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
	if !hasCodeOrTable && cleaned == "" {
		return ""
	}

	if hasCodeOrTable || utf8.RuneCountInString(cleaned) > waVoiceScriptMaxRunes {
		summaryInput := cleanVoiceTextForSummary(replyText)
		if summaryInput == "" {
			return ""
		}
		prompt := "Rewrite the following Farmwell assistant reply into a concise, natural spoken voice note of 2 to 4 short sentences (under 500 characters). Preserve key numbers, farm names, dates, and status accurately. Output only the spoken script with no markdown or emojis:\n\n" + summaryInput
		if resp, err := ai.Prompt(prompt).Model(ai.Cheapest).Timeout(15 * time.Second).Run(ctx); err == nil && resp != nil {
			if rewritten := cleanVoiceText(resp.Text); rewritten != "" {
				return rewritten
			}
		}
		return truncateVoiceAtSentence(cmp.Or(cleaned, summaryInput), waVoiceScriptMaxRunes)
	}

	return cleaned
}

// TruncateWhatsAppTranscript trims whitespace and caps a transcript at maxRunes.
func TruncateWhatsAppTranscript(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(text)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	return strings.TrimSpace(string([]rune(trimmed)[:maxRunes]))
}

// ValidateWhatsAppAudioForTranscription rejects empty, oversized, unverified,
// or excessively long audio payloads before invoking paid STT.
func ValidateWhatsAppAudioForTranscription(audioBytes []byte, mimeType string) error {
	if len(audioBytes) == 0 {
		return ErrWhatsAppAudioEmpty
	}
	if len(audioBytes) > WhatsAppMaxAudioBytes {
		return ErrWhatsAppAudioTooLarge
	}
	dur, ok := InspectWhatsAppAudioDuration(audioBytes, mimeType)
	if !ok {
		return ErrWhatsAppAudioUnverified
	}
	if dur > WhatsAppMaxVoiceDuration {
		return fmt.Errorf("%w (%s > %s)", ErrWhatsAppAudioTooLong, dur.Round(time.Second), WhatsAppMaxVoiceDuration)
	}
	return nil
}

// InspectWhatsAppAudioDuration parses the container duration for WhatsApp audio formats
// (OGG/Opus/Vorbis, AMR-NB/WB, MP4/M4A, MP3, ADTS AAC) without external dependencies.
func InspectWhatsAppAudioDuration(audioBytes []byte, mimeType string) (time.Duration, bool) {
	if len(audioBytes) == 0 {
		return 0, false
	}
	mime := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch mime {
	case "audio/ogg":
		return inspectOggDuration(audioBytes)
	case "audio/amr":
		return inspectAMRDuration(audioBytes)
	case "audio/mp4":
		return inspectMP4Duration(audioBytes)
	case "audio/mpeg", "audio/mp3":
		return inspectMP3Duration(audioBytes)
	case "audio/aac":
		return inspectADTSDuration(audioBytes)
	}

	switch {
	case bytes.HasPrefix(audioBytes, []byte("OggS")):
		return inspectOggDuration(audioBytes)
	case bytes.HasPrefix(audioBytes, []byte("#!AMR")):
		return inspectAMRDuration(audioBytes)
	case len(audioBytes) >= 8 && bytes.Equal(audioBytes[4:8], []byte("ftyp")):
		return inspectMP4Duration(audioBytes)
	case bytes.HasPrefix(audioBytes, []byte("ID3")):
		return inspectMP3Duration(audioBytes)
	case len(audioBytes) >= 2 && audioBytes[0] == 0xFF && (audioBytes[1]&0xF0) == 0xF0:
		if dur, ok := inspectADTSDuration(audioBytes); ok {
			return dur, true
		}
		return inspectMP3Duration(audioBytes)
	default:
		return 0, false
	}
}

func waCappedDurationOverflow() time.Duration {
	return WhatsAppMaxVoiceDuration + time.Second
}

func waAddDurationCapped(total, add time.Duration) time.Duration {
	capVal := waCappedDurationOverflow()
	if total >= capVal || add >= capVal || add > capVal-total {
		return capVal
	}
	return total + add
}

func waDurationFromSamples(samples, rate uint64) time.Duration {
	if rate == 0 || samples == 0 {
		return 0
	}
	capVal := waCappedDurationOverflow()
	capSecs := uint64(capVal / time.Second)
	secs := samples / rate
	if secs > capSecs {
		return capVal
	}
	rem := samples % rate
	dur := time.Duration(secs) * time.Second
	frac := time.Duration(rem) * time.Second / time.Duration(rate)
	return waAddDurationCapped(dur, frac)
}

func waOggPageCRC(page []byte) uint32 {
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

func waOpusPacketSamples(head []byte, totalLen int) (uint64, bool) {
	if totalLen < 1 || len(head) < 1 {
		return 0, false
	}
	toc := head[0]
	cfg := toc >> 3
	c := toc & 0x03

	var frameSamples uint64
	switch {
	case cfg < 12:
		frameSamples = [4]uint64{480, 960, 1920, 2880}[cfg%4]
	case cfg < 16:
		frameSamples = [2]uint64{480, 960}[cfg%2]
	default:
		frameSamples = [4]uint64{120, 240, 480, 960}[cfg%4]
	}

	var frameCount uint64
	switch c {
	case 0:
		frameCount = 1
	case 1, 2:
		frameCount = 2
	case 3:
		if totalLen < 2 || len(head) < 2 {
			return 0, false
		}
		m := uint64(head[1] & 0x3F)
		if m < 1 || m > 48 || m*frameSamples > 5760 {
			return 0, false
		}
		frameCount = m
	}

	return frameCount * frameSamples, true
}

func inspectOggDuration(b []byte) (time.Duration, bool) {
	type oggStream struct {
		nextPageSeq     uint32
		ended           bool
		preSkip         uint64
		headerPackets   int
		packetHead      [12]byte
		packetHeadLen   int
		packetTotalLen  int
		inPacket        bool
		packetSamples   uint64
		endTrim         uint64
		hasAudioGranule bool
		lastGranule     uint64
		sawAudio        bool
	}

	streams := make(map[uint32]*oggStream)
	var totalDuration time.Duration
	sawValid := false

	flushStream := func(st *oggStream) bool {
		if st == nil || st.headerPackets < 2 || !st.sawAudio || st.inPacket {
			return false
		}
		sawValid = true
		samples := st.packetSamples
		if samples > st.endTrim {
			samples -= st.endTrim
		} else {
			samples = 0
		}
		if samples > st.preSkip {
			samples -= st.preSkip
		} else {
			samples = 0
		}
		totalDuration = waAddDurationCapped(totalDuration, waDurationFromSamples(samples, 48000))
		return true
	}

	pos := 0
	for pos+27 <= len(b) {
		if !bytes.Equal(b[pos:pos+4], []byte("OggS")) || b[pos+4] != 0 {
			return 0, false
		}
		headerType := b[pos+5]
		granule := binary.LittleEndian.Uint64(b[pos+6 : pos+14])
		serial := binary.LittleEndian.Uint32(b[pos+14 : pos+18])
		pageSeq := binary.LittleEndian.Uint32(b[pos+18 : pos+22])
		expectedCRC := binary.LittleEndian.Uint32(b[pos+22 : pos+26])
		numSegs := int(b[pos+26])
		segEnd := pos + 27 + numSegs
		if segEnd > len(b) {
			return 0, false
		}
		payloadLen := 0
		for i := 0; i < numSegs; i++ {
			payloadLen += int(b[pos+27+i])
		}
		pageEnd := segEnd + payloadLen
		if pageEnd > len(b) {
			return 0, false
		}
		page := b[pos:pageEnd]
		if waOggPageCRC(page) != expectedCRC {
			return 0, false
		}
		isCont := headerType&0x01 != 0
		isBOS := headerType&0x02 != 0
		isEOS := headerType&0x04 != 0

		st := streams[serial]
		if isBOS {
			if pageSeq != 0 || isCont {
				return 0, false
			}
			if st != nil {
				if !st.ended || !flushStream(st) {
					return 0, false
				}
			}
			st = &oggStream{nextPageSeq: 1}
			streams[serial] = st
		} else {
			if st == nil || st.ended || pageSeq != st.nextPageSeq {
				return 0, false
			}
			st.nextPageSeq++
		}
		if isCont != st.inPacket {
			return 0, false
		}

		payloadOff := segEnd
		var (
			pageAudioPackets  int
			pageAudioSamples  uint64
			lastPacketSamples uint64
		)
		for i := 0; i < numSegs; i++ {
			segLen := int(b[pos+27+i])
			seg := b[payloadOff : payloadOff+segLen]
			payloadOff += segLen

			st.inPacket = true
			if st.packetHeadLen < len(st.packetHead) {
				n := copy(st.packetHead[st.packetHeadLen:], seg)
				st.packetHeadLen += n
			}
			st.packetTotalLen += segLen

			if segLen < 255 {
				head := st.packetHead[:st.packetHeadLen]
				totalLen := st.packetTotalLen
				st.inPacket = false
				st.packetHeadLen = 0
				st.packetTotalLen = 0

				switch st.headerPackets {
				case 0:
					if !isBOS || totalLen < 19 || !bytes.HasPrefix(head, []byte("OpusHead")) {
						return 0, false
					}
					st.preSkip = uint64(binary.LittleEndian.Uint16(head[10:12]))
					st.headerPackets = 1
				case 1:
					if totalLen < 8 || !bytes.HasPrefix(head, []byte("OpusTags")) {
						return 0, false
					}
					st.headerPackets = 2
				default:
					pktSamples, ok := waOpusPacketSamples(head, totalLen)
					if !ok {
						return 0, false
					}
					if pktSamples > math.MaxUint64-pageAudioSamples || pktSamples > math.MaxUint64-st.packetSamples {
						return waCappedDurationOverflow(), true
					}
					pageAudioPackets++
					pageAudioSamples += pktSamples
					lastPacketSamples = pktSamples
					st.packetSamples += pktSamples
					st.sawAudio = true
				}
			}
		}

		if pageAudioPackets == 0 {
			if !st.sawAudio {
				if granule != 0 && granule != ^uint64(0) {
					return 0, false
				}
			} else if granule != ^uint64(0) {
				return 0, false
			}
		} else {
			if granule == ^uint64(0) {
				return 0, false
			}
			if granule > math.MaxInt64 {
				return waCappedDurationOverflow(), true
			}
			if st.hasAudioGranule {
				if granule < st.lastGranule {
					return 0, false
				}
				delta := granule - st.lastGranule
				if isEOS {
					if delta > pageAudioSamples {
						return 0, false
					}
					trim := pageAudioSamples - delta
					if trim >= lastPacketSamples {
						return 0, false
					}
					st.endTrim = trim
				} else if delta != pageAudioSamples {
					return 0, false
				}
			} else {
				if isEOS {
					if granule < pageAudioSamples {
						trim := pageAudioSamples - granule
						if trim >= lastPacketSamples {
							return 0, false
						}
						st.endTrim = trim
					}
				} else if granule < pageAudioSamples {
					return 0, false
				}
				st.hasAudioGranule = true
			}
			st.lastGranule = granule
		}

		if isEOS {
			if st.inPacket {
				return 0, false
			}
			st.ended = true
		}

		pos = pageEnd
	}
	if pos != len(b) {
		return 0, false
	}

	for _, st := range streams {
		if !flushStream(st) {
			return 0, false
		}
	}
	if !sawValid {
		return 0, false
	}
	return totalDuration, true
}

func inspectAMRDuration(b []byte) (time.Duration, bool) {
	var (
		pos   int
		sizes [16]int
		isWB  bool
	)
	switch {
	case bytes.HasPrefix(b, []byte("#!AMR-WB\n")):
		pos = 9
		isWB = true
		sizes = [16]int{17, 23, 32, 36, 40, 46, 50, 58, 60, 5, 0, 0, 0, 0, 0, 0}
	case bytes.HasPrefix(b, []byte("#!AMR\n")):
		pos = 6
		sizes = [16]int{12, 13, 15, 17, 19, 20, 26, 31, 5, 0, 0, 0, 0, 0, 0, 0}
	default:
		return 0, false
	}

	maxFrames := uint64(waCappedDurationOverflow() / (20 * time.Millisecond))
	var frames uint64
	for pos < len(b) {
		ft := (b[pos] >> 3) & 0x0F
		if isWB {
			if ft > 9 && ft != 15 {
				return 0, false
			}
		} else {
			if ft > 8 && ft != 15 {
				return 0, false
			}
		}
		frameLen := 1 + sizes[ft]
		if pos+frameLen > len(b) {
			return 0, false
		}
		frames++
		if frames > maxFrames {
			return waCappedDurationOverflow(), true
		}
		pos += frameLen
	}
	if frames == 0 {
		return 0, false
	}
	return time.Duration(frames) * 20 * time.Millisecond, true
}

func inspectMP4Duration(b []byte) (time.Duration, bool) {
	var (
		maxDur  time.Duration
		found   bool
		invalid bool
	)
	type mdiaState struct {
		timescale   uint32
		sttsSamples uint64
		sttsSeen    bool
		sttsOver    bool
	}
	recordDur := func(dur time.Duration) {
		found = true
		if dur > maxDur {
			maxDur = dur
		}
	}
	var walk func(start, end, depth int, mdia *mdiaState)
	walk = func(start, end, depth int, mdia *mdiaState) {
		if invalid || depth > 8 {
			invalid = true
			return
		}
		pos := start
		for pos+8 <= end {
			size32 := binary.BigEndian.Uint32(b[pos : pos+4])
			boxType := string(b[pos+4 : pos+8])
			headerSize := 8
			boxSize := uint64(size32)
			switch size32 {
			case 0:
				boxSize = uint64(end - pos)
			case 1:
				if pos+16 > end {
					invalid = true
					return
				}
				headerSize = 16
				boxSize = binary.BigEndian.Uint64(b[pos+8 : pos+16])
			}
			if boxSize < uint64(headerSize) || boxSize > uint64(end-pos) {
				invalid = true
				return
			}
			bodyStart := pos + headerSize
			boxEnd := pos + int(boxSize)
			switch boxType {
			case "moof":
				// Fragmented MP4 can carry additional media duration beyond mvhd/mdhd.
				invalid = true
				return
			case "moov", "trak", "minf", "stbl":
				walk(bodyStart, boxEnd, depth+1, mdia)
			case "mdia":
				st := &mdiaState{}
				walk(bodyStart, boxEnd, depth+1, st)
				if !invalid && st.sttsSeen {
					if st.sttsOver {
						recordDur(waCappedDurationOverflow())
					} else if st.timescale > 0 {
						recordDur(waDurationFromSamples(st.sttsSamples, uint64(st.timescale)))
					}
				}
			case "mvhd", "mdhd":
				if ts, dur, ok := parseMP4HeaderFields(b[bodyStart:boxEnd], boxType); ok {
					if boxType == "mdhd" && mdia != nil {
						mdia.timescale = ts
					}
					recordDur(waDurationFromSamples(dur, uint64(ts)))
				}
			case "stts":
				if mdia != nil {
					samples, over, ok := parseMP4STTSSamples(b[bodyStart:boxEnd])
					if !ok {
						invalid = true
						return
					}
					mdia.sttsSeen = true
					if over || samples > math.MaxUint64-mdia.sttsSamples {
						mdia.sttsOver = true
					} else {
						mdia.sttsSamples += samples
					}
				}
			}
			if invalid {
				return
			}
			pos = boxEnd
		}
		if pos != end {
			invalid = true
		}
	}
	walk(0, len(b), 0, nil)
	if invalid || !found {
		return 0, false
	}
	return maxDur, true
}

func parseMP4HeaderFields(body []byte, boxType string) (uint32, uint64, bool) {
	if len(body) < 16 {
		return 0, 0, false
	}
	version := body[0]
	var (
		timescale uint32
		duration  uint64
	)
	switch boxType {
	case "mvhd", "mdhd":
		if version == 0 {
			if len(body) < 20 {
				return 0, 0, false
			}
			timescale = binary.BigEndian.Uint32(body[12:16])
			duration = uint64(binary.BigEndian.Uint32(body[16:20]))
		} else if version == 1 {
			if len(body) < 32 {
				return 0, 0, false
			}
			timescale = binary.BigEndian.Uint32(body[20:24])
			duration = binary.BigEndian.Uint64(body[24:32])
		} else {
			return 0, 0, false
		}
	default:
		return 0, 0, false
	}
	if timescale == 0 {
		return 0, 0, false
	}
	return timescale, duration, true
}

func parseMP4STTSSamples(body []byte) (uint64, bool, bool) {
	if len(body) < 8 {
		return 0, false, false
	}
	entryCount := binary.BigEndian.Uint32(body[4:8])
	avail := len(body) - 8
	if uint64(entryCount) > uint64(avail/8) {
		return 0, false, false
	}
	var total uint64
	for i := uint32(0); i < entryCount; i++ {
		off := 8 + int(i)*8
		count := uint64(binary.BigEndian.Uint32(body[off : off+4]))
		delta := uint64(binary.BigEndian.Uint32(body[off+4 : off+8]))
		if count > 0 && delta > math.MaxUint64/count {
			return 0, true, true
		}
		prod := count * delta
		if prod > math.MaxUint64-total {
			return 0, true, true
		}
		total += prod
	}
	return total, false, true
}

func inspectMP3Duration(b []byte) (time.Duration, bool) {
	pos := 0
	end := len(b)
	if len(b) >= 10 && bytes.HasPrefix(b, []byte("ID3")) {
		flags := b[5]
		if b[6]&0x80 != 0 || b[7]&0x80 != 0 || b[8]&0x80 != 0 || b[9]&0x80 != 0 {
			return 0, false
		}
		id3Size := (int(b[6]) << 21) | (int(b[7]) << 14) | (int(b[8]) << 7) | int(b[9])
		pos = 10 + id3Size
		if flags&0x10 != 0 {
			pos += 10
		}
		if pos > end {
			return 0, false
		}
	}
	if end-pos >= 128 && bytes.HasPrefix(b[end-128:end], []byte("TAG")) {
		end -= 128
	}

	var (
		bitrateV1L1 = [16]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}
		bitrateV1L2 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}
		bitrateV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
		bitrateV2L1 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}
		bitrateV2L2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
		srV1        = [4]int{44100, 48000, 32000, 0}
		srV2        = [4]int{22050, 24000, 16000, 0}
		srV25       = [4]int{11025, 12000, 8000, 0}
	)

	var (
		totalDuration time.Duration
		frames        int
	)
	for pos+4 <= end {
		if b[pos] != 0xFF || (b[pos+1]&0xE0) != 0xE0 {
			return 0, false
		}
		versionBits := (b[pos+1] >> 3) & 0x03
		layerBits := (b[pos+1] >> 1) & 0x03
		bitrateIdx := (b[pos+2] >> 4) & 0x0F
		srIdx := (b[pos+2] >> 2) & 0x03
		padding := int((b[pos+2] >> 1) & 0x01)
		if versionBits == 1 || layerBits == 0 || bitrateIdx == 0 || bitrateIdx == 15 || srIdx == 3 {
			return 0, false
		}

		var sampleRate int
		switch versionBits {
		case 3:
			sampleRate = srV1[srIdx]
		case 2:
			sampleRate = srV2[srIdx]
		case 0:
			sampleRate = srV25[srIdx]
		}
		var bitrateKbps int
		switch {
		case versionBits == 3 && layerBits == 3:
			bitrateKbps = bitrateV1L1[bitrateIdx]
		case versionBits == 3 && layerBits == 2:
			bitrateKbps = bitrateV1L2[bitrateIdx]
		case versionBits == 3 && layerBits == 1:
			bitrateKbps = bitrateV1L3[bitrateIdx]
		case layerBits == 3:
			bitrateKbps = bitrateV2L1[bitrateIdx]
		default:
			bitrateKbps = bitrateV2L2[bitrateIdx]
		}
		if sampleRate == 0 || bitrateKbps == 0 {
			return 0, false
		}

		var frameLen, samples int
		if layerBits == 3 { // Layer I
			frameLen = (12*(bitrateKbps*1000)/sampleRate + padding) * 4
			samples = 384
		} else {
			coeff := 144
			samples = 1152
			if versionBits != 3 && layerBits == 1 { // MPEG2/2.5 Layer III
				coeff = 72
				samples = 576
			}
			frameLen = coeff*(bitrateKbps*1000)/sampleRate + padding
		}
		if frameLen < 4 || pos+frameLen > end {
			return 0, false
		}
		frames++
		totalDuration = waAddDurationCapped(totalDuration, waDurationFromSamples(uint64(samples), uint64(sampleRate)))
		if totalDuration >= waCappedDurationOverflow() {
			return totalDuration, true
		}
		pos += frameLen
	}
	if frames == 0 || pos != end {
		return 0, false
	}
	return totalDuration, true
}

func inspectADTSDuration(b []byte) (time.Duration, bool) {
	sampleRates := [16]int{
		96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050,
		16000, 12000, 11025, 8000, 7350, 0, 0, 0,
	}
	var (
		totalDuration time.Duration
		frames        int
		pos           int
	)
	for pos+7 <= len(b) {
		if b[pos] != 0xFF || (b[pos+1]&0xF0) != 0xF0 || ((b[pos+1]>>1)&0x03) != 0 {
			return 0, false
		}
		minHeaderLen := 7
		if b[pos+1]&0x01 == 0 {
			minHeaderLen = 9
		}
		sfIdx := (b[pos+2] >> 2) & 0x0F
		sr := sampleRates[sfIdx]
		if sr == 0 {
			return 0, false
		}
		frameLen := (int(b[pos+3]&0x03) << 11) | (int(b[pos+4]) << 3) | (int(b[pos+5]) >> 5)
		if frameLen < minHeaderLen || pos+frameLen > len(b) {
			return 0, false
		}
		rawBlocks := uint64(b[pos+6]&0x03) + 1
		frames++
		totalDuration = waAddDurationCapped(totalDuration, waDurationFromSamples(rawBlocks*1024, uint64(sr)))
		if totalDuration >= waCappedDurationOverflow() {
			return totalDuration, true
		}
		pos += frameLen
	}
	if frames == 0 || pos != len(b) {
		return 0, false
	}
	return totalDuration, true
}

// TranscribeWhatsAppAudio transcribes inbound WhatsApp voice/audio bytes using the configured AI provider.
func TranscribeWhatsAppAudio(ctx context.Context, audioBytes []byte, mimeType, filename string) (string, error) {
	if err := ValidateWhatsAppAudioForTranscription(audioBytes, mimeType); err != nil {
		return "", err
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
	return TruncateWhatsAppTranscript(resp.Text, WhatsAppMaxTranscriptRunes), nil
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
	default:
		return nil, fmt.Errorf("unsupported synthesized audio format: %q", resp.MimeType)
	}
}

func cleanVoiceText(text string) string {
	return normalizeVoiceBody(waVoiceCodeBlockRe.ReplaceAllString(text, " "))
}

// cleanVoiceTextForSummary preserves fenced code/table contents so the LLM summarizer
// can read tabular metrics instead of dropping them before condensation.
func cleanVoiceTextForSummary(text string) string {
	withoutFences := waVoiceCodeFenceMarkRe.ReplaceAllString(text, "\n")
	withoutFences = strings.ReplaceAll(withoutFences, "```", " ")
	return normalizeVoiceBody(withoutFences)
}

func normalizeVoiceBody(text string) string {
	s := waVoiceMDLinkRe.ReplaceAllString(text, "$1")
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
