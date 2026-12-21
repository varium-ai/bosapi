package interfaces

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMessagesToChatDropsHistoricalCitations(t *testing.T) {
	a, key := crossTestApp(t, "openai_chat")
	called := false
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer provider-key" {
			t.Fatalf("upstream request: %s %v", r.URL, r.Header)
		}
		if strings.Contains(string(raw), "citations") || strings.Contains(string(raw), "PRIVATE_CITATION") {
			t.Fatalf("citation metadata leaked upstream: %s", raw)
		}
		for _, text := range []string{"previous answer", "continue"} {
			if !strings.Contains(string(raw), text) {
				t.Fatalf("text %q lost: %s", text, raw)
			}
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"id":"chat_1","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`)),
		}, nil
	})}
	body := `{"model":"alias","max_tokens":64,"messages":[` +
		`{"role":"user","content":[{"type":"text","text":"earlier question","citations":[]}]},` +
		`{"role":"assistant","content":[{"type":"text","text":"previous answer","citations":[{"type":"web_search_result_location","cited_text":"PRIVATE_CITATION","url":"https://citation.example/"}]}]},` +
		`{"role":"user","content":[{"type":"text","text":"continue","citations":null}]}]}`
	r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if !called || w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "hello") {
		t.Fatalf("response: called=%t status=%d body=%s", called, w.Code, w.Body.String())
	}
	select {
	case event := <-a.usageQueue:
		if event.Status != http.StatusOK || event.Metrics.TotalTokens != 15 {
			t.Fatalf("usage event: %+v", event)
		}
	default:
		t.Fatal("missing usage event")
	}
}
