package services

import (
	"bytes"
	"cmp"
	"context"
	stdjson "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
)

const (
	defaultOpenAIBaseURL             = "https://api.openai.com/v1"
	defaultOpenAIClassificationModel = "gpt-6-luna"
	openAIDecisionsMaxQuestions      = 400
	openAIDecisionsMaxChoices        = 255
	openAIDecisionsMaxScoreLevels    = 10
	openAIDecisionsMaxJSONBytes      = 256 * 1024
)

// Compile-time assertions confirming OpenAIProvider satisfies all text and non-text
// capability interfaces replaced when RegisterProvider("openai", ...) runs.
var (
	_ ai.TextProvider           = (*OpenAIProvider)(nil)
	_ ai.EmbeddingProvider      = (*OpenAIProvider)(nil)
	_ ai.ClassificationProvider = (*OpenAIProvider)(nil)
	_ ai.ImageProvider          = (*OpenAIProvider)(nil)
	_ ai.AudioProvider          = (*OpenAIProvider)(nil)
	_ ai.TranscriptionProvider  = (*OpenAIProvider)(nil)
)

// OpenAIProvider wraps the built-in Laravel Go OpenAI provider to add
// ClassificationProvider support backed by OpenAI's Decisions API (POST /v1/decisions).
type OpenAIProvider struct {
	ai.TextProvider
	ai.EmbeddingProvider
	ai.ImageProvider
	ai.AudioProvider
	ai.TranscriptionProvider

	name   string
	cfg    config.AIOpenAI
	client *http.Client
}

// NewOpenAIProvider returns an OpenAIProvider using the default HTTP client.
func NewOpenAIProvider(aiCfg config.AI, basePath string) *OpenAIProvider {
	return NewOpenAIProviderWithClient(aiCfg, basePath, &http.Client{Timeout: 0})
}

// NewOpenAIProviderWithClient returns an OpenAIProvider backed by client (used in tests).
func NewOpenAIProviderWithClient(aiCfg config.AI, basePath string, client *http.Client) *OpenAIProvider {
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	cfg := aiCfg.OpenAI
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = defaultOpenAIBaseURL
	}

	baseReg := ai.NewRegistry(aiCfg, basePath)
	base, ok := baseReg.Provider("openai")
	if !ok {
		panic("services: built-in openai provider missing from ai registry")
	}

	emb, ok := base.(ai.EmbeddingProvider)
	if !ok {
		panic("services: built-in openai provider missing EmbeddingProvider")
	}
	img, ok := base.(ai.ImageProvider)
	if !ok {
		panic("services: built-in openai provider missing ImageProvider")
	}
	aud, ok := base.(ai.AudioProvider)
	if !ok {
		panic("services: built-in openai provider missing AudioProvider")
	}
	tr, ok := base.(ai.TranscriptionProvider)
	if !ok {
		panic("services: built-in openai provider missing TranscriptionProvider")
	}

	return &OpenAIProvider{
		TextProvider:          base,
		EmbeddingProvider:     emb,
		ImageProvider:         img,
		AudioProvider:         aud,
		TranscriptionProvider: tr,
		name:                  "openai",
		cfg:                   cfg,
		client:                client,
	}
}

// Name returns the provider identifier ("openai"), resolving ambiguity across embedded interfaces.
func (p *OpenAIProvider) Name() string {
	return p.name
}

// DefaultClassificationModel returns the default OpenAI Decisions model ("gpt-6-luna").
func (p *OpenAIProvider) DefaultClassificationModel() string {
	return defaultOpenAIClassificationModel
}

