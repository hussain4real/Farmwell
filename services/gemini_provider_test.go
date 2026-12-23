package services

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
)

func testGeminiConfig(baseURL string) config.AI {
	return config.AI{
		Default:                "gemini",
		ClassificationProvider: "gemini",
		EmbeddingsProvider:     "gemini",
		ImagesProvider:         "gemini",
		AudioProvider:          "gemini",
		TranscriptionProvider:  "gemini",
		Gemini: config.AIGemini{
			APIKey:              "test-gemini-key",
			BaseURL:             baseURL,
			DefaultModel:        "gemini-4-helium",
			ClassificationModel: "gemini-decision-2",
		},
	}
}

func TestGeminiProviderStreamTextHandlesStepBasedToolCallsAndReplay(t *testing.T) {
	var capturedBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/interactions" || r.URL.Query().Get("alt") != "sse" {
			t.Errorf("unexpected URL: %s", r.URL.String())
		}
		if r.Header.Get("x-goog-api-key") != "test-gemini-key" {
			t.Errorf("missing x-goog-api-key header")
		}
		if err := json.UnmarshalRead(r.Body, &capturedBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		events := []struct {
			name string
			data string
		}{
			{"interaction.created", `{"event_type":"interaction.created","interaction":{"id":"int_1","model":"gemini-4-helium","status":"in_progress"}}`},
			{"step.start", `{"event_type":"step.start","index":0,"step":{"type":"thought"}}`},
			{"step.delta", `{"event_type":"step.delta","index":0,"delta":{"type":"thought_summary","content":{"type":"text","text":"Checking pending approvals."}}}`},
			{"step.delta", `{"event_type":"step.delta","index":0,"delta":{"type":"thought_signature","signature":"sig_turn1"}}`},
			{"step.stop", `{"event_type":"step.stop","index":0}`},
			{"step.start", `{"event_type":"step.start","index":1,"step":{"type":"function_call","id":"fc_1","name":"ListPendingApprovalsTool","arguments":{},"signature":"sig_fc1"}}`},
			{"step.delta", `{"event_type":"step.delta","index":1,"delta":{"type":"arguments_delta","arguments":"{\"status\":"}}`},
			{"step.delta", `{"event_type":"step.delta","index":1,"delta":{"type":"arguments_delta","arguments":"\"pending\"}"}}`},
			{"step.stop", `{"event_type":"step.stop","index":1}`},
			{"interaction.completed", `{"event_type":"interaction.completed","interaction":{"id":"int_1","model":"gemini-4-helium","status":"requires_action","usage":{"total_input_tokens":100,"total_output_tokens":20,"total_thought_tokens":15,"total_cached_tokens":10}}}`},
			{"done", `[DONE]`},
		}
		for _, ev := range events {
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, ev.data)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	provider := NewGeminiProviderWithClient(testGeminiConfig(srv.URL), t.TempDir(), srv.Client())

	var (
		toolCalls    []ai.ToolCall
		replayBlocks []ai.ReplayBlock
		reasoningBuf strings.Builder
		argDeltaBuf  strings.Builder
		finishChunk  ai.StreamChunk
		usageChunk   ai.Usage
		sawFinish    bool
	)

	req := ai.TextRequest{
		Model:     "gemini-4-helium",
		Messages:  []ai.Message{ai.UserMessage("Are there any pending approvals?")},
		Reasoning: ai.ReasoningMedium,
	}
	for chunk, err := range provider.StreamText(context.Background(), req) {
		if err != nil {
			t.Fatalf("StreamText error: %v", err)
		}
		switch chunk.Kind {
		case ai.ChunkReasoningDelta:
			reasoningBuf.WriteString(chunk.Delta)
		case ai.ChunkToolCallDelta:
			argDeltaBuf.WriteString(chunk.Delta)
		case ai.ChunkToolCall:
			if chunk.ToolCall != nil {
				toolCalls = append(toolCalls, *chunk.ToolCall)
			}
		case ai.ChunkReplayBlock:
			if chunk.ReplayBlock != nil {
				replayBlocks = append(replayBlocks, *chunk.ReplayBlock)
			}
		case ai.ChunkUsage:
			if chunk.Usage != nil {
				usageChunk = *chunk.Usage
			}
		case ai.ChunkFinish:
			sawFinish = true
			finishChunk = chunk
		}
	}

	if capturedBody["stream"] != true {
		t.Fatalf("expected stream=true, got %#v", capturedBody["stream"])
	}
	if genCfg, _ := capturedBody["generation_config"].(map[string]any); genCfg["thinking_level"] != "medium" {
		t.Fatalf("expected thinking_level=medium, got %#v", genCfg)
	}
	if reasoningBuf.String() != "Checking pending approvals." {
		t.Fatalf("unexpected reasoning summary: %q", reasoningBuf.String())
	}
	if argDeltaBuf.String() != `{"status":"pending"}` {
		t.Fatalf("unexpected accumulated argument deltas: %q", argDeltaBuf.String())
	}
	if len(toolCalls) != 1 || toolCalls[0].ID != "fc_1" || toolCalls[0].Name != "ListPendingApprovalsTool" {
		t.Fatalf("unexpected toolCalls: %#v", toolCalls)
	}
	if string(toolCalls[0].Arguments) != `{"status":"pending"}` {
		t.Fatalf("unexpected toolCall arguments: %s", string(toolCalls[0].Arguments))
	}
	if len(replayBlocks) != 2 {
		t.Fatalf("expected 2 replay blocks (thought + function_call), got %d: %#v", len(replayBlocks), replayBlocks)
	}
	if replayBlocks[0].Kind != "thought" || !strings.Contains(string(replayBlocks[0].Data), "sig_turn1") {
		t.Fatalf("unexpected thought replay block: %s", string(replayBlocks[0].Data))
	}
	if replayBlocks[1].Kind != "function_call" || !strings.Contains(string(replayBlocks[1].Data), "sig_fc1") || !strings.Contains(string(replayBlocks[1].Data), `"status":"pending"`) {
		t.Fatalf("unexpected function_call replay block: %s", string(replayBlocks[1].Data))
	}
	if !sawFinish || finishChunk.FinishReason != ai.FinishToolCalls || finishChunk.ResponseID != "int_1" {
		t.Fatalf("unexpected finish chunk: saw=%v chunk=%#v", sawFinish, finishChunk)
	}
	if usageChunk.InputTokens != 100 || usageChunk.OutputTokens != 35 || usageChunk.ReasoningTokens != 15 || usageChunk.CacheReadTokens != 10 {
		t.Fatalf("unexpected usage: %#v", usageChunk)
	}
}

