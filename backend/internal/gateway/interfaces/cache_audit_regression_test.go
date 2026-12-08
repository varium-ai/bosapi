package interfaces

import (
	gatewayinfra "bosapi/backend/internal/gateway/infrastructure"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCacheAuditExplicitWritesAndNestedCreation(t *testing.T) {
	for _, tc := range []struct {
		name, wire         string
		input, read, write int64
	}{
		{"responses", `{"input_tokens":100000,"output_tokens":1000,"input_tokens_details":{"cached_tokens":90000,"cache_write_tokens":5000}}`, 100000, 90000, 5000},
		{"chat", `{"prompt_tokens":100000,"completion_tokens":1000,"prompt_tokens_details":{"cached_tokens":90000,"cache_write_tokens":5000}}`, 100000, 90000, 5000},
		{"nested", `{"input_tokens":10,"cache_read_input_tokens":60,"cache_creation":{"ephemeral_5m_input_tokens":20,"ephemeral_1h_input_tokens":30}}`, 120, 60, 50},
		{"aggregate takes precedence", `{"input_tokens":10,"cache_read_input_tokens":60,"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":20,"ephemeral_1h_input_tokens":30}}`, 90, 60, 20},
		{"explicit aggregate zero", `{"input_tokens":10,"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":20}}`, 10, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var wire map[string]any
			if err := json.Unmarshal([]byte(tc.wire), &wire); err != nil {
				t.Fatal(err)
			}
			got := extractUsageFields(wire)
			if got.InputTokens != tc.input || got.CacheReadTokens != tc.read || got.CacheWriteTokens != tc.write || !got.CacheWriteObserved {
				t.Fatalf("usage=%+v", got)
			}
		})
	}
	unknown := extractUsageFields(map[string]any{"input_tokens": float64(10)})
	zero := extractUsageFields(map[string]any{"input_tokens": float64(10), "input_tokens_details": map[string]any{"cached_tokens": float64(0)}})
	if unknown.CacheReadObserved || !zero.CacheReadObserved {
		t.Fatalf("unknown=%+v zero=%+v", unknown, zero)
	}
}

func TestCacheAuditAnthropicPartialUpdates(t *testing.T) {
	state := &usageMetricsState{}
	for _, wire := range []string{
		`{"type":"message_start","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":60,"cache_creation_input_tokens":20}}}`,
		`{"type":"message_delta","usage":{"input_tokens":12,"output_tokens":5}}`,
	} {
		var value map[string]any
		_ = json.Unmarshal([]byte(wire), &value)
		observeUsageValue(state, value, "")
	}
	if got := state.metrics; got.InputTokens != 92 || got.TotalTokens != 97 || got.CacheReadTokens != 60 || got.CacheWriteTokens != 20 {
		t.Fatalf("usage=%+v", got)
	}
	observeUsageValue(state, map[string]any{"type": "message_delta", "usage": map[string]any{"cache_read_input_tokens": float64(0)}}, "")
	if state.metrics.InputTokens != 32 || state.metrics.CacheReadTokens != 0 {
		t.Fatalf("zero update=%+v", state.metrics)
	}
}

func TestCacheAuditSSEFrameBoundaries(t *testing.T) {
	for _, size := range []int{(1 << 20) - 200, 1 << 20, (1 << 20) + 200, maxUsageSSEFrame - 400} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			frame := `event: response.completed` + "\r\n" + `data: {"type":"response.completed","response":{"output":"` + strings.Repeat("x", size) + `","usage":{"input_tokens":100000,"output_tokens":1000,"input_tokens_details":{"cached_tokens":90000}}}}` + "\r\n\r\n"
			state := &usageMetricsState{}
			for i := 0; i < len(frame); i += 4093 {
				observeSSEUsage(state, []byte(frame[i:min(i+4093, len(frame))]), false)
			}
			observeSSEUsage(state, nil, true)
			if !state.metrics.Known || state.metrics.InputTokens != 100000 || state.metrics.CacheReadTokens != 90000 || state.usageError != "" {
				t.Fatalf("usage=%+v error=%s", state.metrics, state.usageError)
			}
		})
	}
	state := &usageMetricsState{}
	huge := "data: " + strings.Repeat("x", maxUsageSSEFrame+10) + "\n\n"
	observeSSEUsage(state, []byte(huge+"data: {\"usage\":{\"input_tokens\":10}}\n\n"), false)
	if state.usageError != "sse_frame_too_large" || state.metrics.InputTokens != 10 || len(state.streamBuffer) != 0 {
		t.Fatalf("state=%+v", state)
	}
}