// GenerateText delegates to the built-in OpenAI Responses provider and strips
// null values for optional non-nullable schema fields emitted under strict mode.
func (p *OpenAIProvider) GenerateText(ctx context.Context, req ai.TextRequest) (ai.TextStep, error) {
	step, err := p.TextProvider.GenerateText(ctx, req)
	if err != nil {
		return step, err
	}

	if len(step.ToolCalls) > 0 && len(req.Tools) > 0 {
		toolSchemas := indexToolSchemas(req.Tools)
		for i := range step.ToolCalls {
			sc, ok := toolSchemas[step.ToolCalls[i].Name]
			if !ok {
				continue
			}
			if cleaned, changed := SanitizeOptionalNullJSON(step.ToolCalls[i].Arguments, sc); changed {
				step.ToolCalls[i].Arguments = cleaned
			}
		}
	}

	if req.OutputSchema != nil && len(req.OutputSchema.Raw) > 0 && strings.TrimSpace(step.Text) != "" {
		if cleaned, changed := SanitizeOptionalNullJSON(jsontext.Value(step.Text), *req.OutputSchema); changed {
			step.Text = string(cleaned)
		}
	}

	return step, nil
}

// StreamText delegates to the built-in OpenAI Responses provider and strips
// null values for optional non-nullable schema fields on emitted tool calls.
func (p *OpenAIProvider) StreamText(ctx context.Context, req ai.TextRequest) iter.Seq2[ai.StreamChunk, error] {
	toolSchemas := indexToolSchemas(req.Tools)
	return func(yield func(ai.StreamChunk, error) bool) {
		for chunk, err := range p.TextProvider.StreamText(ctx, req) {
			if err != nil {
				yield(chunk, err)
				return
			}
			if chunk.Kind == ai.ChunkToolCall && chunk.ToolCall != nil {
				if sc, ok := toolSchemas[chunk.ToolCall.Name]; ok {
					if cleaned, changed := SanitizeOptionalNullJSON(chunk.ToolCall.Arguments, sc); changed {
						tc := *chunk.ToolCall
						tc.Arguments = cleaned
						chunk.ToolCall = &tc
					}
				}
			}
			if !yield(chunk, nil) {
				return
			}
		}
	}
}

// SanitizeOptionalNullJSON removes null entries for optional, non-nullable object
// properties defined in schema. Required fields, explicitly nullable fields, and
// unknown keys are preserved so schema validation continues to reject invalid input.
func SanitizeOptionalNullJSON(raw jsontext.Value, schema ai.Schema) (jsontext.Value, bool) {
	if len(raw) == 0 || len(schema.Raw) == 0 {
		return raw, false
	}

	dec := stdjson.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var decoded any
	if err := dec.Decode(&decoded); err != nil {
		return raw, false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return raw, false
	}

	cleaned, changed := stripOptionalNulls(decoded, schema.Raw)
	if !changed {
		return raw, false
	}

	b, err := stdjson.Marshal(cleaned)
	if err != nil {
		return raw, false
	}
	return jsontext.Value(b), true
}

func indexToolSchemas(tools []ai.ToolSpec) map[string]ai.Schema {
	out := make(map[string]ai.Schema, len(tools))
	for _, t := range tools {
		if t.Name != "" && len(t.Schema.Raw) > 0 {
			out[t.Name] = t.Schema
		}
	}
	return out
}

func stripOptionalNulls(val any, node map[string]any) (any, bool) {
	if node == nil {
		return val, false
	}

	switch v := val.(type) {
	case map[string]any:
		if props, ok := node["properties"].(map[string]any); ok && len(props) > 0 {
			reqSet := schemaRequiredKeys(node)
			changed := false
			for k, elem := range v {
				propNode, hasProp := props[k].(map[string]any)
				if !hasProp {
					continue
				}
				if elem == nil {
					if !reqSet[k] && !schemaAllowsNull(propNode) {
						delete(v, k)
						changed = true
					}
					continue
				}
				if nextElem, subChanged := stripOptionalNulls(elem, propNode); subChanged {
					v[k] = nextElem
					changed = true
				}
			}
			return v, changed
		}
		if apNode, ok := node["additionalProperties"].(map[string]any); ok {
			changed := false
			for k, elem := range v {
				if elem == nil {
					continue
				}
				if nextElem, subChanged := stripOptionalNulls(elem, apNode); subChanged {
					v[k] = nextElem
					changed = true
				}
			}
			return v, changed
		}
	case []any:
		if itemNode, ok := node["items"].(map[string]any); ok {
			changed := false
			for i, elem := range v {
				if elem == nil {
					continue
				}
				if nextElem, subChanged := stripOptionalNulls(elem, itemNode); subChanged {
					v[i] = nextElem
					changed = true
				}
			}
			return v, changed
		}
	}

	return val, false
}

