package interfaces

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func affinityTestRequest(key apiKey) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	return r.WithContext(context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, key))
}

func TestChatAffinityIsolationAndContinuation(t *testing.T) {
	key := apiKey{ID: 149, OrgID: 10}
	p := provider{ID: 1, Type: "api_key", APIFormat: "openai_chat"}
	first := []byte(`{"model":"zai-org/GLM-5.2-FP8","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}]}`)
	next := []byte(`{"model":"zai-org/GLM-5.2-FP8","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"user","content":"next"}]}`)
	baseline := affinityHeadersForTest(affinityTestRequest(key), p, "/chat/completions", first).Get("session_id")
	if !codexUUIDPattern.MatchString(baseline) {
		t.Fatalf("expected opaque UUID, got %q", baseline)
	}
	for _, test := range []struct {
		name    string
		key     apiKey
		account int
		payload []byte
		same    bool
	}{
		{"continued history", key, 1, next, true},
		{"different key", apiKey{ID: 150, OrgID: 10}, 1, first, false},
		{"different organization", apiKey{ID: 149, OrgID: 11}, 1, first, false},
		{"different account", key, 2, first, false},
		{"different first message", key, 1, []byte(strings.ReplaceAll(string(first), "hello", "other")), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			account := p
			account.ID = test.account
			headers := affinityHeadersForTest(affinityTestRequest(test.key), account, "/chat/completions", test.payload)
			id := headers.Get("session_id")
			if id == "" || (id == baseline) != test.same || headers.Get("X-Session-ID") != id {
				t.Fatalf("unexpected affinity headers: %v", headers)
			}
		})
	}
}

func TestChatAffinityExplicitSourcesAndBoundaries(t *testing.T) {
	p := provider{ID: 1, Type: "api_key", APIFormat: "openai_chat", ModelMapping: map[string]string{"alias": "deepseek-ai/DeepSeek-V4.1-Flash"}}
	for _, test := range []struct {
		name, header, value, body, path string
		allowed                         bool
	}{
		{"session header", "session_id", "private-session", `{"model":"alias"}`, "/chat/completions", true},
		{"conversation header", "conversation_id", "private-conversation", `{"model":"GLM-5.3"}`, "/chat/completions", true},
		{"bos header", "X-BOS-Conversation-ID", "conv_explicit_conversation", `{"model":"DeepSeek-V4.1"}`, "/chat/completions", true},
		{"cache key", "", "", `{"model":"alias","prompt_cache_key":"private-cache"}`, "/chat/completions", true},
		{"empty source", "", "", `{"model":"alias"}`, "/chat/completions", false},
		{"invalid header", "session_id", "bad\r\nvalue", `{"model":"alias"}`, "/chat/completions", false},
		{"oversized header", "session_id", strings.Repeat("a", 513), `{"model":"alias"}`, "/chat/completions", false},
		{"invalid cache type", "session_id", "session", `{"model":"alias","prompt_cache_key":42}`, "/chat/completions", false},
		{"malformed json", "session_id", "session", `{`, "/chat/completions", false},
		{"other model", "session_id", "session", `{"model":"gpt-6.3"}`, "/chat/completions", true},
		{"other endpoint", "session_id", "session", `{"model":"alias"}`, "/embeddings", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := affinityTestRequest(apiKey{ID: 149, OrgID: 10})
			r.Header.Set(test.header, test.value)
			headers := affinityHeadersForTest(r, p, test.path, []byte(test.body))
			if (headers.Get("session_id") != "") != test.allowed {
				t.Fatalf("unexpected affinity headers: %v", headers)
			}
		})
	}
	for _, test := range []struct {
		name, kind, format, method string
		key                        apiKey
	}{
		{"get", "api_key", "openai_chat", http.MethodGet, apiKey{ID: 149, OrgID: 10}},
		{"missing tenant", "api_key", "openai_chat", http.MethodPost, apiKey{ID: 149}},
		{"missing key", "api_key", "openai_chat", http.MethodPost, apiKey{OrgID: 10}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := affinityTestRequest(test.key)
			r.Method = test.method
			r.Header.Set("session_id", "session")
			account := p
			account.Type, account.APIFormat = test.kind, test.format
			if headers := affinityHeadersForTest(r, account, "/chat/completions", []byte(`{"model":"alias"}`)); len(headers) != 0 {
				t.Fatalf("unexpected affinity outside intended scope: %v", headers)
			}
		})
	}
}

