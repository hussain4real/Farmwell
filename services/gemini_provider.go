package services

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/str"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

// Compile-time assertions confirming GeminiProvider satisfies all text and non-text
// capability interfaces replaced when RegisterProvider("gemini", ...) runs.
var (
	_ ai.TextProvider           = (*GeminiProvider)(nil)
	_ ai.EmbeddingProvider      = (*GeminiProvider)(nil)
	_ ai.ClassificationProvider = (*GeminiProvider)(nil)
	_ ai.ImageProvider          = (*GeminiProvider)(nil)
	_ ai.AudioProvider          = (*GeminiProvider)(nil)
	_ ai.TranscriptionProvider  = (*GeminiProvider)(nil)
)

// GeminiProvider wraps the built-in Laravel Go Gemini provider to fix Gemini
// Interactions v1beta step-based SSE tool call streaming and multi-turn thought
// replay without losing assistant model_output text.
type GeminiProvider struct {
	ai.EmbeddingProvider
	ai.ClassificationProvider
	ai.ImageProvider
	ai.AudioProvider
	ai.TranscriptionProvider

	name     string
	cfg      config.AIGemini
	client   *http.Client
	baseText ai.TextProvider
}

// NewGeminiProvider returns a GeminiProvider using the default HTTP client.
func NewGeminiProvider(aiCfg config.AI, basePath string) *GeminiProvider {
	return NewGeminiProviderWithClient(aiCfg, basePath, &http.Client{Timeout: 0})
}

// NewGeminiProviderWithClient returns a GeminiProvider backed by client (used in tests).
func NewGeminiProviderWithClient(aiCfg config.AI, basePath string, client *http.Client) *GeminiProvider {
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	cfg := aiCfg.Gemini
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultGeminiBaseURL
	}

	baseReg := ai.NewRegistry(aiCfg, basePath)
	base, ok := baseReg.Provider("gemini")
	if !ok {
		panic("services: built-in gemini provider missing from ai registry")
	}

	emb, ok := base.(ai.EmbeddingProvider)
	if !ok {
		panic("services: built-in gemini provider missing EmbeddingProvider")
	}
	cls, ok := base.(ai.ClassificationProvider)
	if !ok {
		panic("services: built-in gemini provider missing ClassificationProvider")
	}
	img, ok := base.(ai.ImageProvider)
	if !ok {
		panic("services: built-in gemini provider missing ImageProvider")
	}
	aud, ok := base.(ai.AudioProvider)
	if !ok {
		panic("services: built-in gemini provider missing AudioProvider")
	}
	tr, ok := base.(ai.TranscriptionProvider)
	if !ok {
		panic("services: built-in gemini provider missing TranscriptionProvider")
	}

	return &GeminiProvider{
		EmbeddingProvider:      emb,
		ClassificationProvider: cls,
		ImageProvider:          img,
		AudioProvider:          aud,
		TranscriptionProvider:  tr,
		name:                   "gemini",
		cfg:                    cfg,
		client:                 client,
		baseText:               base,
	}
}

// Name returns the provider identifier ("gemini").
func (p *GeminiProvider) Name() string {
	return p.name
}

// DefaultModel delegates tier-to-model resolution to the built-in Gemini provider.
func (p *GeminiProvider) DefaultModel(model ai.Model) string {
	return p.baseText.DefaultModel(model)
}

func (p *GeminiProvider) endpoint(stream bool) string {
	base := strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/")
	if !strings.HasSuffix(base, "/v1beta") {
		base += "/v1beta"
	}
	if stream {
		return base + "/interactions?alt=sse"
	}
	return base + "/interactions"
}

func (p *GeminiProvider) headers(req ai.TextRequest) (map[string]string, error) {
	if p.cfg.APIKey == "" {
		return nil, fmt.Errorf("ai: provider %q has no API key configured", p.name)
	}
	h := map[string]string{
		"x-goog-api-key": p.cfg.APIKey,
	}
	maps.Copy(h, p.cfg.Headers)
	maps.Copy(h, req.Headers)
	return h, nil
}