func schemaRequiredKeys(node map[string]any) map[string]bool {
	out := map[string]bool{}
	switch req := node["required"].(type) {
	case []string:
		for _, k := range req {
			out[k] = true
		}
	case []any:
		for _, item := range req {
			if s, ok := item.(string); ok {
				out[s] = true
			}
		}
	}
	return out
}

func schemaAllowsNull(node map[string]any) bool {
	switch typ := node["type"].(type) {
	case string:
		return typ == "null"
	case []string:
		return slices.Contains(typ, "null")
	case []any:
		for _, item := range typ {
			if s, ok := item.(string); ok && s == "null" {
				return true
			}
		}
	}
	return false
}

func (p *OpenAIProvider) decisionsEndpoint() string {
	return strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/") + "/decisions"
}

func (p *OpenAIProvider) classificationHeaders(reqHeaders map[string]string) (map[string]string, error) {
	if strings.TrimSpace(p.cfg.APIKey) == "" {
		return nil, fmt.Errorf("ai: provider %q has no API key configured", p.name)
	}
	h := map[string]string{
		"Authorization": "Bearer " + p.cfg.APIKey,
	}
	if p.cfg.Organization != "" {
		h["OpenAI-Organization"] = p.cfg.Organization
	}
	if p.cfg.Project != "" {
		h["OpenAI-Project"] = p.cfg.Project
	}
	maps.Copy(h, p.cfg.Headers)
	maps.Copy(h, reqHeaders)
	return h, nil
}

// Classify evaluates classification questions using OpenAI's Decisions API (POST /v1/decisions).
func (p *OpenAIProvider) Classify(ctx context.Context, req ai.ClassificationRequest) (*ai.ClassificationProviderResponse, error) {
	headers, err := p.classificationHeaders(req.Headers)
	if err != nil {
		return nil, err
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = p.DefaultClassificationModel()
	}

	if len(req.Questions) < 1 || len(req.Questions) > openAIDecisionsMaxQuestions {
		return nil, &ai.ProviderError{
			Provider: p.name,
			Message:  fmt.Sprintf("OpenAI Decisions API requires between 1 and %d questions (got %d)", openAIDecisionsMaxQuestions, len(req.Questions)),
		}
	}

	encodedInput, err := encodeOpenAIDecisionsInput(p.name, req.Input)
	if err != nil {
		return nil, err
	}

	encodedQuestions, err := encodeOpenAIDecisionsQuestions(p.name, req.Questions)
	if err != nil {
		return nil, err
	}

	body := maps.Clone(req.ProviderOptions)
	if body == nil {
		body = map[string]any{}
	}
	body["model"] = model
	body["input"] = encodedInput
	body["questions"] = encodedQuestions

	raw, err := p.doJSONRequest(ctx, p.decisionsEndpoint(), headers, body, req.Timeout)
	if err != nil {
		return nil, err
	}

	return decodeOpenAIDecisionsResponse(p.name, model, req.Questions, raw)
}

func (p *OpenAIProvider) doJSONRequest(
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

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("ai: creating request for %s: %w", p.name, err)
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	res, err := p.client.Do(httpReq)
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
		return nil, classifyOpenAIHTTPError(p.name, res.StatusCode, res.Header, raw)
	}

	return raw, nil
}