func TestChatAffinityExplicitSessionOverridesHistory(t *testing.T) {
	p := provider{ID: 1, Type: "api_key", APIFormat: "openai_chat"}
	r := affinityTestRequest(apiKey{ID: 149, OrgID: 10})
	r.Header.Set("session_id", "conversation-a")
	r.Header.Set("conversation_id", "lower-priority")
	first := []byte(`{"model":"GLM-5.3","prompt_cache_key":"cache-a","messages":[{"role":"user","content":"hello"}]}`)
	second := []byte(`{"model":"GLM-5.3","prompt_cache_key":"cache-b","messages":[{"role":"user","content":"trimmed history"}]}`)
	baseline := affinityHeadersForTest(r, p, "/chat/completions", first).Get("session_id")
	r.Header.Set("conversation_id", "different-lower-priority")
	if got := affinityHeadersForTest(r, p, "/chat/completions", second).Get("session_id"); got != baseline {
		t.Fatalf("explicit session changed with history/cache: %q vs %q", baseline, got)
	}
	r.Header.Set("session_id", "conversation-b")
	if got := affinityHeadersForTest(r, p, "/chat/completions", first).Get("session_id"); got == baseline {
		t.Fatal("independent explicit sessions shared an identifier")
	}
}

func TestChatAffinityHeadersReachUpstreamWithoutChangingControls(t *testing.T) {
	for _, model := range []string{"zai-org/GLM-5.2-FP8", "zai-org/GLM-5.3", "deepseek-ai/DeepSeek-V4.1-Flash", "gpt-6.3", "custom-model"} {
		t.Run(model, func(t *testing.T) {
			a, key := crossTestApp(t, "openai_chat")
			var session string
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				id := r.Header.Get("session_id")
				if !codexUUIDPattern.MatchString(id) || r.Header.Get("X-Session-ID") != id || (session != "" && session != id) {
					t.Errorf("unstable upstream session: %q then %q", session, id)
				}
				session = id
				if r.Header.Get("Authorization") != "Bearer provider-key" || r.Header.Get("X-Codex-Turn-State") != "" {
					t.Error("unexpected upstream credentials or Codex state")
				}
				var body struct {
					Model     string `json:"model"`
					MaxTokens int    `json:"max_tokens"`
					Template  struct {
						EnableThinking *bool `json:"enable_thinking"`
					} `json:"chat_template_kwargs"`
					Stream         bool   `json:"stream"`
					PromptCacheKey string `json:"prompt_cache_key"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Model != "actual" || body.MaxTokens != 96 || body.Template.EnableThinking == nil || *body.Template.EnableThinking || body.PromptCacheKey != "" {
					t.Errorf("request controls changed: %+v", body)
				}
				if body.Stream {
					w.Header().Set("Content-Type", "text/event-stream")
					if _, err := io.WriteString(w, chatTestStream()); err != nil {
						t.Error(err)
					}
				} else {
					w.Header().Set("Content-Type", "application/json")
					if _, err := io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`); err != nil {
						t.Error(err)
					}
				}
			}))
			defer upstream.Close()
			a.client = upstream.Client()
			a.data.Providers[0].BaseURL = upstream.URL
			a.data.Providers[0].Models = []string{"actual"}
			a.data.Providers[0].ModelMapping = map[string]string{model: "actual"}
			for _, streaming := range []string{"false", "true"} {
				body := `{"model":"` + model + `","max_tokens":96,"chat_template_kwargs":{"enable_thinking":false},"stream":` + streaming + `,"messages":[{"role":"user","content":"hello"}]}`
				r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+key)
				r.Header.Set("X-Codex-Turn-State", "untrusted-state")
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				if w.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
			}
			if calls != 2 {
				t.Fatalf("upstream calls=%d", calls)
			}
		})
	}
}

func affinityHeadersForTest(r *http.Request, p provider, path string, payload []byte) http.Header {
	r.URL.Path = path
	headers := make(http.Header)
	if !upstreamAffinityEndpoint(r) {
		return headers
	}
	ctx := context.WithValue(r.Context(), upstreamAffinityRequestKey{}, upstreamAffinitySource(r, payload))
	applyUpstreamAffinity(ctx, headers, p)
	return headers
}