func (p *GeminiProvider) buildBody(req ai.TextRequest, stream bool) map[string]any {
	body := map[string]any{
		"model": req.Model,
		"store": false,
		"input": encodeGeminiInput(p.name, req.Messages),
	}
	if stream {
		body["stream"] = true
	}

	var sysParts []string
	if req.Instructions != "" {
		sysParts = append(sysParts, req.Instructions)
	}
	for _, msg := range req.Messages {
		if msg.Role == ai.RoleSystem {
			if t := msg.Text(); t != "" {
				sysParts = append(sysParts, t)
			}
		}
	}
	if len(sysParts) > 0 {
		body["system_instruction"] = strings.Join(sysParts, "\n\n")
	}

	if len(req.Tools) > 0 {
		tools := encodeGeminiTools(req.Tools)
		if len(tools) > 0 {
			body["tools"] = tools
		}
	}

	if req.OutputSchema != nil && len(req.OutputSchema.Raw) > 0 {
		body["response_format"] = map[string]any{
			"type":      "text",
			"mime_type": "application/json",
			"schema":    convertGeminiSchema(req.OutputSchema.Raw),
		}
	}

	genConfig := map[string]any{}
	if req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
		genConfig["max_output_tokens"] = *req.MaxOutputTokens
	}
	if req.Temperature != nil {
		genConfig["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		genConfig["top_p"] = *req.TopP
	}
	if len(req.StopSequences) > 0 {
		genConfig["stop_sequences"] = req.StopSequences
	}
	if level := encodeGeminiThinkingLevel(req.Reasoning); level != "" {
		genConfig["thinking_level"] = level
	}
	if tc := encodeGeminiToolChoice(req.ToolChoice); tc != nil {
		genConfig["tool_choice"] = tc
	}
	if len(genConfig) > 0 {
		body["generation_config"] = genConfig
	}

	if sub, ok := req.ProviderOptions["gemini"].(map[string]any); ok {
		maps.Copy(body, sub)
	}

	return body
}

// GenerateText executes a single non-streaming Gemini Interactions request.
func (p *GeminiProvider) GenerateText(ctx context.Context, req ai.TextRequest) (ai.TextStep, error) {
	headers, err := p.headers(req)
	if err != nil {
		return ai.TextStep{}, err
	}
	raw, err := p.doJSONRequest(ctx, p.endpoint(false), headers, p.buildBody(req, false), req.Timeout)
	if err != nil {
		return ai.TextStep{}, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ai.TextStep{}, &ai.ProviderError{
			Provider: p.name,
			Message:  fmt.Sprintf("decoding Gemini response: %v", err),
			Err:      err,
		}
	}
	if errObj := geminiMapField(parsed, "error"); errObj != nil {
		return ai.TextStep{}, classifyGeminiHTTPError(p.name, http.StatusInternalServerError, nil, raw)
	}
	if geminiStringField(parsed, "status") == "failed" {
		return ai.TextStep{}, classifyGeminiHTTPError(p.name, http.StatusInternalServerError, nil, raw)
	}
	return parseGeminiResponse(p.name, req.Model, parsed, raw), nil
}

type geminiStreamStep struct {
	index       int
	kind        string
	callID      string
	callName    string
	initialArgs string
	argBuf      strings.Builder
	thoughtBuf  strings.Builder
	signature   string
	finalized   bool
}

