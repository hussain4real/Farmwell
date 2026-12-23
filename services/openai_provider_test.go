package services

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
)

func testOpenAIConfig(baseURL string) config.AI {
	return config.AI{
		Default:                "openai",
		ClassificationProvider: "openai",
		EmbeddingsProvider:     "openai",
		ImagesProvider:         "openai",
		AudioProvider:          "openai",
		TranscriptionProvider:  "openai",
		OpenAI: config.AIOpenAI{
			APIKey:       "test-openai-key",
			BaseURL:      baseURL,
			Organization: "org_test",
			Project:      "proj_test",
			Headers: map[string]string{
				"X-Provider-Header": "provider-val",
				"X-Override":        "from-config",
			},
		},
	}
}

func TestOpenAIProviderClassifyRequestEncodingsAndHeaders(t *testing.T) {
	t.Run("all question types, headers, org, project, provider options, plain text input", func(t *testing.T) {
		var (
			capturedBody    map[string]any
			capturedHeaders http.Header
			capturedPath    string
		)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedPath = r.URL.Path
			capturedHeaders = r.Header.Clone()
			if err := json.UnmarshalRead(r.Body, &capturedBody); err != nil {
				t.Errorf("decode request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{
				"model": "gpt-6-luna",
				"answers": [
					{"type": "predicate", "name": "is_urgent", "probability": 0.91},
					{"type": "choice", "name": "category", "choice": "billing", "confidence": 0.88, "probabilities": [{"value": "billing", "probability": 0.85}, {"value": "support", "probability": 0.15}]},
					{"type": "score", "name": "severity", "score": 1.6, "probabilities": [{"label": "Critical", "value": 2, "probability": 0.65}, {"label": "Low", "value": 0, "probability": 0.05}, {"label": "Medium", "value": 1, "probability": 0.30}]}
				],
				"usage": {
					"input_tokens": 120,
					"output_tokens": 0,
					"input_tokens_details": {"cached_tokens": 40, "cache_write_tokens": 10},
					"output_tokens_details": {"reasoning_tokens": 0}
				}
			}`)
		}))
		defer srv.Close()

		provider := NewOpenAIProviderWithClient(testOpenAIConfig(srv.URL+"/v1/"), t.TempDir(), srv.Client())
		resp, err := provider.Classify(context.Background(), ai.ClassificationRequest{
			Input: ai.ClassificationInput{Text: "Please fix our double charge immediately."},
			Questions: []ai.Question{
				{
					Key:              "is_urgent",
					Kind:             ai.QuestionBoolean,
					Instructions:     "Is this urgent?",
					TrueDescription:  "Mentions outage or immediate billing issue",
					FalseDescription: "Routine inquiry",
				},
				{
					Key:          "category",
					Kind:         ai.QuestionChoice,
					Instructions: "Pick a category",
					Options: []ai.ChoiceOption{
						ai.Option("billing", "Payment or invoice questions"),
						ai.Option("support"),
					},
				},
				ai.ScoreQuestion("severity", "Rate severity", "Low: Minor inconvenience", "Medium", "Critical: Blocking work"),
			},
			ProviderOptions: map[string]any{
				"prompt_cache_key":     "farmwell-classify-v1",
				"prompt_cache_options": map[string]any{"ttl": "5m"},
				"safety_identifier":    "tenant-42",
				"model":                "should-be-overridden",
			},
			Headers: map[string]string{
				"X-Override":       "from-request",
				"X-Request-Header": "req-val",
				"Content-Type":     "text/plain",
				"Accept":           "text/plain",
			},
		})
		if err != nil {
			t.Fatalf("Classify error: %v", err)
		}

		if capturedPath != "/v1/decisions" {
			t.Fatalf("expected path /v1/decisions, got %q", capturedPath)
		}
		if capturedHeaders.Get("Authorization") != "Bearer test-openai-key" {
			t.Fatalf("unexpected Authorization header: %q", capturedHeaders.Get("Authorization"))
		}
		if capturedHeaders.Get("OpenAI-Organization") != "org_test" {
			t.Fatalf("unexpected OpenAI-Organization header: %q", capturedHeaders.Get("OpenAI-Organization"))
		}
		if capturedHeaders.Get("OpenAI-Project") != "proj_test" {
			t.Fatalf("unexpected OpenAI-Project header: %q", capturedHeaders.Get("OpenAI-Project"))
		}
		if capturedHeaders.Get("X-Provider-Header") != "provider-val" || capturedHeaders.Get("X-Request-Header") != "req-val" || capturedHeaders.Get("X-Override") != "from-request" {
			t.Fatalf("unexpected custom headers: %#v", capturedHeaders)
		}
		if capturedHeaders.Get("Content-Type") != "application/json" || capturedHeaders.Get("Accept") != "application/json" {
			t.Fatalf("expected application/json Content-Type and Accept, got %q / %q", capturedHeaders.Get("Content-Type"), capturedHeaders.Get("Accept"))
		}

		if capturedBody["model"] != "gpt-6-luna" {
			t.Fatalf("expected default model gpt-6-luna, got %#v", capturedBody["model"])
		}
		if capturedBody["input"] != "Please fix our double charge immediately." {
			t.Fatalf("expected plain string input, got %#v", capturedBody["input"])
		}
		if capturedBody["prompt_cache_key"] != "farmwell-classify-v1" || capturedBody["safety_identifier"] != "tenant-42" {
			t.Fatalf("expected ProviderOptions preserved, got %#v", capturedBody)
		}
		if pco, ok := capturedBody["prompt_cache_options"].(map[string]any); !ok || pco["ttl"] != "5m" {
			t.Fatalf("expected prompt_cache_options preserved, got %#v", capturedBody["prompt_cache_options"])
		}

		questions, ok := capturedBody["questions"].([]any)
		if !ok || len(questions) != 3 {
			t.Fatalf("expected 3 encoded questions array, got %#v", capturedBody["questions"])
		}

		qBool := questions[0].(map[string]any)
		wantInst := "Is this urgent?\nTrue when: Mentions outage or immediate billing issue\nFalse when: Routine inquiry"
		if qBool["type"] != "predicate" || qBool["name"] != "is_urgent" || qBool["instructions"] != wantInst {
			t.Fatalf("unexpected predicate question: %#v", qBool)
		}
		if _, hasCriteria := qBool["criteria"]; hasCriteria {
			t.Fatalf("predicate question must not include criteria field: %#v", qBool)
		}

		qChoice := questions[1].(map[string]any)
		choices := qChoice["choices"].([]any)
		if qChoice["type"] != "choice" || qChoice["name"] != "category" || len(choices) != 2 {
			t.Fatalf("unexpected choice question: %#v", qChoice)
		}
		c0 := choices[0].(map[string]any)
		c1 := choices[1].(map[string]any)
		if c0["value"] != "billing" || c0["description"] != "Payment or invoice questions" {
			t.Fatalf("unexpected choice[0]: %#v", c0)
		}
		if c1["value"] != "support" {
			t.Fatalf("unexpected choice[1]: %#v", c1)
		}
		if _, hasDesc := c1["description"]; hasDesc {
			t.Fatalf("expected blank option description omitted, got %#v", c1)
		}

		qScore := questions[2].(map[string]any)
		levels := qScore["levels"].([]any)
		if qScore["type"] != "score" || qScore["name"] != "severity" || len(levels) != 3 {
			t.Fatalf("unexpected score question: %#v", qScore)
		}
		if !reflect.DeepEqual(levels[0], map[string]any{"label": "Low", "description": "Minor inconvenience"}) {
			t.Fatalf("unexpected level[0]: %#v", levels[0])
		}
		if !reflect.DeepEqual(levels[1], map[string]any{"label": "Medium"}) {
			t.Fatalf("unexpected level[1]: %#v", levels[1])
		}
		if !reflect.DeepEqual(levels[2], map[string]any{"label": "Critical", "description": "Blocking work"}) {
			t.Fatalf("unexpected level[2]: %#v", levels[2])
		}

		// Verify decoded answers and usage.
		if resp.Model != "gpt-6-luna" {
			t.Fatalf("unexpected response model: %q", resp.Model)
		}
		ba, err := resp.Answers.Boolean("is_urgent")
		if err != nil || ba.Probability != 0.91 || math.Abs(ba.Confidence-0.82) > 1e-9 {
			t.Fatalf("unexpected boolean answer: %#v err=%v", ba, err)
		}
		ca, err := resp.Answers.Choice("category")
		if err != nil || ca.Choice != "billing" || ca.Probability != 0.85 || ca.Confidence != 0.88 || ca.Probabilities["support"] != 0.15 {
			t.Fatalf("unexpected choice answer: %#v err=%v", ca, err)
		}
		sa, err := resp.Answers.Score("severity")
		if err != nil || sa.Score != 1.6 || sa.Confidence != 0.65 {
			t.Fatalf("unexpected score answer: %#v err=%v", sa, err)
		}
		if !reflect.DeepEqual(sa.Probabilities, []float64{0.05, 0.30, 0.65}) {
			t.Fatalf("expected sorted score probabilities [0.05 0.30 0.65], got %v", sa.Probabilities)
		}
		if !reflect.DeepEqual(sa.Legend, []string{"Low", "Medium", "Critical"}) {
			t.Fatalf("expected sorted score legend [Low Medium Critical], got %v", sa.Legend)
		}
		if resp.Usage.InputTokens != 120 || resp.Usage.OutputTokens != 0 || resp.Usage.CacheReadTokens != 40 || resp.Usage.CacheWriteTokens != 10 || resp.Usage.ReasoningTokens != 0 {
			t.Fatalf("unexpected usage: %#v", resp.Usage)
		}
	})

	t.Run("input_json object, array of objects, scalar fallback, and images", func(t *testing.T) {
		var captured []map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.UnmarshalRead(r.Body, &body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			captured = append(captured, body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"model":"gpt-6-luna","answers":[{"type":"predicate","name":"ok","probability":0.5}]}`)
		}))
		defer srv.Close()

		provider := NewOpenAIProviderWithClient(testOpenAIConfig(srv.URL), t.TempDir(), srv.Client())
		q := []ai.Question{ai.BooleanQuestion("ok", "Ok?")}

		cases := []struct {
			name  string
			input ai.ClassificationInput
			check func(t *testing.T, body map[string]any)
		}{
			{
				name: "object context with text and images",
				input: ai.ClassificationInput{
					Text:       "Inspect receipt",
					Context:    map[string]any{"total": 49, "currency": "USD"},
					HasContext: true,
					Attachments: []ai.Attachment{
						{Kind: ai.AttachmentBase64, MediaType: "", Data: "YWJj"},
						{Kind: ai.AttachmentURL, MediaType: "image/jpeg", URL: "https://example.com/photo.jpg"},
					},
				},
				check: func(t *testing.T, body map[string]any) {
					parts := mustUserParts(t, body["input"])
					if len(parts) != 4 {
						t.Fatalf("expected 4 parts, got %#v", parts)
					}
					if parts[0]["type"] != "input_text" || parts[0]["text"] != "Inspect receipt" {
						t.Fatalf("unexpected part[0]: %#v", parts[0])
					}
					if parts[1]["type"] != "input_json" {
						t.Fatalf("expected input_json part, got %#v", parts[1])
					}
					if parts[2]["type"] != "input_image" || parts[2]["image_url"] != "data:image/png;base64,YWJj" {
						t.Fatalf("unexpected part[2]: %#v", parts[2])
					}
					if parts[3]["type"] != "input_image" || parts[3]["image_url"] != "https://example.com/photo.jpg" {
						t.Fatalf("unexpected part[3]: %#v", parts[3])
					}
				},
			},
			{
				name: "array of objects context uses input_json",
				input: ai.ClassificationInput{
					Context:    []map[string]any{{"id": 1}, {"id": 2}},
					HasContext: true,
				},
				check: func(t *testing.T, body map[string]any) {
					parts := mustUserParts(t, body["input"])
					if len(parts) != 1 || parts[0]["type"] != "input_json" {
						t.Fatalf("expected single input_json part for array of objects, got %#v", parts)
					}
				},
			},
			{
				name: "scalar context falls back to input_text",
				input: ai.ClassificationInput{
					Context:    "scalar-value",
					HasContext: true,
				},
				check: func(t *testing.T, body map[string]any) {
					parts := mustUserParts(t, body["input"])
					if len(parts) != 1 || parts[0]["type"] != "input_text" || parts[0]["text"] != `"scalar-value"` {
						t.Fatalf("expected input_text fallback for scalar context, got %#v", parts)
					}
				},
			},
			{
				name: "mixed array context falls back to input_text",
				input: ai.ClassificationInput{
					Context:    []any{map[string]any{"id": 1}, "plain"},
					HasContext: true,
				},
				check: func(t *testing.T, body map[string]any) {
					parts := mustUserParts(t, body["input"])
					if len(parts) != 1 || parts[0]["type"] != "input_text" {
						t.Fatalf("expected input_text fallback for mixed array, got %#v", parts)
					}
				},
			},
			{
				name: "oversized json context falls back to input_text",
				input: ai.ClassificationInput{
					Context:    map[string]any{"blob": strings.Repeat("x", openAIDecisionsMaxJSONBytes)},
					HasContext: true,
				},
				check: func(t *testing.T, body map[string]any) {
					parts := mustUserParts(t, body["input"])
					if len(parts) != 1 || parts[0]["type"] != "input_text" {
						t.Fatalf("expected input_text fallback for >256KiB JSON, got %#v", parts)
					}
				},
			},
		}

		for i, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := provider.Classify(context.Background(), ai.ClassificationRequest{
					Input:     tc.input,
					Questions: q,
				}); err != nil {
					t.Fatalf("Classify error: %v", err)
				}
				tc.check(t, captured[i])
			})
		}
	})
}

