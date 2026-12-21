package infrastructure

import (
	"errors"
	"testing"
)

func TestCodexChatTemperatureDropped(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
	}{
		{name: "omitted"},
		{name: "zero", field: `,"temperature":0`},
		{name: "fractional", field: `,"temperature":0.5`},
		{name: "maximum", field: `,"temperature":2`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"model":"x","messages":[{"role":"user","content":"hi"}]` + tc.field + `}`)
			q, err := ParseRelayRequest(raw, "chat", "openai_responses")
			if err != nil {
				t.Fatal(err)
			}
			upstreamRaw, err := q.CodexUpstream()
			if err != nil {
				t.Fatal(err)
			}
			upstream, err := DecodeProtocolJSON(upstreamRaw)
			if err != nil {
				t.Fatal(err)
			}
			if _, exists := upstream["temperature"]; exists {
				t.Fatalf("temperature was forwarded to Codex: %s", upstreamRaw)
			}
		})
	}
}

func TestCodexChatTemperatureRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"-0.1", "2.1", `"0.5"`, "null", `{}`} {
		raw := `{"model":"x","messages":[{"role":"user","content":"hi"}],"temperature":` + value + `}`
		_, err := ParseRelayRequest([]byte(raw), "chat", "openai_responses")
		var failure *ConversionError
		if !errors.As(err, &failure) || failure.Field != "temperature" {
			t.Fatalf("temperature=%s accepted: %v", value, err)
		}
	}
}