// StreamText executes a streaming Gemini Interactions v1beta SSE request.
func (p *GeminiProvider) StreamText(ctx context.Context, req ai.TextRequest) iter.Seq2[ai.StreamChunk, error] {
	return func(yield func(ai.StreamChunk, error) bool) {
		headers, err := p.headers(req)
		if err != nil {
			yield(ai.StreamChunk{}, err)
			return
		}
		res, cancel, err := p.openSSERequest(ctx, p.endpoint(true), headers, p.buildBody(req, true), req.Timeout)
		if err != nil {
			yield(ai.StreamChunk{}, err)
			return
		}
		defer res.Body.Close()
		defer cancel()

		var (
			model            = req.Model
			responseID       string
			lastStatus       string
			usage            ai.Usage
			finishReason     = ai.FinishStop
			emittedText      bool
			emittedReplays   int
			emittedCalls     = map[string]bool{}
			activeSteps      = map[int]*geminiStreamStep{}
			stepOrder        []int
			finalInteraction map[string]any
		)

		ensureStep := func(idx int) *geminiStreamStep {
			if st, ok := activeSteps[idx]; ok {
				return st
			}
			st := &geminiStreamStep{index: idx}
			activeSteps[idx] = st
			stepOrder = append(stepOrder, idx)
			return st
		}

		finalizeStep := func(idx int) bool {
			st, ok := activeSteps[idx]
			if !ok || st.finalized {
				return true
			}
			st.finalized = true

			switch st.kind {
			case "thought":
				if st.signature != "" {
					replayObj := map[string]any{
						"type":      "thought",
						"signature": st.signature,
					}
					if summary := st.thoughtBuf.String(); summary != "" {
						replayObj["summary"] = []map[string]any{
							{"type": "text", "text": summary},
						}
					}
					rb := ai.ReplayBlock{
						Provider: p.name,
						Kind:     "thought",
						Data:     marshalGeminiRaw(replayObj),
					}
					emittedReplays++
					if !yield(ai.StreamChunk{Kind: ai.ChunkReplayBlock, ReplayBlock: &rb}, nil) {
						return false
					}
				}
			case "function_call":
				if st.callName == "" {
					return true
				}
				callID := st.callID
				if callID == "" {
					callID = str.UUID7()
					st.callID = callID
				}
				argsRaw := strings.TrimSpace(st.argBuf.String())
				if argsRaw == "" {
					argsRaw = strings.TrimSpace(st.initialArgs)
				}
				if argsRaw == "" {
					argsRaw = "{}"
				}
				argsJSON := jsontext.Value(argsRaw)
				if !emittedCalls[callID] {
					emittedCalls[callID] = true
					tc := ai.ToolCall{
						ID:        callID,
						Name:      st.callName,
						Arguments: argsJSON,
					}
					if !yield(ai.StreamChunk{Kind: ai.ChunkToolCall, ToolCall: &tc}, nil) {
						return false
					}
				}
				var parsedArgs any = map[string]any{}
				if err := json.Unmarshal(argsJSON, &parsedArgs); err != nil {
					parsedArgs = map[string]any{}
				}
				replayObj := map[string]any{
					"type":      "function_call",
					"id":        callID,
					"name":      st.callName,
					"arguments": parsedArgs,
				}
				if st.signature != "" {
					replayObj["signature"] = st.signature
				}
				rb := ai.ReplayBlock{
					Provider: p.name,
					Kind:     "function_call",
					Data:     marshalGeminiRaw(replayObj),
				}
				emittedReplays++
				if !yield(ai.StreamChunk{Kind: ai.ChunkReplayBlock, ReplayBlock: &rb}, nil) {
					return false
				}
			}
			return true
		}

		for ev, sseErr := range httpclient.Events(res.Body) {
			if sseErr != nil {
				yield(ai.StreamChunk{}, &ai.ProviderError{Provider: p.name, Message: sseErr.Error(), Err: sseErr})
				return
			}
			data := strings.TrimSpace(ev.Data)
			if data == "" || data == "[DONE]" {
				continue
			}

			var payload map[string]any
			if err := json.Unmarshal([]byte(data), &payload); err != nil {
				yield(ai.StreamChunk{}, &ai.ProviderError{
					Provider: p.name,
					Message:  fmt.Sprintf("invalid Gemini SSE JSON: %v", err),
					Err:      err,
				})
				return
			}

			evType := geminiStringField(payload, "event_type")
			if evType == "" {
				evType = ev.Name
			}
			if evType == "error" || geminiMapField(payload, "error") != nil {
				yield(ai.StreamChunk{}, classifyGeminiHTTPError(p.name, http.StatusInternalServerError, nil, []byte(data)))
				return
			}

			if inter := geminiMapField(payload, "interaction"); inter != nil {
				if id := geminiStringField(inter, "id"); id != "" {
					responseID = id
				}
				if m := geminiStringField(inter, "model"); m != "" {
					model = m
				}
				if s := geminiStringField(inter, "status"); s != "" {
					lastStatus = s
				}
			}
			if m := geminiStringField(payload, "model"); m != "" {
				model = m
			}
			if s := geminiStringField(payload, "status"); s != "" {
				lastStatus = s
			}

			switch evType {
			case "interaction.completed", "interaction.complete":
				if inter := geminiMapField(payload, "interaction"); inter != nil {
					finalInteraction = inter
				} else {
					finalInteraction = payload
				}
				continue

			case "step.start", "content.start":
				idx := geminiIntField(payload, "index")
				stepObj := geminiMapField(payload, "step")
				if stepObj == nil {
					stepObj = payload
				}
				kind := geminiStringField(stepObj, "type")
				st := ensureStep(idx)
				if kind != "" {
					st.kind = kind
				}
				if sig := geminiStringField(stepObj, "signature"); sig != "" {
					st.signature = sig
				}

				switch st.kind {
				case "function_call":
					if id := geminiStringField(stepObj, "id"); id != "" {
						st.callID = id
					} else if st.callID == "" {
						st.callID = str.UUID7()
					}
					if name := geminiStringField(stepObj, "name"); name != "" {
						st.callName = name
					}
					if initArgs := nonEmptyGeminiArguments(stepObj["arguments"]); initArgs != "" {
						st.initialArgs = initArgs
					}
				case "model_output":
					for _, blkRaw := range geminiSliceField(stepObj, "content") {
						if blk, ok := blkRaw.(map[string]any); ok {
							if t := geminiStringField(blk, "text"); t != "" {
								emittedText = true
								if !yield(ai.StreamChunk{Kind: ai.ChunkTextDelta, Delta: t}, nil) {
									return
								}
							}
							for _, cit := range extractGeminiCitations([]any{blk}) {
								c := cit
								if !yield(ai.StreamChunk{Kind: ai.ChunkCitation, Citation: &c}, nil) {
									return
								}
							}
						}
					}
				case "thought":
					for _, blkRaw := range geminiSliceField(stepObj, "summary") {
						if blk, ok := blkRaw.(map[string]any); ok {
							if t := geminiStringField(blk, "text"); t != "" {
								st.thoughtBuf.WriteString(t)
								if !yield(ai.StreamChunk{Kind: ai.ChunkReasoningDelta, Delta: t}, nil) {
									return
								}
							}
						}
					}
				}
				continue

			case "step.stop", "content.stop":
				idx := geminiIntField(payload, "index")
				if !finalizeStep(idx) {
					return
				}
				continue
			}

			if delta := geminiMapField(payload, "delta"); delta != nil {
				idx := geminiIntField(payload, "index")
				switch geminiStringField(delta, "type") {
				case "text":
					if t := geminiStringField(delta, "text"); t != "" {
						emittedText = true
						if !yield(ai.StreamChunk{Kind: ai.ChunkTextDelta, Delta: t}, nil) {
							return
						}
					}
				case "thought", "thought_summary":
					piece := geminiStringField(delta, "text")
					if piece == "" {
						if c := geminiMapField(delta, "content"); c != nil {
							piece = geminiStringField(c, "text")
						}
					}
					if piece != "" {
						if st, ok := activeSteps[idx]; ok {
							st.thoughtBuf.WriteString(piece)
						}
						if !yield(ai.StreamChunk{Kind: ai.ChunkReasoningDelta, Delta: piece}, nil) {
							return
						}
					}
				case "thought_signature":
					if sig := geminiStringField(delta, "signature"); sig != "" {
						st := ensureStep(idx)
						if st.kind == "" {
							st.kind = "thought"
						}
						st.signature = sig
					}
				case "arguments_delta", "arguments":
					var chunk string
					switch rawArgs := delta["arguments"].(type) {
					case string:
						chunk = rawArgs
					case map[string]any:
						if len(rawArgs) > 0 {
							chunk = string(marshalGeminiRaw(rawArgs))
						}
					}
					if chunk == "" {
						chunk = geminiStringField(delta, "partial_arguments")
					}
					if chunk != "" {
						st := ensureStep(idx)
						if st.kind == "" {
							st.kind = "function_call"
						}
						st.argBuf.WriteString(chunk)
						if !yield(ai.StreamChunk{
							Kind:     ai.ChunkToolCallDelta,
							CallID:   st.callID,
							ToolName: st.callName,
							Delta:    chunk,
						}, nil) {
							return
						}
					}
				case "function_call":
					id := geminiStringField(delta, "id")
					if id == "" {
						id = str.UUID7()
					}
					name := geminiStringField(delta, "name")
					if name != "" && !emittedCalls[id] {
						emittedCalls[id] = true
						argsJSON := encodeGeminiArguments(delta["arguments"])
						tc := ai.ToolCall{
							ID:        id,
							Name:      name,
							Arguments: argsJSON,
						}
						if !yield(ai.StreamChunk{Kind: ai.ChunkToolCall, ToolCall: &tc}, nil) {
							return
						}
						var parsedArgs any = map[string]any{}
						if err := json.Unmarshal(argsJSON, &parsedArgs); err != nil {
							parsedArgs = map[string]any{}
						}
						replayObj := map[string]any{
							"type":      "function_call",
							"id":        id,
							"name":      name,
							"arguments": parsedArgs,
						}
						rb := ai.ReplayBlock{
							Provider: p.name,
							Kind:     "function_call",
							Data:     marshalGeminiRaw(replayObj),
						}
						emittedReplays++
						if !yield(ai.StreamChunk{Kind: ai.ChunkReplayBlock, ReplayBlock: &rb}, nil) {
							return
						}
					}
				}
			}
		}

		for _, idx := range stepOrder {
			if !finalizeStep(idx) {
				return
			}
		}

		if finalInteraction != nil {
			parsed := parseGeminiResponse(p.name, model, finalInteraction, nil)
			if parsed.ResponseID != "" {
				responseID = parsed.ResponseID
			}
			if parsed.Model != "" {
				model = parsed.Model
			}
			usage = parsed.Usage
			finishReason = parsed.FinishReason
			if !emittedText && parsed.Text != "" {
				emittedText = true
				if !yield(ai.StreamChunk{Kind: ai.ChunkTextDelta, Delta: parsed.Text}, nil) {
					return
				}
			}
			for _, tc := range parsed.ToolCalls {
				if !emittedCalls[tc.ID] {
					emittedCalls[tc.ID] = true
					c := tc
					if !yield(ai.StreamChunk{Kind: ai.ChunkToolCall, ToolCall: &c}, nil) {
						return
					}
				}
			}
			if emittedReplays == 0 {
				for _, rb := range parsed.ReplayBlocks {
					r := rb
					if !yield(ai.StreamChunk{Kind: ai.ChunkReplayBlock, ReplayBlock: &r}, nil) {
						return
					}
				}
			}
			for _, cit := range parsed.Citations {
				c := cit
				if !yield(ai.StreamChunk{Kind: ai.ChunkCitation, Citation: &c}, nil) {
					return
				}
			}
		}

		if finalInteraction == nil {
			yield(ai.StreamChunk{}, &ai.ProviderError{
				Provider:  p.name,
				Message:   "Gemini stream ended before interaction completed",
				Retryable: true,
			})
			return
		}

		if len(emittedCalls) > 0 {
			finishReason = ai.FinishToolCalls
		}
		if finishReason == ai.FinishError || lastStatus == "failed" {
			errPayload := marshalGeminiRaw(finalInteraction)
			yield(ai.StreamChunk{}, classifyGeminiHTTPError(p.name, http.StatusInternalServerError, nil, errPayload))
			return
		}

		uCopy := usage
		if !yield(ai.StreamChunk{Kind: ai.ChunkUsage, Usage: &uCopy}, nil) {
			return
		}
		yield(ai.StreamChunk{
			Kind:         ai.ChunkFinish,
			FinishReason: finishReason,
			ResponseID:   responseID,
			Model:        model,
		}, nil)
	}
}