func encodeOpenAIDecisionsInput(provider string, in ai.ClassificationInput) (any, error) {
	if !in.HasContext && len(in.Attachments) == 0 {
		return in.Text, nil
	}

	parts := make([]map[string]any, 0, 2+len(in.Attachments))
	if strings.TrimSpace(in.Text) != "" {
		parts = append(parts, map[string]any{
			"type": "input_text",
			"text": in.Text,
		})
	}

	if in.HasContext && in.Context != nil {
		raw, err := json.Marshal(in.Context)
		if err != nil {
			return nil, &ai.ProviderError{
				Provider: provider,
				Message:  fmt.Sprintf("marshaling classification context: %v", err),
				Err:      err,
			}
		}
		if len(raw) <= openAIDecisionsMaxJSONBytes {
			var normalized any
			if err := json.Unmarshal(raw, &normalized); err == nil && isOpenAIDecisionsJSONData(normalized) {
				parts = append(parts, map[string]any{
					"type": "input_json",
					"data": normalized,
				})
			} else {
				parts = append(parts, map[string]any{
					"type": "input_text",
					"text": string(raw),
				})
			}
		} else {
			parts = append(parts, map[string]any{
				"type": "input_text",
				"text": string(raw),
			})
		}
	}

	for _, att := range in.Attachments {
		mediaType := strings.TrimSpace(att.MediaType)
		if mediaType != "" && !strings.HasPrefix(strings.ToLower(mediaType), "image/") {
			return nil, &ai.ProviderError{
				Provider: provider,
				Message:  fmt.Sprintf("provider %q only supports image attachments for classification (got %q)", provider, att.MediaType),
			}
		}

		var imageURL string
		switch {
		case att.Data != "":
			mime := mediaType
			if mime == "" {
				mime = "image/png"
			}
			imageURL = "data:" + mime + ";base64," + att.Data
		case att.URL != "":
			lowerURL := strings.ToLower(att.URL)
			if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") && !strings.HasPrefix(lowerURL, "data:") {
				return nil, &ai.ProviderError{
					Provider: provider,
					Message:  fmt.Sprintf("provider %q requires http://, https://, or data: image URLs for classification", provider),
				}
			}
			imageURL = att.URL
		default:
			return nil, fmt.Errorf("ai: classification attachment was not resolved before encoding")
		}

		parts = append(parts, map[string]any{
			"type":      "input_image",
			"image_url": imageURL,
		})
	}

	if len(parts) == 0 {
		return "", nil
	}
	return []map[string]any{
		{
			"role":    "user",
			"content": parts,
		},
	}, nil
}

