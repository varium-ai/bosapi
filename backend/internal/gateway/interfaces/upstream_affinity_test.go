package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUpstreamAffinityProtocolSources(t *testing.T) {
	for _, test := range []struct{ name, header, body, want string }{
		{"claude code", "X-Claude-Code-Session-Id", `{}`, "session:conversation"},
		{"opencode", "X-OpenCode-Session", `{}`, "session:conversation"},
		{"affinity", "X-Session-Affinity", `{}`, "session:conversation"},
		{"codebuddy", "X-Conversation-ID", `{}`, "session:conversation"},
		{"session dash", "Session-Id", `{}`, "session:conversation"},
		{"x session", "X-Session-Id", `{}`, "session:conversation"},
		{"conversation dash", "Conversation-Id", `{}`, "session:conversation"},
		{"metadata", "", `{"metadata":{"session_id":"conversation"}}`, "session:conversation"},
		{"bos metadata", "", `{"metadata":{"bos_conversation_id":"conversation"}}`, "session:conversation"},
		{"legacy claude", "", `{"metadata":{"user_id":"user_device_session_conversation"}}`, "session:conversation"},
		{"json claude", "", `{"metadata":{"user_id":"{\"session_id\":\"conversation\"}"}}`, "session:conversation"},
		{"invalid identity", "", `{"metadata":{"user_id":"{\"session_id\":\"bad\\nvalue\"}"}}`, ""},
		{"system only", "", `{"messages":[{"role":"system","content":"shared"}]}`, ""},
		{"assistant only", "", `{"messages":[{"role":"assistant","content":"shared"}]}`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := affinityTestRequest(apiKey{ID: 1, OrgID: 1})
			if test.header != "" {
				r.Header.Set(test.header, "conversation")
			}
			if got := upstreamAffinitySource(r, []byte(test.body)); got != test.want {
				t.Fatalf("source=%q want=%q", got, test.want)
			}
		})
	}
	for _, body := range []string{
		`{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"systemInstruction":{"parts":[{"text":"sys"}]}}`,
		`{"contents":[{"parts":[{"text":"hello"}]}],"systemInstruction":{"parts":[{"text":"sys"}]}}`,
		`{"contents":[{"parts":[{"text":"hello"}]}],"systemInstruction":{"parts":[{"text":"sys"}]}}`,
		`{"input":"hello","instructions":"sys"}`,
		`{"input":[{"role":"user","content":"hello"}],"instructions":"sys"}`,
		`{"messages":[{"role":"user","content":"hello"}],"system":"sys"}`,
	} {
		r := affinityTestRequest(apiKey{ID: 1, OrgID: 1})
		first := upstreamAffinitySource(r, []byte(body))
		if !strings.HasPrefix(first, "digest:") {
			t.Fatalf("missing digest: %s", body)
		}
		if other := upstreamAffinitySource(r, []byte(strings.ReplaceAll(body, "sys", "other"))); other == first {
			t.Fatal("system instruction not included")
		}
		if strings.Contains(body, "contents") {
			next := strings.Replace(body, `]}],"systemInstruction"`, `]},{"role":"model","parts":[{"text":"answer"}]},{"role":"user","parts":[{"text":"next"}]}],"systemInstruction"`, 1)
			if got := upstreamAffinitySource(r, []byte(next)); got != first {
				t.Fatalf("Gemini continuation changed: %s", next)
			}
		}
	}
}