func (p *GeminiProvider) doJSONRequest(
	ctx context.Context,
	endpoint string,
	headers map[string]string,
	body any,
	timeout time.Duration,
) ([]byte, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("ai: marshaling request for %s: %w", p.name, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("ai: creating request for %s: %w", p.name, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	res, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: %v", ai.ErrCancelled, ctx.Err())
		}
		return nil, &ai.ProviderError{
			Provider:  p.name,
			Message:   err.Error(),
			Retryable: true,
			Err:       err,
		}
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, &ai.ProviderError{
			Provider:  p.name,
			Status:    res.StatusCode,
			Message:   err.Error(),
			Retryable: true,
			Err:       err,
		}
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, classifyGeminiHTTPError(p.name, res.StatusCode, res.Header, raw)
	}

	return raw, nil
}

func (p *GeminiProvider) openSSERequest(
	ctx context.Context,
	endpoint string,
	headers map[string]string,
	body any,
	timeout time.Duration,
) (*http.Response, context.CancelFunc, error) {
	cancel := func() {}
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	}

	payload, err := json.Marshal(body)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("ai: marshaling stream request for %s: %w", p.name, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("ai: creating stream request for %s: %w", p.name, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	res, err := p.client.Do(req)
	if err != nil {
		ctxErr := ctx.Err()
		cancel()
		if ctxErr != nil {
			return nil, nil, fmt.Errorf("%w: %v", ai.ErrCancelled, ctxErr)
		}
		return nil, nil, &ai.ProviderError{
			Provider:  p.name,
			Message:   err.Error(),
			Retryable: true,
			Err:       err,
		}
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		defer cancel()
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		return nil, nil, classifyGeminiHTTPError(p.name, res.StatusCode, res.Header, raw)
	}

	return res, cancel, nil
}

func parseGeminiResponse(provider, fallbackModel string, payload map[string]any, raw []byte) ai.TextStep {
	step := ai.TextStep{
		Provider:   provider,
		Model:      geminiStringField(payload, "model"),
		ResponseID: geminiStringField(payload, "id"),
		Usage:      parseGeminiUsage(payload),
		Raw:        jsontext.Value(raw),
	}
	if step.Model == "" {
		step.Model = fallbackModel
	}

	var textBuf, reasonBuf strings.Builder

	steps := geminiSliceField(payload, "steps")
	for _, sRaw := range steps {
		sObj, ok := sRaw.(map[string]any)
		if !ok {
			continue
		}
		switch geminiStringField(sObj, "type") {
		case "model_output":
			for _, blkRaw := range geminiSliceField(sObj, "content") {
				if blk, ok := blkRaw.(map[string]any); ok {
					if t := geminiStringField(blk, "text"); t != "" {
						textBuf.WriteString(t)
					}
				}
			}
		case "thought":
			for _, blkRaw := range geminiSliceField(sObj, "summary") {
				if blk, ok := blkRaw.(map[string]any); ok {
					reasonBuf.WriteString(geminiStringField(blk, "text"))
				}
			}
			if geminiStringField(sObj, "signature") != "" {
				step.ReplayBlocks = append(step.ReplayBlocks, ai.ReplayBlock{
					Provider: provider,
					Kind:     "thought",
					Data:     marshalGeminiRaw(sObj),
				})
			}
		case "function_call":
			id := geminiStringField(sObj, "id")
			if id == "" {
				id = str.UUID7()
			}
			step.ToolCalls = append(step.ToolCalls, ai.ToolCall{
				ID:        id,
				Name:      geminiStringField(sObj, "name"),
				Arguments: encodeGeminiArguments(sObj["arguments"]),
			})
			step.ReplayBlocks = append(step.ReplayBlocks, ai.ReplayBlock{
				Provider: provider,
				Kind:     "function_call",
				Data:     marshalGeminiRaw(sObj),
			})
		}
	}

	outputs := geminiSliceField(payload, "outputs")
	if len(steps) == 0 {
		for _, oRaw := range outputs {
			oObj, ok := oRaw.(map[string]any)
			if !ok {
				continue
			}
			switch geminiStringField(oObj, "type") {
			case "text":
				textBuf.WriteString(geminiStringField(oObj, "text"))
			case "thought":
				if blocks := geminiSliceField(oObj, "summary"); len(blocks) > 0 {
					for _, blkRaw := range blocks {
						if blk, ok := blkRaw.(map[string]any); ok {
							reasonBuf.WriteString(geminiStringField(blk, "text"))
						}
					}
				} else {
					reasonBuf.WriteString(geminiStringField(oObj, "text"))
				}
			case "function_call":
				id := geminiStringField(oObj, "id")
				if id == "" {
					id = str.UUID7()
				}
				step.ToolCalls = append(step.ToolCalls, ai.ToolCall{
					ID:        id,
					Name:      geminiStringField(oObj, "name"),
					Arguments: encodeGeminiArguments(oObj["arguments"]),
				})
			}
		}
	}

	step.Text = textBuf.String()
	step.Reasoning = reasonBuf.String()
	step.Citations = extractGeminiCitations(steps, outputs)
	step.FinishReason = mapGeminiFinishReason(payload, len(step.ToolCalls) > 0)
	return step
}

func extractGeminiCitations(groups ...[]any) []ai.Citation {
	seen := map[string]bool{}
	var out []ai.Citation
	collect := func(anns []any) {
		for _, aRaw := range anns {
			ann, ok := aRaw.(map[string]any)
			if !ok || geminiStringField(ann, "type") != "url_citation" {
				continue
			}
			u := geminiStringField(ann, "url")
			if u == "" || seen[u] {
				continue
			}
			seen[u] = true
			out = append(out, ai.Citation{
				Title: geminiStringField(ann, "title"),
				URL:   u,
			})
		}
	}
	for _, items := range groups {
		for _, sRaw := range items {
			sObj, ok := sRaw.(map[string]any)
			if !ok {
				continue
			}
			collect(geminiSliceField(sObj, "annotations"))
			for _, blkRaw := range geminiSliceField(sObj, "content") {
				if blk, ok := blkRaw.(map[string]any); ok {
					collect(geminiSliceField(blk, "annotations"))
				}
			}
		}
	}
	return out
}

func parseGeminiUsage(payload map[string]any) ai.Usage {
	u := geminiMapField(payload, "usage")
	if u == nil {
		return ai.Usage{}
	}
	thought := geminiUint64Field(u, "total_thought_tokens")
	totalOut := geminiUint64Field(u, "total_output_tokens")
	output := totalOut + thought
	if output < totalOut {
		output = ^uint64(0)
	}
	return ai.Usage{
		InputTokens:     geminiUint64Field(u, "total_input_tokens"),
		OutputTokens:    output,
		CacheReadTokens: geminiUint64Field(u, "total_cached_tokens"),
		ReasoningTokens: thought,
	}
}

func mapGeminiFinishReason(payload map[string]any, hasToolCalls bool) ai.FinishReason {
	if hasToolCalls {
		return ai.FinishToolCalls
	}
	switch geminiStringField(payload, "status") {
	case "completed":
		return ai.FinishStop
	case "incomplete":
		return ai.FinishLength
	case "requires_action":
		return ai.FinishToolCalls
	case "failed":
		return ai.FinishError
	default:
		return ai.FinishStop
	}
}

func nonEmptyGeminiArguments(v any) string {
	switch a := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(a)
	case map[string]any:
		if len(a) == 0 {
			return ""
		}
		return string(marshalGeminiRaw(a))
	default:
		raw := strings.TrimSpace(string(marshalGeminiRaw(a)))
		if raw == "{}" || raw == "null" {
			return ""
		}
		return raw
	}
}

