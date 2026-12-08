package interfaces

import "strings"

// A complete SSE frame can still be only a prefix of the protocol response.
// Keep protocol completion separate from the presence of usage counters.
func observeSSECompletion(state *usageMetricsState, value map[string]any, eventType string) {
	if kind, _ := value["type"].(string); kind != "" {
		eventType = kind
	}
	switch {
	case strings.HasPrefix(eventType, "message_") || strings.HasPrefix(eventType, "content_block_"):
		state.streamProtocol = "anthropic"
		state.streamTerminal = state.streamTerminal || eventType == "message_stop"
	case strings.HasPrefix(eventType, "response."):
		state.streamProtocol = "responses"
		state.streamTerminal = state.streamTerminal || usageEventIsTerminal(eventType)
	case strings.HasPrefix(eventType, "image_generation.") || strings.HasPrefix(eventType, "image_edit."):
		state.streamProtocol = "images"
		state.streamTerminal = state.streamTerminal || strings.HasSuffix(eventType, ".completed")
	case eventType == "error":
		state.streamTerminal = true
	default:
		if _, ok := value["choices"].([]any); ok {
			state.streamProtocol = "chat"
		}
		if candidates, ok := value["candidates"].([]any); ok {
			state.streamProtocol = "gemini"
			for _, item := range candidates {
				candidate, _ := item.(map[string]any)
				if reason, _ := candidate["finishReason"].(string); reason != "" {
					state.streamTerminal = true
				}
			}
		}
		if feedback, ok := value["promptFeedback"].(map[string]any); ok {
			if reason, _ := feedback["blockReason"].(string); reason != "" {
				state.streamProtocol, state.streamTerminal = "gemini", true
			}
		}
		if response, ok := value["response"].(map[string]any); ok {
			observeSSECompletion(state, response, eventType)
		}
	}
}
