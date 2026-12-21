package interfaces

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCodexResponsesDropsTemperatureBeforeUpstream(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		t.Run(map[bool]string{false: "json", true: "stream"}[streaming], func(t *testing.T) {
			a, key := geminiTestApp(t)
			a.data.Providers[0] = provider{
				ID: 1, Type: "oauth", Platform: "openai", APIFormat: "openai_responses", Status: "active",
				AccessToken: "token", AccountID: "account", ExpiresAt: time.Now().Add(time.Hour),
				Models: []string{"actual"}, ModelMapping: map[string]string{"alias": "actual"},
			}
			called := false
			a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				called = true
				var upstream map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&upstream); err != nil {
					t.Fatalf("upstream body: %v", err)
				}
				if _, exists := upstream["temperature"]; exists {
					return &http.Response{
						StatusCode: http.StatusBadRequest,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"Unsupported parameter: temperature"}}`)),
					}, nil
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(codexMetadataStream))}, nil
			})}
			request := `{"model":"alias","input":"hi","temperature":0.5,"stream":` + map[bool]string{false: "false", true: "true"}[streaming] + `}`
			r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(request))
			r.Header.Set("Authorization", "Bearer "+key)
			w := httptest.NewRecorder()
			a.routes().ServeHTTP(w, r)
			body := w.Body.String()
			if !called || w.Code != 200 || !strings.Contains(body, "OK") {
				t.Fatalf("response: %d %s", w.Code, body)
			}
		})
	}
}