func encodeGeminiArguments(v any) jsontext.Value {
	if v == nil {
		return jsontext.Value("{}")
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if s == "" {
			return jsontext.Value("{}")
		}
		return jsontext.Value(s)
	}
	return marshalGeminiRaw(v)
}

func encodeGeminiInput(provider string, messages []ai.Message) []any {
	var input []any
	for _, msg := range messages {
		switch msg.Role {
		case ai.RoleSystem:
			continue
		case ai.RoleUser:
			var content []any
			for _, part := range msg.Parts {
				switch part.Kind {
				case ai.PartText:
					if part.Text != "" {
						content = append(content, map[string]any{"type": "text", "text": part.Text})
					}
				case ai.PartAttachment:
					if part.Attachment != nil {
						content = append(content, encodeGeminiAttachment(*part.Attachment))
					}
				}
			}
			if len(content) > 0 {
				input = append(input, map[string]any{
					"type":    "user_input",
					"content": content,
				})
			}
		case ai.RoleAssistant:
			var replayedModelOutput bool
			replayedCallIDs := map[string]bool{}
			for _, part := range msg.Parts {
				if part.Kind == ai.PartReplay && part.Replay != nil && (part.Replay.Provider == "" || part.Replay.Provider == provider) {
					var decoded map[string]any
					if err := json.Unmarshal(part.Replay.Data, &decoded); err == nil && decoded != nil {
						input = append(input, decoded)
						switch geminiStringField(decoded, "type") {
						case "model_output":
							replayedModelOutput = true
						case "function_call":
							if id := geminiStringField(decoded, "id"); id != "" {
								replayedCallIDs[id] = true
							}
						}
					}
				}
			}
			if !replayedModelOutput {
				if text := msg.Text(); text != "" {
					input = append(input, map[string]any{
						"type":    "model_output",
						"content": []any{map[string]any{"type": "text", "text": text}},
					})
				}
			}
			for _, tc := range msg.ToolCalls() {
				if replayedCallIDs[tc.ID] {
					continue
				}
				var args any = map[string]any{}
				if len(tc.Arguments) > 0 {
					_ = json.Unmarshal(tc.Arguments, &args)
				}
				input = append(input, map[string]any{
					"type":      "function_call",
					"id":        tc.ID,
					"name":      tc.Name,
					"arguments": args,
				})
			}
		case ai.RoleTool:
			for _, res := range msg.ToolResults() {
				input = append(input, map[string]any{
					"type":    "function_result",
					"name":    res.Name,
					"call_id": res.CallID,
					"result":  []any{map[string]any{"type": "text", "text": string(res.Output)}},
				})
			}
		}
	}
	return input
}

