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

func TestCodexChatStrictToolsForwardAndLog(t *testing.T) {
	a, key := geminiTestApp(t)
	a.data.Providers[0] = provider{ID: 1, Type: "oauth", Platform: "openai", APIFormat: "openai_responses", Status: "active", AccessToken: "token", AccountID: "account", ExpiresAt: time.Now().Add(time.Hour), Models: []string{"actual"}, ModelMapping: map[string]string{"alias": "actual"}}
	sink := &diagnosticLogSink{}
	logging.SetSink(sink)
	t.Cleanup(func() { logging.SetSink(nil) })
	called := false
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		var root struct {
			Tools []struct {
				Strict *bool `json:"strict"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&root); err != nil {
			t.Fatal(err)
		}
		if len(root.Tools) != 1 || root.Tools[0].Strict == nil || !*root.Tools[0].Strict {
			t.Fatalf("strict tool was not forwarded upstream: %+v", root)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(byteFragmentReader{strings.NewReader(codexMetadataStream)})}, nil
	})}
	request := `{"model":"alias","messages":[{"role":"user","content":"Reply OK"}],"tools":[{"type":"function","function":{"name":"read","strict":true}}],"stream":false}`
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(request))
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	body := w.Body.String()
	if !called || w.Code != 200 || !strings.Contains(body, `"content":"OK"`) || strings.Contains(body, "unsupported_upstream_feature") {
		t.Fatalf("response: %d %s", w.Code, body)
	}
	advisory := false
	for _, record := range sink.records {
		if record.Event == "gateway.conversion.strict_tool_advisory" && strings.Contains(record.Message, "strict_tools=1") {
			advisory = true
		}
	}
	if !advisory {
		t.Fatalf("missing strict tool advisory: %+v", sink.records)
	}
}

func TestCodexChatStrictToolStillRejectedForCrossProtocol(t *testing.T) {
	a, key := crossTestApp(t, "anthropic_messages")
	request := `{"model":"alias","messages":[{"role":"user","content":"Reply OK"}],"tools":[{"type":"function","function":{"name":"read","strict":true}}],"stream":false}`
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(request))
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "strict schema enforcement cannot be guaranteed") {
		t.Fatalf("cross-protocol strict must stay rejected: %d %s", w.Code, w.Body.String())
	}
}
