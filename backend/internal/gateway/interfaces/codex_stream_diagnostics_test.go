package interfaces

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bosapi/backend/internal/platform/logging"
)

func TestCodexStreamFailureDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, payload, kind, code, errorType, status, reason string
	}{
		{"failed", `{"type":"response.failed","response":{"status":"failed","error":{"code":"insufficient_quota","type":"server_error","message":"quota exhausted"},"output":["PRIVATE_OUTPUT"]}}`, "response.failed", "insufficient_quota", "server_error", "failed", ""},
		{"nested error", `{"type":"error","error":{"code":"rate_limit_exceeded","type":"rate_limit_error","message":"quota exhausted"}}`, "error", "rate_limit_exceeded", "rate_limit_error", "", ""},
		{"flat error", `{"type":"error","code":"invalid_request","message":"quota exhausted","input":"PRIVATE_INPUT"}`, "error", "invalid_request", "error", "", ""},
		{"incomplete", `{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"error":{"message":"quota exhausted"}}}`, "response.incomplete", "", "", "incomplete", "content_filter"},
		{"missing error", `{"type":"response.failed","response":{"status":"failed"}}`, "response.failed", "", "", "failed", ""},
		{"non scalar fields", `{"type":"error","error":{"code":{"private":"PRIVATE_NESTED"},"type":["PRIVATE_TYPE"],"message":{"private":"PRIVATE_MESSAGE"}}}`, "error", "", "", "", ""},
	} {
		for _, streaming := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "/json", true: "/stream"}[streaming], func(t *testing.T) {
				logs := captureUpstreamLogs(t)
				sink := &diagnosticLogSink{}
				logging.SetSink(sink)
				t.Cleanup(func() { logging.SetSink(nil) })
				a, key := geminiTestApp(t)
				a.data.Providers[0] = provider{ID: 1, Type: "oauth", Platform: "openai", APIFormat: "openai_responses", Status: "active", APIKey: "PRIVATE_PROVIDER_KEY", AccessToken: "PRIVATE_ACCESS_TOKEN", RefreshToken: "PRIVATE_REFRESH_TOKEN", AccountID: "account", ExpiresAt: time.Now().Add(time.Hour), Models: []string{"actual"}}
				message := "quota exhausted PRIVATE_PROVIDER_KEY PRIVATE_ACCESS_TOKEN PRIVATE_REFRESH_TOKEN " + key + "\napi_key=PRIVATE_EXTRA " + strings.Repeat("x", 600) + "PRIVATE_TAIL"
				encoded, _ := json.Marshal(message)
				payload := strings.ReplaceAll(tc.payload, `"quota exhausted"`, string(encoded))
				a.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.created\"}\n\ndata: " + payload + "\n\n"))}, nil
				})}
				request, _ := json.Marshal(map[string]any{"model": "actual", "stream": streaming, "messages": []any{map[string]any{"role": "user", "content": "hello"}}})
				r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(request)))
				r.Header.Set("Authorization", "Bearer "+key)
				r.Header.Set("X-Request-ID", "req_codex_failure")
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				line := completedDiagnostic(t, logs.String())
				for _, want := range []string{"result_status=502", "error_code=upstream_error", "failure_stage=upstream_stream", `stream_frame=2`, `stream_event="` + tc.kind + `"`, `upstream_error_code="` + tc.code + `"`, `upstream_error_type="` + tc.errorType + `"`, `upstream_response_status="` + tc.status + `"`, `upstream_incomplete_reason="` + tc.reason + `"`} {
					if !strings.Contains(line, want) {
						t.Fatalf("missing %q: %s", want, line)
					}
				}
				persisted := false
				for _, record := range sink.records {
					if record.Event == "gateway.upstream.stream_failed" && record.RequestID == "req_codex_failure" {
						persisted = true
						if strings.Contains(tc.payload, "quota exhausted") && !strings.Contains(record.Message, `upstream_error_message="quota exhausted [REDACTED]`) {
							t.Fatalf("missing redacted message: %s", record.Message)
						}
					}
				}
				if !persisted {
					t.Fatal("upstream failure event did not reach request-log sink")
				}
				wantStatus := 502
				if streaming {
					wantStatus = 200
				}
				if w.Code != wantStatus || !strings.Contains(w.Body.String(), "upstream_error") || strings.Contains(w.Body.String(), "[DONE]") || strings.Contains(w.Body.String(), "quota exhausted") {
					t.Fatalf("unexpected client response: %d %s", w.Code, w.Body.String())
				}
				select {
				case event := <-a.usageQueue:
					if event.Status != 502 || string(event.ErrorCode) != "upstream_error" {
						t.Fatalf("usage and diagnostics differ: %+v", event)
					}
				default:
					t.Fatal("missing usage")
				}
				for _, secret := range []string{"PRIVATE_", key} {
					if strings.Contains(logs.String(), secret) || strings.Contains(w.Body.String(), secret) {
						t.Fatalf("leaked %q: %s", secret, logs)
					}
				}
			})
		}
	}
}