func encodeGeminiAttachment(att ai.Attachment) map[string]any {
	kind := "document"
	switch {
	case att.IsImage():
		kind = "image"
	case strings.HasPrefix(att.MediaType, "audio/"):
		kind = "audio"
	case strings.HasPrefix(att.MediaType, "video/"):
		kind = "video"
	}
	if att.Kind == ai.AttachmentURL {
		return map[string]any{
			"type":      kind,
			"mime_type": att.MediaType,
			"uri":       att.URL,
		}
	}
	return map[string]any{
		"type":      kind,
		"mime_type": att.MediaType,
		"data":      att.Data,
	}
}

func encodeGeminiTools(tools []ai.ToolSpec) []map[string]any {
	var out []map[string]any
	for _, t := range tools {
		switch t.Kind {
		case ai.ToolKindFunction, ai.ToolKindClient:
			def := map[string]any{
				"type":        "function",
				"name":        t.Name,
				"description": t.Description,
			}
			if props, ok := t.Schema.Raw["properties"].(map[string]any); ok && len(props) > 0 {
				def["parameters"] = convertGeminiSchema(t.Schema.Raw)
			}
			out = append(out, def)
		case ai.ToolKindWebSearch:
			out = append(out, map[string]any{"type": "google_search"})
		case ai.ToolKindWebFetch:
			out = append(out, map[string]any{"type": "url_context"})
		case ai.ToolKindCodeExecution:
			out = append(out, map[string]any{"type": "code_execution"})
		case ai.ToolKindFileSearch:
			if ids, ok := t.Config["vector_store_ids"]; ok {
				out = append(out, map[string]any{
					"type":                    "file_search",
					"file_search_store_names": ids,
				})
			}
		}
	}
	return out
}