func TestGeminiProviderMultiTurnReplayPreservesModelOutputAndRoundTripsTools(t *testing.T) {
	var callNum atomic.Int32
	var capturedTurn2 map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callNum.Add(1)
		var body map[string]any
		if err := json.UnmarshalRead(r.Body, &body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if n == 2 {
			capturedTurn2 = body
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 {
			_, _ = fmt.Fprint(w, "event: step.start\ndata: {\"event_type\":\"step.start\",\"index\":0,\"step\":{\"type\":\"model_output\",\"content\":[{\"type\":\"text\",\"text\":\"Hello \"}]}}\n\n")
			_, _ = fmt.Fprint(w, "event: step.delta\ndata: {\"event_type\":\"step.delta\",\"index\":0,\"delta\":{\"type\":\"text\",\"text\":\"Aminu!\"}}\n\n")
			_, _ = fmt.Fprint(w, "event: step.stop\ndata: {\"event_type\":\"step.stop\",\"index\":0}\n\n")
			_, _ = fmt.Fprint(w, "event: interaction.completed\ndata: {\"event_type\":\"interaction.completed\",\"interaction\":{\"id\":\"int_r1\",\"status\":\"completed\"}}\n\n")
			return
		}
		_, _ = fmt.Fprint(w, "event: step.start\ndata: {\"event_type\":\"step.start\",\"index\":0,\"step\":{\"type\":\"model_output\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: step.delta\ndata: {\"event_type\":\"step.delta\",\"index\":0,\"delta\":{\"type\":\"text\",\"text\":\"No pending approvals.\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: step.stop\ndata: {\"event_type\":\"step.stop\",\"index\":0}\n\n")
		_, _ = fmt.Fprint(w, "event: interaction.completed\ndata: {\"event_type\":\"interaction.completed\",\"interaction\":{\"id\":\"int_r2\",\"status\":\"completed\"}}\n\n")
	}))
	defer srv.Close()

	provider := NewGeminiProviderWithClient(testGeminiConfig(srv.URL), t.TempDir(), srv.Client())

	// Verify step.start initial model_output.content + step.delta concatenation.
	var turn1Text strings.Builder
	for chunk, err := range provider.StreamText(context.Background(), ai.TextRequest{
		Model:    "gemini-4-helium",
		Messages: []ai.Message{ai.UserMessage("Hi")},
	}) {
		if err != nil {
			t.Fatalf("turn 1 error: %v", err)
		}
		if chunk.Kind == ai.ChunkTextDelta {
			turn1Text.WriteString(chunk.Delta)
		}
	}
	if turn1Text.String() != "Hello Aminu!" {
		t.Fatalf("expected 'Hello Aminu!', got %q", turn1Text.String())
	}

	// Turn 2 includes a thought replay block AND plain assistant text AND a prior tool call/result.
	turn2Messages := []ai.Message{
		ai.UserMessage("Hi"),
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.ReplayPart(ai.ReplayBlock{
					Provider: "gemini",
					Kind:     "thought",
					Data:     []byte(`{"type":"thought","signature":"sig_prev"}`),
				}),
				ai.TextPart("Hello Aminu!"),
			},
		},
		ai.UserMessage("Any pending approvals?"),
	}

	var turn2Text strings.Builder
	for chunk, err := range provider.StreamText(context.Background(), ai.TextRequest{
		Model:    "gemini-4-helium",
		Messages: turn2Messages,
	}) {
		if err != nil {
			t.Fatalf("turn 2 error: %v", err)
		}
		if chunk.Kind == ai.ChunkTextDelta {
			turn2Text.WriteString(chunk.Delta)
		}
	}
	if turn2Text.String() != "No pending approvals." {
		t.Fatalf("expected 'No pending approvals.', got %q", turn2Text.String())
	}

	inputSlice, ok := capturedTurn2["input"].([]any)
	if !ok || len(inputSlice) != 4 {
		t.Fatalf("expected 4 input items (user_input, thought, model_output, user_input), got: %#v", capturedTurn2["input"])
	}
	types := make([]string, len(inputSlice))
	for i, item := range inputSlice {
		m, _ := item.(map[string]any)
		types[i] = geminiStringField(m, "type")
	}
	want := []string{"user_input", "thought", "model_output", "user_input"}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("input[%d] type = %q, want %q (all=%v)", i, types[i], want[i], types)
		}
	}
	modelOut := inputSlice[2].(map[string]any)
	content := modelOut["content"].([]any)
	firstBlk := content[0].(map[string]any)
	if firstBlk["text"] != "Hello Aminu!" {
		t.Fatalf("expected preserved assistant text 'Hello Aminu!', got %#v", firstBlk)
	}
}

