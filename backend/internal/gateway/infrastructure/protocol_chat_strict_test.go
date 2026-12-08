package infrastructure

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestChatToolStrictForwardsWithChatTargets(t *testing.T) {
	for _, target := range []string{"openai_responses", "openai_chat", ""} {
		t.Run("target="+target, func(t *testing.T) {
			for _, strict := range []bool{true, false} {
				raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"read","strict":` + map[bool]string{true: "true", false: "false"}[strict] + `}}]}`
				q, err := ParseRelayRequest([]byte(raw), "chat", target)
				if err != nil {
					t.Fatal(err)
				}
				if len(q.Tools) != 1 || q.Tools[0].Strict == nil || *q.Tools[0].Strict != strict {
					t.Fatalf("strict flag was lost: target=%s tools=%+v", target, q.Tools)
				}
			}
		})
	}
}

func TestChatToolStrictStillRejectsNonRepresentableTargets(t *testing.T) {
	for _, target := range []string{"anthropic_messages", "gemini"} {
		for _, strict := range []string{"true", "false"} {
			raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"read","strict":` + strict + `}}]}`
			_, err := ParseRelayRequest([]byte(raw), "chat", target)
			var failure *ConversionError
			if strict == "true" {
				if !errors.As(err, &failure) || failure.Field != "tools[0].function.strict" {
					t.Fatalf("target=%s strict=%s error=%v want tools[0].function.strict", target, strict, err)
				}
				continue
			}
			// strict=false remains accepted by the historical conversion path.
			if err != nil {
				t.Fatalf("target=%s strict=false should stay accepted: %v", target, err)
			}
		}
	}
}

func TestChatToolStrictRejectsNonBooleanValue(t *testing.T) {
	for _, target := range []string{"openai_responses", "openai_chat"} {
		for _, value := range []string{`"true"`, "null", "1"} {
			raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"read","strict":` + value + `}}]}`
			_, err := ParseRelayRequest([]byte(raw), "chat", target)
			var failure *ConversionError
			if !errors.As(err, &failure) || failure.Field != "tools[0].function.strict" || !strings.Contains(err.Error(), "expected a boolean") {
				t.Fatalf("target=%s value=%s error=%v want expected-a-boolean", target, value, err)
			}
		}
	}
}

func TestCodexUpstreamForwardsToolStrict(t *testing.T) {
	for _, strict := range []bool{true, false} {
		raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"read","strict":` + map[bool]string{true: "true", false: "false"}[strict] + `}}]}`
		q, err := ParseRelayRequest([]byte(raw), "chat", "openai_responses")
		if err != nil {
			t.Fatal(err)
		}
		payload, err := q.CodexUpstream()
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(payload, &root); err != nil {
			t.Fatal(err)
		}
		tools := root["tools"].([]any)
		function := tools[0].(map[string]any)
		if function["strict"] != strict {
			t.Fatalf("strict=%v was not forwarded upstream: %s", strict, payload)
		}
	}
}

func TestCodexUpstreamOmitsUnsetToolStrict(t *testing.T) {
	raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"read"}}]}`
	q, err := ParseRelayRequest([]byte(raw), "chat", "openai_responses")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := q.CodexUpstream()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), `"strict"`) {
		t.Fatalf("unset strict must not appear upstream: %s", payload)
	}
}

func TestUpstreamRejectsToolStrictForNonChatTargets(t *testing.T) {
	strict := true
	q := RelayRequest{Tools: []RelayTool{{Name: "read", Strict: &strict}}}
	for _, target := range []string{"anthropic_messages", "gemini"} {
		_, _, err := q.Upstream(target)
		var failure *ConversionError
		if !errors.As(err, &failure) || failure.Field != "tools[0].strict" {
			t.Fatalf("target=%s error=%v want tools[0].strict", target, err)
		}
	}
}

func TestUpstreamChatTargetStillForwardsToolStrict(t *testing.T) {
	for _, strict := range []bool{true, false} {
		q := RelayRequest{
			Messages: []RelayMessage{{Role: "user", Blocks: []RelayBlock{{Type: "text", Text: "hi"}}}},
			Tools:    []RelayTool{{Name: "read", Strict: &strict}},
		}
		payload, _, err := q.Upstream("openai_chat")
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(payload, &root); err != nil {
			t.Fatal(err)
		}
		tools := root["tools"].([]any)
		function := tools[0].(map[string]any)["function"].(map[string]any)
		if function["strict"] != strict {
			t.Fatalf("chat upstream strict=%v was not forwarded: %s", strict, payload)
		}
	}
}
