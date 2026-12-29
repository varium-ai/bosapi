package interfaces

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newReasoningEffortApp(t *testing.T) (*app, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	a := testApp(t)
	a.database = db
	return a, mock
}

func expectReasoningEffortCapabilities(mock sqlmock.Sqlmock, capabilities string) {
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models` WHERE account_id = \\? AND model_name = \\? AND status = \\?").
		WithArgs(uint64(1), "test-model", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).AddRow(capabilities))
}

func TestResponsesChatReasoningEffortUsesMappedModel(t *testing.T) {
	const capabilities = `{"reasoning_efforts":["low","high","xhigh","max"],"default_reasoning_effort":"high"}`
	for _, tc := range []struct {
		name, effort, capabilities, want string
	}{
		{"unsupported", "medium", capabilities, "high"},
		{"supported", "xhigh", capabilities, "xhigh"},
		{"channel mapping first", "minimal", capabilities, "low"},
		{"unsupported after mapping", "ultra", capabilities, "high"},
		{"no default", "medium", `{"reasoning_efforts":["low","high"]}`, "medium"},
		{"unconfigured model", "medium", `{}`, "medium"},
		{"invalid default", "medium", `{"reasoning_efforts":["low"],"default_reasoning_effort":"high"}`, "medium"},
		{"malformed list", "ultra", `{"reasoning_efforts":"high","default_reasoning_effort":"high"}`, "medium"},
		{"unknown level", "medium", `{"reasoning_efforts":["high","bad"],"default_reasoning_effort":"high"}`, "medium"},
		{"missing effort", "", capabilities, ""},
	} {
		for _, path := range []string{"responses", "chat/completions"} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				a, mock := newReasoningEffortApp(t)
				p := provider{
					ID: 1, APIFormat: "openai_chat", BaseURL: "https://upstream.example/v1",
					ModelMapping: map[string]string{"alias": "test-model"},
					Capabilities: map[string]any{"reasoning_effort_mappings": map[string]any{"minimal": "low", "ultra": "medium"}},
				}
				var upstream map[string]any
				a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if err := json.NewDecoder(r.Body).Decode(&upstream); err != nil {
						t.Fatal(err)
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(crossOpenAIResponse))}, nil
				})}
				body := map[string]any{"model": "alias"}
				if path == "responses" {
					body["input"] = "hello"
				} else {
					body["messages"] = []any{map[string]any{"role": "user", "content": "hello"}}
				}
				if tc.effort != "" {
					expectReasoningEffortCapabilities(mock, tc.capabilities)
					if path == "responses" {
						body["reasoning"] = map[string]any{"effort": tc.effort}
					} else {
						body["reasoning_effort"] = tc.effort
					}
				}
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				r := httptest.NewRequest(http.MethodPost, "/v1/"+path, bytes.NewReader(raw))
				w := httptest.NewRecorder()
				a.apiKeyGateway(w, r, p, path)
				if w.Code != http.StatusOK || upstream["model"] != "test-model" {
					t.Fatalf("status=%d upstream=%v", w.Code, upstream)
				}
				got, present := upstream["reasoning_effort"]
				if tc.want == "" && present || tc.want != "" && got != tc.want {
					t.Fatalf("upstream=%v want effort=%q", upstream, tc.want)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestCodexChatReasoningEffortUsesModelDefault(t *testing.T) {
	a, mock := newReasoningEffortApp(t)
	expectReasoningEffortCapabilities(mock, `{"reasoning_efforts":["low","high"],"default_reasoning_effort":"high"}`)
	p := provider{
		ID: 1, Type: "oauth", Platform: "openai", APIFormat: "openai_responses",
		AccessToken: "token", AccountID: "account", ModelMapping: map[string]string{"alias": "test-model"},
	}
	var upstream struct {
		Model     string `json:"model"`
		Reasoning struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&upstream); err != nil {
			t.Fatal(err)
		}
		stream := `data: {"type":"response.completed","response":{"id":"id","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":2,"output_tokens":1}}}` + "\n\n"
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
	})}
	body := `{"model":"alias","reasoning_effort":"medium","messages":[{"role":"user","content":"hello"}]}`
	r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	a.codexChat(w, r, p)
	if w.Code != http.StatusOK || upstream.Model != "test-model" || upstream.Reasoning.Effort != "high" {
		t.Fatalf("status=%d upstream=%+v", w.Code, upstream)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