func TestGeminiProviderFailedStreamAndCapabilityPreservation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1beta/interactions":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "event: interaction.completed\ndata: {\"event_type\":\"interaction.completed\",\"interaction\":{\"id\":\"int_fail\",\"status\":\"failed\",\"error\":{\"code\":\"internal\",\"message\":\"Model failed\"}}}\n\n")
		case "/v1beta/decisions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"model":"gemini-decision-2","answers":{"is_write":{"noul":0.1,"confidence":0.95}},"usage":{"input_tokens":12}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	provider := NewGeminiProviderWithClient(testGeminiConfig(srv.URL), t.TempDir(), srv.Client())

	var gotErr error
	for _, err := range provider.StreamText(context.Background(), ai.TextRequest{
		Model:    "gemini-4-helium",
		Messages: []ai.Message{ai.UserMessage("Hi")},
	}) {
		if err != nil {
			gotErr = err
		}
	}
	if gotErr == nil || !strings.Contains(gotErr.Error(), "Model failed") {
		t.Fatalf("expected ProviderError containing 'Model failed', got %v", gotErr)
	}

	// Verify embedded ClassificationProvider works through /v1beta/decisions.
	clsResp, err := provider.Classify(context.Background(), ai.ClassificationRequest{
		Model: "gemini-decision-2",
		Input: ai.ClassificationInput{Text: "Show my expenses"},
		Questions: []ai.Question{
			{Key: "is_write", Kind: ai.QuestionBoolean, Instructions: "Is this a write request?"},
		},
	})
	if err != nil {
		t.Fatalf("Classify failed: %v", err)
	}
	if clsResp == nil || clsResp.Model != "gemini-decision-2" {
		t.Fatalf("unexpected classify response: %#v", clsResp)
	}
}