func TestUpstreamAffinityNativeAndConvertedRoutes(t *testing.T) {
	for _, test := range []struct{ name, format, path, body, response string }{
		{"claude native", "anthropic_messages", "/v1/messages", crossMessagesRequest, crossClaudeResponse},
		{"chat to claude", "anthropic_messages", "/v1/chat/completions", crossChatRequest, crossClaudeResponse},
		{"gemini native", "gemini", "/v1beta/models/alias:generateContent", `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`, crossGeminiResponse},
		{"chat to gemini", "gemini", "/v1/chat/completions", crossChatRequest, crossGeminiResponse},
		{"claude to gemini", "gemini", "/v1/messages", crossMessagesRequest, crossGeminiResponse},
		{"responses", "openai_responses", "/v1/responses", `{"model":"alias","input":"hello"}`, `{"id":"resp_1","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, key := crossTestApp(t, test.format)
			calls := 0
			a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				if strings.Contains(string(raw), "Reply OK.") {
					if r.Header.Get("session_id") != "" {
						t.Error("probe inherited client identity")
					}
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(test.response))}, nil
				}
				calls++
				if source, _ := r.Context().Value(upstreamAffinityRequestKey{}).(string); source != "session:conversation" {
					t.Errorf("original source lost: %q", source)
				}
				id := r.Header.Get("session_id")
				if !codexUUIDPattern.MatchString(id) || r.Header.Get("X-Session-ID") != id {
					t.Errorf("missing session on %s: %v", r.URL, r.Header)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(test.response))}, nil
			})}
			r := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
			r.Header.Set("Authorization", "Bearer "+key)
			r.Header.Set("X-Claude-Code-Session-Id", "conversation")
			w := httptest.NewRecorder()
			a.routes().ServeHTTP(w, r)
			if w.Code != 200 || calls != 1 {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, calls, w.Body.String())
			}
		})
	}
}

func TestUpstreamAffinityPreservesNativeSessionAndIsolation(t *testing.T) {
	r := affinityTestRequest(apiKey{ID: 1, OrgID: 1})
	ctx := context.WithValue(r.Context(), upstreamAffinityRequestKey{}, "session:test")
	headers := http.Header{"Session_id": {"native-codex"}, "X-Codex-Turn-State": {"native-state"}}
	applyUpstreamAffinity(ctx, headers, provider{ID: 1, Type: "oauth"})
	if headers.Get("session_id") != "native-codex" || headers.Get("X-Session-ID") != "native-codex" || headers.Get("X-Codex-Turn-State") != "native-state" {
		t.Fatalf("native session overwritten: %v", headers)
	}
	headers.Set("X-Session-ID", "existing")
	applyUpstreamAffinity(ctx, headers, provider{ID: 1})
	if headers.Get("X-Session-ID") != "existing" {
		t.Fatal("existing header overwritten")
	}
	for _, test := range []struct {
		ctx context.Context
		p   provider
	}{
		{context.Background(), provider{ID: 1}}, {ctx, provider{}},
	} {
		h := make(http.Header)
		applyUpstreamAffinity(test.ctx, h, test.p)
		if len(h) != 0 {
			t.Fatalf("unexpected headers: %v", h)
		}
	}
}

type affinityErrorReader struct{}

func (affinityErrorReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }

func TestUpstreamAffinityMiddlewareReadFailureAndWebSocket(t *testing.T) {
	a := &app{}
	router := gin.New()
	router.Use(a.gatewayUpstreamAffinityMiddleware())
	router.POST("/messages", func(c *gin.Context) { t.Error("invalid body reached handler") })
	r := httptest.NewRequest("POST", "/messages", affinityErrorReader{})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatalf("status=%d", w.Code)
	}
	r = httptest.NewRequest("GET", "/v1/responses", nil)
	r.Header.Set("Upgrade", "websocket")
	if !upstreamAffinityEndpoint(r) {
		t.Fatal("websocket not covered")
	}
	r.Header.Del("Upgrade")
	if upstreamAffinityEndpoint(r) {
		t.Fatal("ordinary GET covered")
	}
	if got := upstreamAffinityDigestChain([]byte(`{"contents":[{"role":"model","parts":[]}]}`)); got != nil {
		t.Fatal("model-only content accepted as conversation")
	}
	if got := upstreamAffinityDigestChain([]byte(`{`)); got != nil {
		t.Fatal("malformed digest accepted")
	}
}

func TestUpstreamAffinityNativeProtocolFields(t *testing.T) {
	r := affinityTestRequest(apiKey{ID: 7, OrgID: 9})
	ctx := context.WithValue(r.Context(), upstreamAffinityRequestKey{}, "session:conversation")
	p := provider{ID: 1, Type: "oauth", Platform: "antigravity"}
	payload := []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"generationConfig":{"maxOutputTokens":96},"opaque":9007199254740993}`)
	first, err := antigravityAffinityPayload(ctx, p, "models/claude-sonnet-4-5:generateContent", payload)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, wrapped, err := geminiSubscriptionRequest(provider{Platform: p.Platform, ProjectID: "project"}, "models/actual:generateContent", first)
	if err != nil || endpoint == "" {
		t.Fatalf("envelope: %s %v", endpoint, err)
	}
	var envelope struct {
		Request struct {
			SessionID string      `json:"sessionId"`
			Opaque    json.Number `json:"opaque"`
		} `json:"request"`
	}
	if err := json.Unmarshal(wrapped, &envelope); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(envelope.Request.SessionID, "-") || envelope.Request.Opaque.String() != "9007199254740993" {
		t.Fatalf("native payload: %s", wrapped)
	}
	again, err := antigravityAffinityPayload(ctx, p, "models/claude-sonnet-4-5:generateContent", payload)
	if err != nil || string(again) != string(first) {
		t.Fatalf("unstable payload: %v", err)
	}
	p.ID = 2
	other, err := antigravityAffinityPayload(ctx, p, "models/claude-sonnet-4-5:generateContent", payload)
	if err != nil || string(other) == string(first) {
		t.Fatalf("account isolation failed: %v", err)
	}
	for _, test := range []struct {
		p   provider
		ctx context.Context
	}{
		{provider{ID: 1, Platform: "gemini", Type: "oauth"}, ctx},
		{provider{ID: 1, Platform: "antigravity", Type: "api_key"}, ctx},
		{p, context.Background()},
	} {
		got, err := antigravityAffinityPayload(test.ctx, test.p, "models/claude-sonnet-4-5:generateContent", payload)
		if err != nil || string(got) != string(payload) {
			t.Fatalf("unexpected native field: %s %v", got, err)
		}
	}
	for _, path := range []string{"models/gemini-3.1-pro:generateContent", "invalid"} {
		got, err := antigravityAffinityPayload(ctx, p, path, payload)
		if err != nil || string(got) != string(payload) {
			t.Fatalf("private sessionId leaked to %s: %v", path, err)
		}
	}
	for _, invalid := range []string{`{`, `null`} {
		if _, err := antigravityAffinityPayload(ctx, p, "models/claude-sonnet-4-5:generateContent", []byte(invalid)); err == nil {
			t.Fatal("invalid payload accepted")
		}
	}
	for _, test := range []struct{ body, want string }{
		{`{"metadata":{"user_id":"user_device_session_native-session"}}`, "native-session"},
		{`{"metadata":{"user_id":"{\"session_id\":\"masked-session\"}"}}`, "masked-session"},
		{`{}`, "mapped-session"},
		{`{"metadata":{"user_id":"{\"session_id\":\"bad\\nvalue\"}"}}`, "mapped-session"},
		{`{`, ""},
	} {
		headers := make(http.Header)
		headers.Set("session_id", "mapped-session")
		applyClaudeAffinityHeader(headers, provider{APIFormat: "anthropic_messages"}, []byte(test.body))
		if got := headers.Get("X-Claude-Code-Session-Id"); got != test.want {
			t.Fatalf("Claude header=%q want=%q", got, test.want)
		}
	}
	headers := make(http.Header)
	applyClaudeAffinityHeader(headers, provider{}, payload)
	if len(headers) != 0 {
		t.Fatal("unexpected Claude headers")
	}
}
