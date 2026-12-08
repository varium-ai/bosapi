package infrastructure

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexChatReasoningEffort(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`"none"`, "low"}, {`"minimal"`, "low"}, {`"low"`, "low"}, {`"medium"`, "medium"}, {`"high"`, "high"}, {`"xhigh"`, "xhigh"}, {`"max"`, "max"}, {`null`, ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			raw := `{"model":"x","messages":[{"role":"user","content":"test"}],"reasoning_effort":` + tc.input + `}`
			q, err := ParseRelayRequest([]byte(raw), "chat", "openai_responses")
			if err != nil {
				t.Fatal(err)
			}
			result, err := q.CodexUpstream()
			if err != nil {
				t.Fatal(err)
			}
			var body map[string]any
			if err = json.Unmarshal(result, &body); err != nil {
				t.Fatal(err)
			}
			if _, exists := body["reasoning_effort"]; exists {
				t.Fatal("Chat field leaked")
			}
			if tc.want == "" {
				if _, exists := body["reasoning"]; exists {
					t.Fatalf("unexpected reasoning: %s", result)
				}
				return
			}
			reasoning, ok := body["reasoning"].(map[string]any)
			if !ok || reasoning["effort"] != tc.want {
				t.Fatalf("wrong mapping: %s", result)
			}
		})
	}
	for _, value := range []string{`{}`, `12`, `""`, `"extreme"`} {
		raw := `{"model":"x","messages":[{"role":"user","content":"test"}],"reasoning_effort":` + value + `}`
		if _, err := ParseRelayRequest([]byte(raw), "chat", "openai_responses"); err == nil || !strings.Contains(err.Error(), "reasoning_effort") {
			t.Fatalf("invalid value %s: %v", value, err)
		}
	}
	for _, target := range []string{"anthropic_messages", "gemini"} {
		raw := `{"model":"x","messages":[{"role":"user","content":"test"}],"reasoning_effort":"high"}`
		if _, err := ParseRelayRequest([]byte(raw), "chat", target); err == nil || !strings.Contains(err.Error(), "reasoning_effort") {
			t.Fatalf("%s accepted unsupported effort: %v", target, err)
		}
	}
}

func TestClampResponsesReasoning(t *testing.T) {
	for _, tc := range []struct {
		name, effort, want string
		changed            bool
	}{
		{name: "none clamps", effort: "none", want: "low", changed: true},
		{name: "minimal clamps", effort: "minimal", want: "low", changed: true},
		{name: "low unchanged", effort: "low", want: "low"},
		{name: "high unchanged", effort: "high", want: "high"},
		{name: "xhigh unchanged", effort: "xhigh", want: "xhigh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":"` + tc.effort + `","extra":[1,2]}`)}
			if changed := ClampResponsesReasoning(request); changed != tc.changed {
				t.Fatalf("changed: %t", changed)
			}
			var reasoning map[string]json.RawMessage
			if err := json.Unmarshal(request["reasoning"], &reasoning); err != nil {
				t.Fatal(err)
			}
			var effort string
			if err := json.Unmarshal(reasoning["effort"], &effort); err != nil || effort != tc.want {
				t.Fatalf("wrong effort: %s", request["reasoning"])
			}
			var extra []any
			if err := json.Unmarshal(reasoning["extra"], &extra); err != nil {
				t.Fatalf("unknown field not preserved: %s", request["reasoning"])
			}
		})
	}
	t.Run("absent or malformed", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			request map[string]json.RawMessage
		}{
			{name: "absent reasoning", request: map[string]json.RawMessage{"model": json.RawMessage(`"x"`)}},
			{name: "empty reasoning", request: map[string]json.RawMessage{"reasoning": json.RawMessage(``)}},
			{name: "non-object reasoning", request: map[string]json.RawMessage{"reasoning": json.RawMessage(`[]`)}},
			{name: "non-string effort", request: map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":12}`)}},
			{name: "null effort", request: map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":null}`)}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if ClampResponsesReasoning(tc.request) {
					t.Fatalf("unexpected rewrite: %s", tc.request["reasoning"])
				}
			})
		}
	})
}
