package interfaces

import "strings"

// A complete SSE frame can still be only a prefix of the protocol response.
// Stream termination and final usage are independent: an error can terminate
// a response before its initial counters have been replaced by final usage.
func observeSSECompletion(state *usageMetricsState, value map[string]any, eventType string) {
	if kind, _ := value["type"].(string); kind != "" {
		eventType = kind
	}
	switch {
	case strings.HasPrefix(eventType, "message_") || strings.HasPrefix(eventType, "content_block_"):
		state.streamProtocol = "anthropic"
		state.streamTerminal = state.streamTerminal || eventType == "message_stop"
		usage, _ := value["usage"].(map[string]any)
		delta, _ := value["delta"].(map[string]any)
		reason, _ := delta["stop_reason"].(string)
		if _, output := usage["output_tokens"]; output && (eventType == "message_stop" || eventType == "message_delta" && reason != "") {
			state.streamUsageFinal = true
		}
	case strings.HasPrefix(eventType, "response."):
		state.streamProtocol = "responses"
		state.streamTerminal = state.streamTerminal || usageEventIsTerminal(eventType)
		state.streamUsageFinal = state.streamUsageFinal || usageEventIsTerminal(eventType) && extractUsage(value).Known
	case strings.HasPrefix(eventType, "image_generation.") || strings.HasPrefix(eventType, "image_edit."):
		state.streamProtocol = "images"
		state.streamTerminal = state.streamTerminal || strings.HasSuffix(eventType, ".completed")
		state.streamUsageFinal = state.streamUsageFinal || state.streamTerminal && extractUsage(value).Known
	case eventType == "error":
		state.streamTerminal = true
	default:
		choices, chat := value["choices"].([]any)
		if chat {
			state.streamProtocol = "chat"
		}
		chatFinished := true
		for _, item := range choices {
			choice, _ := item.(map[string]any)
			if reason, _ := choice["finish_reason"].(string); reason == "" {
				chatFinished = false
			}
		}
		_, chatUsage := value["usage"].(map[string]any)
		if chatUsage && chatFinished && extractUsage(value).Known && (chat || state.streamProtocol == "" || state.streamProtocol == "chat") {
			state.streamUsageFinal = true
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
		if state.streamProtocol == "gemini" && state.streamTerminal && extractUsage(value).Known {
			state.streamUsageFinal = true
		}
		if response, ok := value["response"].(map[string]any); ok {
			observeSSECompletion(state, response, eventType)
		}
	}
}

func finalizeSSEUsage(state *usageMetricsState) {
	if state.usageError != "" {
		return
	}
	if !state.streamTerminal {
		state.usageError = "missing_terminal_event"
	} else if !state.streamUsageFinal {
		state.usageError = "missing_final_usage"
	}
}