func TestOpenAIProviderClassifyValidationErrors(t *testing.T) {
	pNoKey := NewOpenAIProviderWithClient(config.AI{}, t.TempDir(), http.DefaultClient)
	if _, err := pNoKey.Classify(context.Background(), ai.ClassificationRequest{
		Input:     ai.ClassificationInput{Text: "hi"},
		Questions: []ai.Question{ai.BooleanQuestion("q", "q?")},
	}); err == nil || !strings.Contains(err.Error(), "no API key configured") {
		t.Fatalf("expected missing API key error, got %v", err)
	}

	p := NewOpenAIProviderWithClient(testOpenAIConfig("http://127.0.0.1:0"), t.TempDir(), http.DefaultClient)

	// 0 questions and >400 questions.
	for _, count := range []int{0, openAIDecisionsMaxQuestions + 1} {
		qs := make([]ai.Question, count)
		for i := range qs {
			qs[i] = ai.BooleanQuestion(fmt.Sprintf("q%d", i), "ok?")
		}
		_, err := p.Classify(context.Background(), ai.ClassificationRequest{Questions: qs})
		var pe *ai.ProviderError
		if !errors.As(err, &pe) {
			t.Fatalf("count=%d: expected *ai.ProviderError, got %T: %v", count, err, err)
		}
	}

	// Choice options limits (<2, >255).
	tooManyOpts := make([]ai.ChoiceOption, openAIDecisionsMaxChoices+1)
	for i := range tooManyOpts {
		tooManyOpts[i] = ai.Option(fmt.Sprintf("o%d", i))
	}
	for _, opts := range [][]ai.ChoiceOption{{ai.Option("only")}, tooManyOpts} {
		_, err := p.Classify(context.Background(), ai.ClassificationRequest{
			Questions: []ai.Question{ai.ChoiceQuestion("c", "pick", opts...)},
		})
		var pe *ai.ProviderError
		if !errors.As(err, &pe) {
			t.Fatalf("opts=%d: expected *ai.ProviderError, got %T: %v", len(opts), err, err)
		}
	}

	// Score levels limits (<2, >10).
	for _, levels := range [][]string{{"only"}, make([]string, openAIDecisionsMaxScoreLevels+1)} {
		_, err := p.Classify(context.Background(), ai.ClassificationRequest{
			Questions: []ai.Question{ai.ScoreQuestion("s", "rate", levels...)},
		})
		var pe *ai.ProviderError
		if !errors.As(err, &pe) {
			t.Fatalf("levels=%d: expected *ai.ProviderError, got %T: %v", len(levels), err, err)
		}
	}

	// Non-image attachment rejection.
	_, err := p.Classify(context.Background(), ai.ClassificationRequest{
		Input: ai.ClassificationInput{
			Attachments: []ai.Attachment{{Kind: ai.AttachmentBase64, MediaType: "application/pdf", Data: "JVBER"}},
		},
		Questions: []ai.Question{ai.BooleanQuestion("q", "q?")},
	})
	var pe *ai.ProviderError
	if !errors.As(err, &pe) || !strings.Contains(pe.Message, "image") {
		t.Fatalf("expected non-image ProviderError, got %T: %v", err, err)
	}

	// Invalid image URL rejection.
	_, err = p.Classify(context.Background(), ai.ClassificationRequest{
		Input: ai.ClassificationInput{
			Attachments: []ai.Attachment{{Kind: ai.AttachmentURL, MediaType: "image/png", URL: "file:///etc/passwd"}},
		},
		Questions: []ai.Question{ai.BooleanQuestion("q", "q?")},
	})
	if !errors.As(err, &pe) {
		t.Fatalf("expected invalid URL ProviderError, got %T: %v", err, err)
	}

	// Unresolved attachment rejection.
	_, err = p.Classify(context.Background(), ai.ClassificationRequest{
		Input: ai.ClassificationInput{
			Attachments: []ai.Attachment{{Kind: ai.AttachmentPath, MediaType: "image/png", Path: "/tmp/x.png"}},
		},
		Questions: []ai.Question{ai.BooleanQuestion("q", "q?")},
	})
	if err == nil || !strings.Contains(err.Error(), "not resolved") {
		t.Fatalf("expected unresolved attachment error, got %v", err)
	}
}