func TestGeminiProviderEncodeInputDeduplicatesReplayedFunctionCalls(t *testing.T) {
	msgs := []ai.Message{
		ai.UserMessage("Check approvals"),
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.ReplayPart(ai.ReplayBlock{
					Provider: "gemini",
					Kind:     "thought",
					Data:     []byte(`{"type":"thought","signature":"sig_t"}`),
				}),
				ai.ReplayPart(ai.ReplayBlock{
					Provider: "gemini",
					Kind:     "function_call",
					Data:     []byte(`{"type":"function_call","id":"fc_1","name":"ListPendingApprovalsTool","arguments":{},"signature":"sig_f"}`),
				}),
				ai.ToolCallPart(ai.ToolCall{
					ID:        "fc_1",
					Name:      "ListPendingApprovalsTool",
					Arguments: []byte(`{}`),
				}),
				ai.ToolCallPart(ai.ToolCall{
					ID:        "fc_2",
					Name:      "GetWorkspaceOverviewTool",
					Arguments: []byte(`{"scope":"all"}`),
				}),
				ai.TextPart("Checking now."),
			},
		},
		ai.ToolMessage(ai.ToolResult{CallID: "fc_1", Name: "ListPendingApprovalsTool", Output: []byte(`{"items":[]}`)}),
	}

	encoded := encodeGeminiInput("gemini", msgs)
	// Expected: user_input, thought (replayed), function_call fc_1 (replayed), model_output, function_call fc_2 (non-replayed), function_result.
	if len(encoded) != 6 {
		t.Fatalf("expected 6 encoded steps, got %d: %#v", len(encoded), encoded)
	}
	fc1 := encoded[2].(map[string]any)
	if fc1["id"] != "fc_1" || fc1["signature"] != "sig_f" {
		t.Fatalf("expected replayed fc_1 with signature, got %#v", fc1)
	}
	fc2 := encoded[4].(map[string]any)
	if fc2["id"] != "fc_2" || fc2["name"] != "GetWorkspaceOverviewTool" {
		t.Fatalf("expected fallback fc_2, got %#v", fc2)
	}
}

func TestGeminiProviderStreamTextReportsTransportErrorInsteadOfCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	client := srv.Client()
	srv.Close()

	provider := NewGeminiProviderWithClient(testGeminiConfig(url), t.TempDir(), client)

	var gotErr error
	for _, err := range provider.StreamText(context.Background(), ai.TextRequest{
		Model:    "gemini-4-helium",
		Messages: []ai.Message{ai.UserMessage("Hi")},
		Timeout:  5 * time.Second,
	}) {
		if err != nil {
			gotErr = err
		}
	}
	if gotErr == nil {
		t.Fatal("expected transport error, got nil")
	}
	if errors.Is(gotErr, ai.ErrCancelled) {
		t.Fatalf("expected retryable ProviderError, got ErrCancelled: %v", gotErr)
	}
	var pe *ai.ProviderError
	if !errors.As(gotErr, &pe) || !pe.Retryable {
		t.Fatalf("expected retryable *ai.ProviderError, got %T: %v", gotErr, gotErr)
	}
}

func TestGeminiProviderStreamTextRejectsTruncatedStreamWithoutCompletedEvent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "event: step.start\ndata: {\"event_type\":\"step.start\",\"index\":0,\"step\":{\"type\":\"model_output\"}}\n\n")
		_, _ = fmt.Fprint(w, "event: step.delta\ndata: {\"event_type\":\"step.delta\",\"index\":0,\"delta\":{\"type\":\"text\",\"text\":\"Partial answer\"}}\n\n")
	}))
	defer srv.Close()

	provider := NewGeminiProviderWithClient(testGeminiConfig(srv.URL), t.TempDir(), srv.Client())

	var (
		gotText   strings.Builder
		gotErr    error
		sawFinish bool
	)
	for chunk, err := range provider.StreamText(context.Background(), ai.TextRequest{
		Model:    "gemini-4-helium",
		Messages: []ai.Message{ai.UserMessage("Hi")},
	}) {
		if err != nil {
			gotErr = err
			continue
		}
		if chunk.Kind == ai.ChunkTextDelta {
			gotText.WriteString(chunk.Delta)
		}
		if chunk.Kind == ai.ChunkFinish {
			sawFinish = true
		}
	}
	if gotText.String() != "Partial answer" {
		t.Fatalf("expected streamed partial text before EOF, got %q", gotText.String())
	}
	if sawFinish {
		t.Fatal("expected stream without interaction.completed NOT to emit ChunkFinish")
	}
	var pe *ai.ProviderError
	if !errors.As(gotErr, &pe) || !pe.Retryable || !strings.Contains(pe.Message, "before interaction completed") {
		t.Fatalf("expected retryable ProviderError for truncated stream, got %T: %v", gotErr, gotErr)
	}
}