func encodeGeminiThinkingLevel(effort ai.ReasoningEffort) string {
	switch effort {
	case ai.ReasoningMinimal:
		return "minimal"
	case ai.ReasoningLow:
		return "low"
	case ai.ReasoningMedium:
		return "medium"
	case ai.ReasoningHigh, ai.ReasoningMax:
		return "high"
	default:
		return ""
	}
}

func encodeGeminiToolChoice(choice ai.ToolChoice) any {
	switch choice.Kind {
	case "auto":
		return "auto"
	case "none":
		return "none"
	case "required":
		return "any"
	case "tool":
		return map[string]any{
			"allowed_tools": map[string]any{
				"mode":  "any",
				"tools": []string{choice.Name},
			},
		}
	default:
		return nil
	}
}

func convertGeminiSchema(node map[string]any) map[string]any {
	out := maps.Clone(node)
	delete(out, "additionalProperties")
	if props, ok := out["properties"].(map[string]any); ok {
		clonedProps := make(map[string]any, len(props))
		for k, v := range props {
			if sub, ok := v.(map[string]any); ok {
				clonedProps[k] = convertGeminiSchema(sub)
			} else {
				clonedProps[k] = v
			}
		}
		out["properties"] = clonedProps
	}
	if items, ok := out["items"].(map[string]any); ok {
		out["items"] = convertGeminiSchema(items)
	}
	return out
}