func TestOpenAIProviderClassifyResponseDecodings(t *testing.T) {
	t.Run("bool choice value, confidence fallbacks, reasoning tokens, and positional fallback", func(t *testing.T) {
		raw := `{
			"model": "",
			"answers": [
				{"type": "choice", "choice": true, "probabilities": [{"value": true, "probability": 0.72}, {"value": false, "probability": 0.28}]},
				{"type": "score", "score": 0.9, "probabilities": [{"value": 1, "probability": 0.8}, {"value": 0, "probability": 0.2}]}
			],
			"usage": {
				"input_tokens": 50,
				"output_tokens": 10,
				"output_tokens_details": {"reasoning_tokens": 4}
			}
		}`
		resp, err := decodeOpenAIDecisionsResponse("openai", "gpt-6-luna", []ai.Question{
			ai.ChoiceQuestion("flag", "True or false?", ai.Option("true"), ai.Option("false")),
			ai.ScoreQuestion("tier", "Rate", "Tier 0", "Tier 1"),
		}, []byte(raw))
		if err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if resp.Model != "gpt-6-luna" {
			t.Fatalf("expected fallback requested model gpt-6-luna, got %q", resp.Model)
		}
		ca, err := resp.Answers.Choice("flag")
		if err != nil || ca.Choice != "true" || ca.Probability != 0.72 || ca.Confidence != 0.72 || ca.Probabilities["false"] != 0.28 {
			t.Fatalf("unexpected bool choice answer: %#v err=%v", ca, err)
		}
		sa, err := resp.Answers.Score("tier")
		if err != nil || sa.Score != 0.9 || sa.Confidence != 0.8 || !reflect.DeepEqual(sa.Legend, []string{"Tier 0", "Tier 1"}) || !reflect.DeepEqual(sa.Probabilities, []float64{0.2, 0.8}) {
			t.Fatalf("unexpected score answer: %#v err=%v", sa, err)
		}
		if resp.Usage.ReasoningTokens != 4 || resp.Usage.OutputTokens != 10 {
			t.Fatalf("unexpected usage: %#v", resp.Usage)
		}
	})

	t.Run("single refusal returns ProviderError with code refusal", func(t *testing.T) {
		raw := `{"model":"gpt-6-luna","answers":[{"type":"refusal","name":"blocked"}]}`
		_, err := decodeOpenAIDecisionsResponse("openai", "gpt-6-luna", []ai.Question{
			ai.BooleanQuestion("blocked", "Refused?"),
		}, []byte(raw))
		var pe *ai.ProviderError
		if !errors.As(err, &pe) || pe.Code != "refusal" || !strings.Contains(pe.Message, "blocked") {
			t.Fatalf("expected refusal ProviderError, got %T: %v", err, err)
		}
	})

	t.Run("partial multi-question refusal omits refused key", func(t *testing.T) {
		raw := `{
			"model": "gpt-6-luna",
			"answers": [
				{"type": "refusal", "name": "blocked"},
				{"type": "predicate", "name": "allowed", "probability": 0.25}
			]
		}`
		resp, err := decodeOpenAIDecisionsResponse("openai", "gpt-6-luna", []ai.Question{
			ai.BooleanQuestion("blocked", "Refused?"),
			ai.BooleanQuestion("allowed", "Allowed?"),
		}, []byte(raw))
		if err != nil {
			t.Fatalf("expected partial refusal to succeed, got %v", err)
		}
		if _, exists := resp.Answers["blocked"]; exists {
			t.Fatalf("expected refused key omitted, got %#v", resp.Answers)
		}
		ba, err := resp.Answers.Boolean("allowed")
		if err != nil || ba.Probability != 0.25 {
			t.Fatalf("unexpected allowed answer: %#v err=%v", ba, err)
		}
	})

	t.Run("all-refused multi-question request returns ProviderError", func(t *testing.T) {
		raw := `{
			"model": "gpt-6-luna",
			"answers": [
				{"type": "refusal", "name": "q1"},
				{"type": "refusal", "name": "q2"}
			]
		}`
		_, err := decodeOpenAIDecisionsResponse("openai", "gpt-6-luna", []ai.Question{
			ai.BooleanQuestion("q1", "Q1?"),
			ai.BooleanQuestion("q2", "Q2?"),
		}, []byte(raw))
		var pe *ai.ProviderError
		if !errors.As(err, &pe) || pe.Code != "refusal" {
			t.Fatalf("expected refusal ProviderError, got %T: %v", err, err)
		}
	})
}

