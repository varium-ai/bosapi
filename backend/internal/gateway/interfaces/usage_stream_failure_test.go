package interfaces

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnthropicStreamFailurePreservesPartialUsage(t *testing.T) {
	// Keep the initial usage and a delivered text block, but omit final usage.
	prefix := strings.Split(crossClaudeStream, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":1")[0]
	finalUsage := "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":7}}\n\n"
	upstreamError := "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"overloaded\"}}\n\n"
	for _, source := range []string{"chat", "messages"} {
		for _, tc := range []struct {
			name, suffix, wantUsage string
			output                  int64
			failed                  bool
		}{
			{"early EOF", "", "incomplete", 0, source == "chat"},
			{"upstream error", upstreamError, "incomplete", 0, true},
			{"partial output", "event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":3}}\n\n", "incomplete", 3, source == "chat"},
			{"invalid SSE JSON", "data: invalid\n\n", "incomplete", 0, source == "chat"},
			{"read failure", "", "incomplete", 0, true},
			{"stop without final usage", "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", "incomplete", 0, source == "chat"},
			{"error after final usage", finalUsage + upstreamError, "observed", 7, true},
			{"complete", finalUsage + "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", "observed", 7, false},
		} {
			t.Run(source+"/"+tc.name, func(t *testing.T) {
				a, key := crossTestApp(t, "anthropic_messages")
				a.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					var body io.Reader = byteFragmentReader{strings.NewReader(prefix + tc.suffix)}
					if tc.name == "read failure" {
						body = io.MultiReader(body, diagnosticErrorReader{err: io.ErrUnexpectedEOF})
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(body)}, nil
				})}
				path, request := "/v1/chat/completions", crossChatRequest
				if source == "messages" {
					path, request = "/v1/messages", crossMessagesRequest
				}
				request = strings.Replace(request, `"model":"alias"`, `"model":"alias","stream":true`, 1)
				r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(request))
				r.Header.Set("Authorization", "Bearer "+key)
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				if !strings.Contains(w.Body.String(), "hello") {
					t.Fatalf("partial text was lost: %s", w.Body.String())
				}
				select {
				case event := <-a.usageQueue:
					if event.Observation.UsageStatus != tc.wantUsage || (tc.wantUsage == "incomplete" && event.Observation.UsageError == "") {
						t.Fatalf("usage=%+v; want %s", event.Observation, tc.wantUsage)
					}
					if event.Metrics.InputTokens != 17 || event.Metrics.CacheReadTokens != 4 || event.Metrics.CacheWriteTokens != 2 || event.Metrics.OutputTokens != tc.output || event.Metrics.TotalTokens != 17+tc.output {
						t.Fatalf("observed tokens changed: %+v", event.Metrics)
					}
					if tc.failed && (event.Status < 400 || event.ErrorCode == "") {
						t.Fatalf("failed response counted as success: %+v", event)
					}
					stored := gatewayUsageRecord(event)
					if stored.UsageStatus != tc.wantUsage || stored.InputTokens != 17 || stored.OutputTokens != uint64(tc.output) {
						t.Fatalf("persistence changed partial usage: %+v", stored)
					}
				default:
					t.Fatal("missing usage event")
				}
			})
		}
	}
}

func TestGeminiErrorDoesNotFinalizeInitialUsage(t *testing.T) {
	state := &usageMetricsState{}
	observeSSEUsage(state, []byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}],\"usageMetadata\":{\"promptTokenCount\":10,\"candidatesTokenCount\":3}}\n\nevent: error\ndata: {\"type\":\"error\",\"error\":{\"message\":\"overloaded\"}}\n\n"), true)
	if !state.streamTerminal || state.usageError != "missing_final_usage" || state.metrics.InputTokens != 10 || state.metrics.OutputTokens != 3 {
		t.Fatalf("error finalized partial usage: %+v", state)
	}
}
