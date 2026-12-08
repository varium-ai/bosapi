package infrastructure

import "testing"

func TestCacheAuditDeepSeekReplyMatchesAccounting(t *testing.T) {
	root, err := DecodeProtocolJSON([]byte(`{"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_cache_hit_tokens":90,"prompt_cache_miss_tokens":10}}`))
	if err != nil {
		t.Fatal(err)
	}
	var reply RelayReply
	reply.ObserveUsage(root, "openai_chat")
	usage := reply.ChatUsage()
	if !reply.HasUsage || reply.CacheRead != 90 || reply.Input != 10 || usage["prompt_tokens"] != int64(100) {
		t.Fatalf("reply=%+v usage=%+v", reply, usage)
	}
	for _, wire := range []string{
		`{"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_cache_hit_tokens":101}}`,
		`{"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_cache_hit_tokens":-1}}`,
		`{"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":90,"cache_write_tokens":11}}}`,
	} {
		root, _ := DecodeProtocolJSON([]byte(wire))
		if ValidateChatRelayUsage(root) == nil {
			t.Fatalf("malformed cache usage accepted: %s", wire)
		}
	}
}

func TestCacheAuditAnthropicNestedWritesConvertOnce(t *testing.T) {
	for _, tc := range []struct {
		wire   string
		writes int64
	}{
		{`{"input_tokens":10,"cache_read_input_tokens":60,"cache_creation":{"ephemeral_5m_input_tokens":20,"ephemeral_1h_input_tokens":30}}`, 50},
		{`{"input_tokens":10,"cache_read_input_tokens":60,"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":20,"ephemeral_1h_input_tokens":30}}`, 20},
	} {
		root, _ := DecodeProtocolJSON([]byte(`{"usage":` + tc.wire + `}`))
		var reply RelayReply
		reply.ObserveUsage(root, "anthropic_messages")
		usage := reply.ChatUsage()
		if reply.CacheWrite != tc.writes || usage["prompt_tokens"] != int64(70)+tc.writes {
			t.Fatalf("reply=%+v usage=%+v", reply, usage)
		}
	}
}