func TestOpenAIProviderClassifyHTTPErrors(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		retryAfter string
		body       string
		check      func(t *testing.T, err error)
	}{
		{
			name:   "401 unauthorized",
			status: http.StatusUnauthorized,
			body:   `{"error":{"code":"invalid_api_key","message":"Bad key"}}`,
			check: func(t *testing.T, err error) {
				var pe *ai.ProviderError
				if !errors.As(err, &pe) || pe.Status != 401 || pe.Retryable || pe.Code != "invalid_api_key" {
					t.Fatalf("unexpected 401 error: %T: %#v", err, err)
				}
			},
		},
		{
			name:   "402 payment required",
			status: http.StatusPaymentRequired,
			body:   `{"error":{"message":"Billing inactive"}}`,
			check: func(t *testing.T, err error) {
				var ice *ai.InsufficientCreditsError
				if !errors.As(err, &ice) || !strings.Contains(ice.Message, "Billing inactive") {
					t.Fatalf("unexpected 402 error: %T: %v", err, err)
				}
			},
		},
		{
			name:       "429 rate limited with Retry-After",
			status:     http.StatusTooManyRequests,
			retryAfter: "7",
			body:       `{"error":{"code":"rate_limit_exceeded","message":"Slow down"}}`,
			check: func(t *testing.T, err error) {
				var rle *ai.RateLimitedError
				if !errors.As(err, &rle) || rle.RetryAfter != 7*time.Second || rle.Message != "Slow down" {
					t.Fatalf("unexpected 429 error: %T: %#v", err, err)
				}
			},
		},
		{
			name:   "500 retryable provider error",
			status: http.StatusInternalServerError,
			body:   `{"error":{"type":"server_error","message":"Boom"}}`,
			check: func(t *testing.T, err error) {
				var pe *ai.ProviderError
				if !errors.As(err, &pe) || pe.Status != 500 || !pe.Retryable {
					t.Fatalf("unexpected 500 error: %T: %#v", err, err)
				}
			},
		},
		{
			name:   "529 overloaded",
			status: 529,
			body:   `{"error":{"message":"Server overloaded"}}`,
			check: func(t *testing.T, err error) {
				var oe *ai.OverloadedError
				if !errors.As(err, &oe) || oe.Status != 529 {
					t.Fatalf("unexpected 529 error: %T: %#v", err, err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			provider := NewOpenAIProviderWithClient(testOpenAIConfig(srv.URL), t.TempDir(), srv.Client())
			_, err := provider.Classify(context.Background(), ai.ClassificationRequest{
				Input:     ai.ClassificationInput{Text: "test"},
				Questions: []ai.Question{ai.BooleanQuestion("q", "ok?")},
			})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			tc.check(t, err)
		})
	}

	t.Run("timeout maps to ai.ErrCancelled", func(t *testing.T) {
		done := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer srv.Close()
		defer close(done)

		provider := NewOpenAIProviderWithClient(testOpenAIConfig(srv.URL), t.TempDir(), srv.Client())
		_, err := provider.Classify(context.Background(), ai.ClassificationRequest{
			Input:     ai.ClassificationInput{Text: "test"},
			Questions: []ai.Question{ai.BooleanQuestion("q", "ok?")},
			Timeout:   25 * time.Millisecond,
		})
		if !errors.Is(err, ai.ErrCancelled) {
			t.Fatalf("expected ai.ErrCancelled on timeout, got %T: %v", err, err)
		}
	})
}

func TestOpenAIProviderEmbeddedDelegationAndName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// Base64 encoding of little-endian float32(1.0) = [0x00, 0x00, 0x80, 0x3f] -> "AACAPw=="
		_, _ = fmt.Fprint(w, `{"model":"text-embedding-3-small","data":[{"index":0,"embedding":"AACAPw=="}],"usage":{"prompt_tokens":3,"total_tokens":3}}`)
	}))
	defer srv.Close()

	provider := NewOpenAIProviderWithClient(testOpenAIConfig(srv.URL), t.TempDir(), srv.Client())
	if provider.Name() != "openai" {
		t.Fatalf("expected Name() == openai, got %q", provider.Name())
	}
	if provider.DefaultClassificationModel() != "gpt-6-luna" {
		t.Fatalf("expected DefaultClassificationModel() == gpt-6-luna, got %q", provider.DefaultClassificationModel())
	}

	resp, err := provider.Embed(context.Background(), ai.EmbeddingRequest{
		Model:  "text-embedding-3-small",
		Inputs: []ai.EmbeddingInput{{Text: "hello"}},
	})
	if err != nil {
		t.Fatalf("embedded Embed failed: %v", err)
	}
	if len(resp.Embeddings) != 1 || len(resp.Embeddings[0]) != 1 || resp.Embeddings[0][0] != 1.0 {
		t.Fatalf("unexpected embedding response: %#v", resp)
	}
}

func mustUserParts(t *testing.T, input any) []map[string]any {
	t.Helper()
	msgs, ok := input.([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("expected single user message array, got %#v", input)
	}
	msg, ok := msgs[0].(map[string]any)
	if !ok || msg["role"] != "user" {
		t.Fatalf("expected user role message, got %#v", msgs[0])
	}
	rawParts, ok := msg["content"].([]any)
	if !ok {
		t.Fatalf("expected content array, got %#v", msg["content"])
	}
	out := make([]map[string]any, len(rawParts))
	for i, rp := range rawParts {
		out[i], ok = rp.(map[string]any)
		if !ok {
			t.Fatalf("expected object part at %d, got %#v", i, rp)
		}
	}
	return out
}