func TestCacheAuditOAuthHTTPAccounting(t *testing.T) {
	for _, endpoint := range []string{"responses", "chat/completions"} {
		for _, mode := range []string{"json", "stream", "stream_without_usage"} {
			t.Run(endpoint+"/"+mode, func(t *testing.T) {
				a, key := crossTestApp(t, "openai_responses")
				p := a.data.Providers[0]
				p.Type, p.Platform, p.AccessToken, p.AccountID, p.ExpiresAt = "oauth", "openai", "token", "account", time.Now().Add(time.Hour)
				a.data.Providers[0] = p
				fixture := strings.Replace(codexMetadataStream, `"input_tokens":15,"output_tokens":5,"input_tokens_details":{"cached_tokens":0}`, `"input_tokens":100000,"output_tokens":1000,"input_tokens_details":{"cached_tokens":90000,"cache_write_tokens":5000}`, 1)
				a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(fixture))}, nil
				})}
				body := `{"model":"alias","input":[{"role":"user","content":"hello"}]`
				if endpoint == "chat/completions" {
					body = `{"model":"alias","messages":[{"role":"user","content":"hello"}]`
				}
				if mode != "json" {
					body += `,"stream":true`
					if endpoint == "chat/completions" {
						body += `,"stream_options":{"include_usage":` + fmt.Sprint(mode != "stream_without_usage") + `}`
					}
				}
				body += "}"
				r := httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, strings.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+key)
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				if w.Code != 200 {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
				select {
				case event := <-a.usageQueue:
					if event.Metrics.InputTokens != 100000 || event.Metrics.CacheReadTokens != 90000 || event.Metrics.CacheWriteTokens != 5000 || event.Metrics.TotalTokens != 101000 || !event.Metrics.CacheWriteObserved {
						t.Fatalf("usage=%+v", event.Metrics)
					}
					if math.Abs(event.Metrics.Cost-0.074) > 1e-9 {
						t.Fatalf("cache cost=%f want=.074", event.Metrics.Cost)
					}
				default:
					t.Fatal("missing usage")
				}
				if endpoint == "chat/completions" && mode != "stream_without_usage" && !strings.Contains(w.Body.String(), `"cache_write_tokens":5000`) {
					t.Fatalf("converted writes missing: %s", w.Body.String())
				}
			})
		}
	}
}

func TestCacheAuditSSEExactLimit(t *testing.T) {
	prefix := `data: {"padding":"`
	suffix := `","usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":9}}}`
	for _, extra := range []int{0, 1} {
		frame := prefix + strings.Repeat("x", maxUsageSSEFrame-len(prefix)-len(suffix)+extra) + suffix + "\n\ndata: [DONE]\n\n"
		state := &usageMetricsState{}
		observeSSEUsage(state, []byte(frame), true)
		if extra == 0 && (state.usageError != "" || state.metrics.InputTokens != 10 || state.metrics.CacheReadTokens != 9) {
			t.Fatalf("exact limit: metrics=%+v error=%s", state.metrics, state.usageError)
		}
		if extra == 1 && (state.usageError != "sse_frame_too_large" || state.metrics.Known) {
			t.Fatalf("over limit: metrics=%+v error=%s", state.metrics, state.usageError)
		}
	}
}

func TestCacheAuditDeliveredLargeSSEIsAccounted(t *testing.T) {
	a := testApp(t)
	state := &usageMetricsState{}
	r := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	r = r.WithContext(context.WithValue(r.Context(), gatewayUsageStateContextKey{}, state))
	payload := `data: {"type":"response.completed","response":{"id":"large","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"` + strings.Repeat("x", (1<<20)+256) + `"}]}],"usage":{"input_tokens":100000,"output_tokens":1000,"input_tokens_details":{"cached_tokens":90000}}}}` + "\n\n"
	w := httptest.NewRecorder()
	a.forwardInspectedBody(w, r, strings.NewReader(payload), 200, "text/event-stream")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"cached_tokens":90000`) || !state.metrics.Known || state.metrics.CacheReadTokens != 90000 || state.usageError != "" {
		t.Fatalf("status=%d bytes=%d metrics=%+v error=%s", w.Code, w.Body.Len(), state.metrics, state.usageError)
	}
}

func TestCacheAuditDeepSeekZeroMissAndConversionRoundTrip(t *testing.T) {
	for _, wire := range []string{
		`{"usage":{"prompt_cache_hit_tokens":90,"prompt_cache_miss_tokens":0,"completion_tokens":7}}`,
		`{"usage":{"prompt_tokens":100,"prompt_cache_hit_tokens":90,"prompt_cache_miss_tokens":10,"completion_tokens":7,"prompt_tokens_details":{"cache_write_tokens":5}}}`,
	} {
		value, err := gatewayinfra.DecodeProtocolJSON([]byte(wire))
		if err != nil {
			t.Fatal(err)
		}
		metric := extractUsage(value)
		var reply gatewayinfra.RelayReply
		reply.ObserveUsage(value, "openai_chat")
		output := responsesChatOutput{root: make(map[string]any)}
		output.completed(reply)
		converted := extractUsage(output.root)
		if !reply.HasUsage || metric.InputTokens != converted.InputTokens || metric.CacheReadTokens != converted.CacheReadTokens || metric.CacheWriteTokens != converted.CacheWriteTokens || metric.TotalTokens != converted.TotalTokens {
			t.Fatalf("wire=%s billing=%+v converted=%+v", wire, metric, converted)
		}
	}
}