func classifyGeminiHTTPError(provider string, status int, headers http.Header, body []byte) error {
	code, msg := extractGeminiErrorMessage(body)
	if msg == "" {
		msg = http.StatusText(status)
	}
	lowerCode := strings.ToLower(code)
	lowerMsg := strings.ToLower(msg)

	if status == http.StatusPaymentRequired ||
		strings.Contains(lowerCode, "insufficient_quota") ||
		strings.Contains(lowerMsg, "credit balance is too low") ||
		strings.Contains(lowerMsg, "insufficient credits") ||
		strings.Contains(lowerMsg, "insufficient quota") {
		return &ai.InsufficientCreditsError{Provider: provider, Message: msg}
	}

	if status == 529 || strings.Contains(lowerCode, "overloaded") || strings.Contains(lowerMsg, "overloaded") {
		return &ai.OverloadedError{Provider: provider, Status: status, Message: msg}
	}

	if status == http.StatusTooManyRequests || strings.Contains(lowerCode, "rate_limit") {
		return &ai.RateLimitedError{
			Provider:   provider,
			RetryAfter: parseGeminiRetryAfter(headers.Get("Retry-After")),
			Message:    msg,
		}
	}

	retryable := status == http.StatusRequestTimeout || status >= 500
	return &ai.ProviderError{
		Provider:  provider,
		Status:    status,
		Code:      code,
		Message:   msg,
		Retryable: retryable,
	}
}

func extractGeminiErrorMessage(body []byte) (code, msg string) {
	if len(body) == 0 {
		return "", ""
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		s := strings.TrimSpace(string(body))
		if len(s) > 400 {
			s = s[:400]
		}
		return "", s
	}
	if errObj, ok := parsed["error"].(map[string]any); ok {
		code = geminiStringField(errObj, "code")
		if code == "" {
			code = geminiStringField(errObj, "type")
		}
		if code == "" {
			code = geminiStringField(errObj, "status")
		}
		if m := geminiStringField(errObj, "message"); m != "" {
			return code, m
		}
	}
	if m := geminiStringField(parsed, "message"); m != "" {
		return geminiStringField(parsed, "code"), m
	}
	return "", strings.TrimSpace(string(body))
}

func parseGeminiRetryAfter(val string) time.Duration {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}
	if secs, err := strconv.Atoi(val); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(val); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func marshalGeminiRaw(v any) jsontext.Value {
	b, err := json.Marshal(v)
	if err != nil {
		return jsontext.Value("null")
	}
	return jsontext.Value(b)
}

func geminiStringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func geminiIntField(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

func geminiUint64Field(m map[string]any, key string) uint64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		if v > 0 {
			return uint64(v)
		}
	case int:
		if v > 0 {
			return uint64(v)
		}
	case int64:
		if v > 0 {
			return uint64(v)
		}
	}
	return 0
}

func geminiMapField(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	sub, _ := m[key].(map[string]any)
	return sub
}

func geminiSliceField(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	sub, _ := m[key].([]any)
	return sub
}
