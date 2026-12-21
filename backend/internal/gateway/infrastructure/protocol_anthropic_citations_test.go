package infrastructure

import (
	"errors"
	"strings"
	"testing"
)

func TestMessagesConversionDropsAnthropicCitations(t *testing.T) {
	const citations = `[{"type":"web_search_result_location","cited_text":"PRIVATE_CITATION","url":"https://citation.example/"}]`
	raw := `{"model":"x","system":[{"type":"text","text":"system instructions","citations":` + citations + `}],"messages":[` +
		`{"role":"user","content":[{"type":"text","text":"lookup","citations":[]}]},` +
		`{"role":"assistant","content":[{"type":"tool_use","id":"call_1","name":"read","input":{}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":[{"type":"text","text":"tool result","citations":` + citations + `}]},{"type":"text","text":"previous answer","citations":` + citations + `}]},` +
		`{"role":"assistant","content":[{"type":"text","text":"assistant answer","citations":` + citations + `}]},` +
		`{"role":"user","content":[{"type":"text","text":"continue","citations":null}]}]}`
	q, err := ParseRelayRequest([]byte(raw), "messages", "openai_chat")
	if err != nil {
		t.Fatal(err)
	}
	payload, path, err := q.Upstream("openai_chat")
	if err != nil || path != "chat/completions" {
		t.Fatalf("upstream: %s %v", path, err)
	}
	if strings.Contains(string(payload), "citations") || strings.Contains(string(payload), "PRIVATE_CITATION") {
		t.Fatalf("citation metadata leaked upstream: %s", payload)
	}
	for _, text := range []string{"system instructions", "lookup", "tool result", "previous answer", "assistant answer", "continue"} {
		if !strings.Contains(string(payload), text) {
			t.Fatalf("text %q lost: %s", text, payload)
		}
	}
}

func TestMessagesConversionStillRejectsUnknownTextFieldWithCitations(t *testing.T) {
	raw := `{"model":"x","messages":[{"role":"user","content":[{"type":"text","text":"hello","citations":[],"future_field":true}]}]}`
	_, err := ParseRelayRequest([]byte(raw), "messages", "openai_chat")
	var failure *ConversionError
	if !errors.As(err, &failure) || failure.Field != "messages[0].content[0].future_field" {
		t.Fatalf("unknown text field accepted: %v", err)
	}
}