func isOpenAIDecisionsJSONData(v any) bool {
	switch typed := v.(type) {
	case map[string]any:
		return true
	case []any:
		for _, item := range typed {
			if _, ok := item.(map[string]any); !ok {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func encodeOpenAIDecisionsQuestions(provider string, questions []ai.Question) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(questions))
	for _, q := range questions {
		switch q.Kind {
		case ai.QuestionBoolean:
			instructions := q.Instructions
			var criteria []string
			if td := strings.TrimSpace(q.TrueDescription); td != "" {
				criteria = append(criteria, "True when: "+td)
			}
			if fd := strings.TrimSpace(q.FalseDescription); fd != "" {
				criteria = append(criteria, "False when: "+fd)
			}
			if len(criteria) > 0 {
				if strings.TrimSpace(instructions) != "" {
					instructions = instructions + "\n" + strings.Join(criteria, "\n")
				} else {
					instructions = strings.Join(criteria, "\n")
				}
			}
			out = append(out, map[string]any{
				"type":         "predicate",
				"name":         q.Key,
				"instructions": instructions,
			})

		case ai.QuestionChoice:
			if len(q.Options) < 2 || len(q.Options) > openAIDecisionsMaxChoices {
				return nil, &ai.ProviderError{
					Provider: provider,
					Message:  fmt.Sprintf("choice question %q requires between 2 and %d options (got %d)", q.Key, openAIDecisionsMaxChoices, len(q.Options)),
				}
			}
			choices := make([]map[string]any, 0, len(q.Options))
			for _, opt := range q.Options {
				entry := map[string]any{"value": opt.Key}
				if strings.TrimSpace(opt.Description) != "" {
					entry["description"] = opt.Description
				}
				choices = append(choices, entry)
			}
			out = append(out, map[string]any{
				"type":         "choice",
				"name":         q.Key,
				"instructions": q.Instructions,
				"choices":      choices,
			})

		case ai.QuestionScore:
			if len(q.Levels) < 2 || len(q.Levels) > openAIDecisionsMaxScoreLevels {
				return nil, &ai.ProviderError{
					Provider: provider,
					Message:  fmt.Sprintf("score question %q requires between 2 and %d levels (got %d)", q.Key, openAIDecisionsMaxScoreLevels, len(q.Levels)),
				}
			}
			levels := make([]map[string]any, 0, len(q.Levels))
			for _, lvl := range q.Levels {
				if label, desc, ok := strings.Cut(lvl, ": "); ok && strings.TrimSpace(label) != "" && strings.TrimSpace(desc) != "" {
					levels = append(levels, map[string]any{
						"label":       strings.TrimSpace(label),
						"description": strings.TrimSpace(desc),
					})
				} else {
					levels = append(levels, map[string]any{
						"label": lvl,
					})
				}
			}
			out = append(out, map[string]any{
				"type":         "score",
				"name":         q.Key,
				"instructions": q.Instructions,
				"levels":       levels,
			})

		default:
			return nil, &ai.ProviderError{
				Provider: provider,
				Message:  fmt.Sprintf("unsupported classification question kind %q for question %q", q.Kind, q.Key),
			}
		}
	}
	return out, nil
}

type openAIDecisionsResponse struct {
	Model   string                 `json:"model"`
	Answers []openAIDecisionAnswer `json:"answers"`
	Usage   *openAIDecisionsUsage  `json:"usage"`
}

type openAIDecisionAnswer struct {
	Type          string               `json:"type"`
	Name          *string              `json:"name"`
	Probability   *float64             `json:"probability"`
	Confidence    *float64             `json:"confidence"`
	Choice        any                  `json:"choice"`
	Score         *float64             `json:"score"`
	Probabilities []openAIDecisionProb `json:"probabilities"`
}

type openAIDecisionProb struct {
	Label       string   `json:"label"`
	Value       any      `json:"value"`
	Probability *float64 `json:"probability"`
}

type openAIDecisionsUsage struct {
	InputTokens         uint64                       `json:"input_tokens"`
	OutputTokens        uint64                       `json:"output_tokens"`
	InputTokensDetails  openAIDecisionsInputDetails  `json:"input_tokens_details"`
	OutputTokensDetails openAIDecisionsOutputDetails `json:"output_tokens_details"`
}

type openAIDecisionsInputDetails struct {
	CachedTokens     uint64 `json:"cached_tokens"`
	CacheWriteTokens uint64 `json:"cache_write_tokens"`
}

type openAIDecisionsOutputDetails struct {
	ReasoningTokens uint64 `json:"reasoning_tokens"`
}

func decodeOpenAIDecisionsResponse(
	provider string,
	requestedModel string,
	questions []ai.Question,
	raw []byte,
) (*ai.ClassificationProviderResponse, error) {
	var resp openAIDecisionsResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, &ai.ProviderError{
			Provider: provider,
			Message:  fmt.Sprintf("decoding OpenAI Decisions response: %v", err),
			Err:      err,
		}
	}
	if resp.Answers == nil {
		return nil, &ai.ProviderError{
			Provider: provider,
			Message:  "classification response missing `answers` array",
		}
	}

	byName := make(map[string]openAIDecisionAnswer, len(resp.Answers))
	for _, ans := range resp.Answers {
		if ans.Name != nil && *ans.Name != "" {
			byName[*ans.Name] = ans
		}
	}

	parsed := make(ai.ClassificationAnswers, len(questions))
	var refusedKeys []string

	for i, q := range questions {
		ans, ok := byName[q.Key]
		if !ok && i < len(resp.Answers) && len(resp.Answers) == len(questions) &&
			(resp.Answers[i].Name == nil || *resp.Answers[i].Name == "") {
			ans = resp.Answers[i]
			ok = true
		}
		if !ok {
			return nil, &ai.ProviderError{
				Provider: provider,
				Message:  fmt.Sprintf("classification response missing answer for question %q", q.Key),
			}
		}

		if ans.Type == "refusal" {
			refusedKeys = append(refusedKeys, q.Key)
			continue
		}

		switch q.Kind {
		case ai.QuestionBoolean:
			if ans.Type != "predicate" || ans.Probability == nil {
				return nil, &ai.ProviderError{
					Provider: provider,
					Message:  fmt.Sprintf("boolean answer %q expected type \"predicate\" with numeric `probability` (got type %q)", q.Key, ans.Type),
				}
			}
			ba := ai.NewBooleanAnswer(*ans.Probability)
			parsed[q.Key] = ai.ClassificationAnswer{Kind: ai.QuestionBoolean, Boolean: &ba}

		case ai.QuestionChoice:
			ca, err := decodeOpenAIChoiceAnswer(provider, q.Key, ans)
			if err != nil {
				return nil, err
			}
			parsed[q.Key] = ai.ClassificationAnswer{Kind: ai.QuestionChoice, Choice: &ca}

		case ai.QuestionScore:
			sa, err := decodeOpenAIScoreAnswer(provider, q.Key, q.Levels, ans)
			if err != nil {
				return nil, err
			}
			parsed[q.Key] = ai.ClassificationAnswer{Kind: ai.QuestionScore, Score: &sa}

		default:
			return nil, &ai.ProviderError{
				Provider: provider,
				Message:  fmt.Sprintf("unsupported classification question kind %q for question %q", q.Kind, q.Key),
			}
		}
	}

	if len(refusedKeys) == len(questions) {
		return nil, &ai.ProviderError{
			Provider: provider,
			Code:     "refusal",
			Message:  fmt.Sprintf("classification question %q was refused by the model", refusedKeys[0]),
		}
	}

	var usage ai.Usage
	if resp.Usage != nil {
		usage = ai.Usage{
			InputTokens:      resp.Usage.InputTokens,
			OutputTokens:     resp.Usage.OutputTokens,
			CacheReadTokens:  resp.Usage.InputTokensDetails.CachedTokens,
			CacheWriteTokens: resp.Usage.InputTokensDetails.CacheWriteTokens,
			ReasoningTokens:  resp.Usage.OutputTokensDetails.ReasoningTokens,
		}
	}

	model := strings.TrimSpace(resp.Model)
	if model == "" {
		model = requestedModel
	}

	return &ai.ClassificationProviderResponse{
		Answers: parsed,
		Usage:   usage,
		Model:   model,
	}, nil
}

func decodeOpenAIChoiceAnswer(provider, key string, ans openAIDecisionAnswer) (ai.ChoiceAnswer, error) {
	if ans.Type != "choice" {
		return ai.ChoiceAnswer{}, &ai.ProviderError{
			Provider: provider,
			Message:  fmt.Sprintf("choice answer %q expected type \"choice\" (got %q)", key, ans.Type),
		}
	}

	choice, ok := formatOpenAIDecisionChoiceValue(ans.Choice)
	if !ok {
		return ai.ChoiceAnswer{}, &ai.ProviderError{
			Provider: provider,
			Message:  fmt.Sprintf("choice answer %q missing valid `choice` value", key),
		}
	}

	probs := make(map[string]float64, len(ans.Probabilities))
	for _, entry := range ans.Probabilities {
		if entry.Probability == nil {
			continue
		}
		if val, ok := formatOpenAIDecisionChoiceValue(entry.Value); ok {
			probs[val] = *entry.Probability
		}
	}

	prob, ok := probs[choice]
	if !ok && ans.Confidence != nil {
		prob = *ans.Confidence
	}
	conf := prob
	if ans.Confidence != nil {
		conf = *ans.Confidence
	}

	return ai.ChoiceAnswer{
		Choice:        choice,
		Probability:   prob,
		Confidence:    conf,
		Probabilities: probs,
	}, nil
}

func decodeOpenAIScoreAnswer(provider, key string, requestedLevels []string, ans openAIDecisionAnswer) (ai.ScoreAnswer, error) {
	if ans.Type != "score" || ans.Score == nil {
		return ai.ScoreAnswer{}, &ai.ProviderError{
			Provider: provider,
			Message:  fmt.Sprintf("score answer %q expected type \"score\" with numeric `score` (got type %q)", key, ans.Type),
		}
	}

	type indexedProb struct {
		pos    int
		hasVal bool
		val    float64
		entry  openAIDecisionProb
	}
	indexed := make([]indexedProb, 0, len(ans.Probabilities))
	for pos, entry := range ans.Probabilities {
		if entry.Probability == nil {
			continue
		}
		val, hasVal := openAIDecisionNumericValue(entry.Value)
		indexed = append(indexed, indexedProb{
			pos:    pos,
			hasVal: hasVal,
			val:    val,
			entry:  entry,
		})
	}
	slices.SortStableFunc(indexed, func(a, b indexedProb) int {
		switch {
		case a.hasVal && b.hasVal:
			return cmp.Compare(a.val, b.val)
		case a.hasVal:
			return -1
		case b.hasVal:
			return 1
		default:
			return cmp.Compare(a.pos, b.pos)
		}
	})

	probs := make([]float64, 0, len(indexed))
	legend := make([]string, 0, len(indexed))
	for idx, item := range indexed {
		probs = append(probs, *item.entry.Probability)
		label := strings.TrimSpace(item.entry.Label)
		if label == "" && idx < len(requestedLevels) {
			label = requestedLevels[idx]
		}
		legend = append(legend, label)
	}
	if len(legend) == 0 && len(requestedLevels) > 0 {
		legend = append([]string(nil), requestedLevels...)
	}

	conf := 0.0
	if ans.Confidence != nil {
		conf = *ans.Confidence
	} else {
		for _, prob := range probs {
			if prob > conf {
				conf = prob
			}
		}
	}

	return ai.ScoreAnswer{
		Score:         *ans.Score,
		Confidence:    conf,
		Probabilities: probs,
		Legend:        legend,
	}, nil
}

func formatOpenAIDecisionChoiceValue(v any) (string, bool) {
	switch typed := v.(type) {
	case string:
		return typed, typed != ""
	case bool:
		return strconv.FormatBool(typed), true
	default:
		return "", false
	}
}

func openAIDecisionNumericValue(v any) (float64, bool) {
	switch typed := v.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
}

func classifyOpenAIHTTPError(provider string, status int, headers http.Header, body []byte) error {
	code, msg := extractOpenAIErrorMessage(body)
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
			RetryAfter: parseOpenAIRetryAfter(headers.Get("Retry-After")),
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

func extractOpenAIErrorMessage(body []byte) (code, msg string) {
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
		code = openAIStringField(errObj, "code")
		if code == "" {
			code = openAIStringField(errObj, "type")
		}
		if code == "" {
			code = openAIStringField(errObj, "status")
		}
		if m := openAIStringField(errObj, "message"); m != "" {
			return code, m
		}
	}
	if m := openAIStringField(parsed, "message"); m != "" {
		return openAIStringField(parsed, "code"), m
	}
	return "", strings.TrimSpace(string(body))
}

func openAIStringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func parseOpenAIRetryAfter(val string) time.Duration {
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
