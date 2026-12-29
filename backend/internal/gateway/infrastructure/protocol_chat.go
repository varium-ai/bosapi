package infrastructure

import (
	"encoding/json"
	"fmt"
	"strings"
)

func (q RelayRequest) validateChat() error {
	if _, exists := q.Controls["top_k"]; exists {
		return conversionError("top_k", "openai chat has no equivalent sampling control")
	}
	return q.validateToolHistory(false)
}

// validateToolHistory ensures executable tool results answer their assistant
// invocations. Anthropic can preserve assistant prefills and interleave text
// with tool blocks; OpenAI Chat requires stricter turn ordering.
func (q RelayRequest) validateToolHistory(anthropicCompatible bool) error {
	pending := map[string]bool{}
	for index, message := range q.Messages {
		if len(pending) > 0 && message.Role != "user" {
			return conversionError(fmt.Sprintf("messages[%d].role", index), "pending tool invocations require a user result turn")
		}
		for _, block := range message.Blocks {
			path := fmt.Sprintf("messages[%d].content", index)
			if block.Type == "tool_result" {
				if !pending[block.ID] {
					return conversionError(path, "tool results must immediately follow their assistant invocation")
				}
				delete(pending, block.ID)
				continue
			}
			if len(pending) > 0 && block.Type != "tool_use" && !anthropicCompatible {
				return conversionError(path, "all pending tool results must precede conversation content")
			}
			if block.Type == "tool_use" {
				pending[block.ID] = true
			}
		}
	}
	if len(pending) > 0 {
		return conversionError("messages", "historical tool invocations require matching results")
	}
	if len(q.Messages) == 0 || !anthropicCompatible && q.Messages[len(q.Messages)-1].Role == "assistant" {
		return conversionError("messages", "openai chat cannot preserve assistant prefill")
	}
	return nil
}

func (q RelayRequest) chatUpstream() ([]byte, string, error) {
	if err := q.validateChat(); err != nil {
		return nil, "", err
	}
	messages := []any{}
	if len(q.System) > 0 {
		messages = append(messages, map[string]any{"role": "system", "content": strings.Join(q.System, "\n\n")})
	}
	deferredImages := []any{}
	for _, message := range q.Messages {
		converted, err := chatMessagesWithDeferredImages(message, &deferredImages)
		if err != nil {
			return nil, "", err
		}
		messages = append(messages, converted...)
	}
	if len(deferredImages) > 0 {
		messages = append(messages, map[string]any{"role": "user", "content": deferredImages})
	}
	root := map[string]any{"model": q.Model, "messages": messages, "stream": q.Stream}
	for key, value := range q.Controls {
		root[key] = value
	}
	if q.OutputSchema != nil {
		root["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "response", "strict": true, "schema": q.OutputSchema,
			},
		}
	}
	if q.Stream {
		// Messages requires terminal usage even when the client did not request it.
		root["stream_options"] = map[string]any{"include_usage": true}
	}
	tools := []any{}
	for _, tool := range q.Tools {
		function := map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.Schema}
		if tool.Strict != nil {
			function["strict"] = *tool.Strict
		}
		tools = append(tools, map[string]any{"type": "function", "function": function})
	}
	if len(tools) > 0 {
		root["tools"] = tools
	}
	if len(tools) > 0 || q.Choice != "auto" {
		choice := any(q.Choice)
		switch q.Choice {
		case "any":
			choice = "required"
		case "tool":
			choice = map[string]any{"type": "function", "function": map[string]any{"name": q.ChoiceName}}
		}
		root["tool_choice"] = choice
		if q.DisableParallel {
			root["parallel_tool_calls"] = false
		}
	}
	payload, err := json.Marshal(root)
	return payload, "chat/completions", err
}

func chatMessages(message RelayMessage) ([]any, error) {
	deferredImages := []any{}
	result, err := chatMessagesWithDeferredImages(message, &deferredImages)
	if err != nil {
		return nil, err
	}
	if len(deferredImages) > 0 {
		result = append(result, map[string]any{"role": "user", "content": deferredImages})
	}
	return result, nil
}

func chatMessagesWithDeferredImages(message RelayMessage, deferredImages *[]any) ([]any, error) {
	result := []any{}
	builder := &chatHistoryBuilder{role: message.Role}
	flush := func() {
		if value := builder.flush(); value != nil {
			result = append(result, value)
		}
	}
	flushToolImages := func() {
		if len(*deferredImages) == 0 {
			return
		}
		result = append(result, map[string]any{"role": "user", "content": *deferredImages})
		*deferredImages = nil
	}
	for _, block := range message.Blocks {
		if block.Type == "tool_result" {
			flush()
			content := block.Text
			if block.IsError {
				content = "Tool error:\n" + content
			}
			hasImages := false
			for _, item := range block.ToolContent {
				if item.Type == "image" {
					hasImages = true
					break
				}
			}
			if hasImages {
				*deferredImages = append(*deferredImages, map[string]any{"type": "text", "text": "Images returned by tool " + block.Name + " (" + block.ID + "):"})
			}
			for _, item := range block.ToolContent {
				if item.Type != "image" {
					continue
				}
				*deferredImages = append(*deferredImages, chatImagePart(item))
			}
			if content == "" && hasImages {
				content = "Image output is attached in the following user message."
			}
			result = append(result, map[string]any{"role": "tool", "tool_call_id": block.ID, "content": content})
			continue
		}
		flushToolImages()
		if err := builder.append(block); err != nil {
			return nil, err
		}
	}
	flush()
	return result, nil
}

func (reply *RelayReply) observeChatUsage(value map[string]any) {
	usage, ok := value["usage"].(map[string]any)
	if !ok || ValidateChatRelayUsage(value) != nil {
		return
	}
	reply.HasUsage = true
	details, _ := usage["prompt_tokens_details"].(map[string]any)
	reply.CacheRead = relayInt(details["cached_tokens"])
	if hit := relayInt(usage["prompt_cache_hit_tokens"]); hit > reply.CacheRead {
		reply.CacheRead = hit
	}
	input := relayInt(usage["prompt_tokens"])
	if _, ok := usage["prompt_tokens"]; !ok {
		input = reply.CacheRead + relayInt(usage["prompt_cache_miss_tokens"])
	}
	if reply.CacheRead > input {
		reply.CacheRead = input
	}
	reply.CacheWrite = max(int64(0), relayInt(details["cache_write_tokens"]))
	if reply.CacheWrite > input-reply.CacheRead {
		reply.CacheWrite = input - reply.CacheRead
	}
	reply.Input = input - reply.CacheRead - reply.CacheWrite
	reply.Output = relayInt(usage["completion_tokens"])
	completionDetails, _ := usage["completion_tokens_details"].(map[string]any)
	reply.Thoughts = relayInt(completionDetails["reasoning_tokens"])
}

// ChatRelayStop rejects unknown reasons so an incomplete turn never becomes a success.
func ChatRelayStop(reason string, tools bool) (string, error) {
	switch reason {
	case "stop", "length", "content_filter":
		if tools {
			return "", conversionError("response.finish_reason", "tool invocations require tool_calls finish reason")
		}
		return reason, nil
	case "tool_calls":
		if tools {
			return reason, nil
		}
	}
	return "", conversionError("response.finish_reason", "unsupported or incomplete Chat finish reason")
}

// Responses can represent incomplete turns. Only a normalized tool_calls
// finish permits callers to validate and release the buffered invocations.
func ResponsesChatRelayStop(reason string, tools bool) (string, error) {
	if reason == "length" || reason == "content_filter" {
		return reason, nil
	}
	if reason == "stop" && tools {
		return "tool_calls", nil
	}
	return ChatRelayStop(reason, tools)
}

// ChatRelayMessage validates executable response fields before protocol rendering.
// Empty SDK metadata is harmless; executable legacy calls still require native Chat.
func ChatRelayMessage(message map[string]any) error {
	if err := fieldsOnly(message, "response.message.", "role", "content", "tool_calls", "refusal", "audio", "annotations", "function_call", "reasoning_content", "reasoning"); err != nil {
		return err
	}
	if role, exists := message["role"]; exists && role != "assistant" {
		return conversionError("response.message.role", "expected assistant role")
	}
	if message["function_call"] != nil {
		return conversionError("response.message.function_call", "legacy function calls require the native upstream protocol")
	}
	if _, err := ChatRelayReasoning(message); err != nil {
		return err
	}
	for _, name := range []string{"refusal", "audio", "annotations"} {
		value := message[name]
		if value == nil || value == "" {
			continue
		}
		if list, ok := value.([]any); ok && len(list) == 0 {
			continue
		}
		return conversionError("response.message."+name, "this capability requires the native upstream protocol")
	}
	return nil
}

// ValidateChatRelayUsage prevents malformed upstream counts from becoming billing
// totals. Missing usage is allowed until the final Messages response is rendered.
func ValidateChatRelayUsage(root map[string]any) error {
	value := root["usage"]
	if value == nil {
		return nil
	}
	usage, ok := value.(map[string]any)
	if !ok {
		return conversionError("response.usage", "expected usage metrics")
	}
	input := relayInt(usage["prompt_tokens"])
	_, hasPrompt := usage["prompt_tokens"]
	if !hasPrompt {
		for _, name := range []string{"prompt_cache_hit_tokens", "prompt_cache_miss_tokens"} {
			if err := validateChatTokenCount(usage[name], "response.usage."+name); err != nil {
				return err
			}
		}
		hit, miss := relayInt(usage["prompt_cache_hit_tokens"]), relayInt(usage["prompt_cache_miss_tokens"])
		if hit > (1<<63-1)-miss {
			return conversionError("response.usage", "input token count exceeds the supported range")
		}
		input = hit + miss
	}
	for _, name := range []string{"prompt_tokens", "completion_tokens"} {
		if name == "prompt_tokens" && !hasPrompt {
			continue
		}
		if err := validateChatTokenCount(usage[name], "response.usage."+name); err != nil {
			return err
		}
	}
	if input > (1<<63-1)-relayInt(usage["completion_tokens"]) {
		return conversionError("response.usage", "total token count exceeds the supported range")
	}
	if value := usage["prompt_tokens_details"]; value != nil {
		details, ok := value.(map[string]any)
		if !ok {
			return conversionError("response.usage.prompt_tokens_details", "expected token details")
		}
		if value, exists := details["cached_tokens"]; exists {
			if err := validateChatTokenCount(value, "response.usage.prompt_tokens_details.cached_tokens"); err != nil {
				return err
			}
			if relayInt(value) > input {
				return conversionError("response.usage.prompt_tokens_details.cached_tokens", "cached tokens exceed prompt tokens")
			}
		}
	}
	for _, field := range []string{"prompt_cache_hit_tokens", "prompt_cache_miss_tokens"} {
		if count, ok := usage[field]; ok {
			if err := validateChatTokenCount(count, "response.usage."+field); err != nil {
				return err
			}
		}
	}
	details, _ := usage["prompt_tokens_details"].(map[string]any)
	read := max(relayInt(details["cached_tokens"]), relayInt(usage["prompt_cache_hit_tokens"]))
	if read > input {
		return conversionError("response.usage", "cache reads exceed prompt tokens")
	}
	if count, ok := details["cache_write_tokens"]; ok {
		if err := validateChatTokenCount(count, "response.usage.prompt_tokens_details.cache_write_tokens"); err != nil {
			return err
		}
		if relayInt(count) > input-read {
			return conversionError("response.usage", "cache buckets exceed prompt tokens")
		}
	}
	if value := usage["completion_tokens_details"]; value != nil {
		details, ok := value.(map[string]any)
		if !ok {
			return conversionError("response.usage.completion_tokens_details", "expected token details")
		}
		if value, exists := details["reasoning_tokens"]; exists {
			if err := validateChatTokenCount(value, "response.usage.completion_tokens_details.reasoning_tokens"); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateChatTokenCount(value any, path string) error {
	number, ok := value.(json.Number)
	if !ok {
		return conversionError(path, "expected a non-negative integer token count")
	}
	count, err := number.Int64()
	if err != nil || count < 0 {
		return conversionError(path, "expected a non-negative integer token count")
	}
	return nil
}

func parseChatReply(raw []byte, id string, finish func(string, bool) (string, error)) (RelayReply, error) {
	reply := RelayReply{ID: id}
	root, err := DecodeProtocolJSON(raw)
	if err != nil {
		return reply, err
	}
	if root["error"] != nil {
		return reply, conversionError("response.error", "upstream returned an error")
	}
	if err := ValidateChatRelayUsage(root); err != nil {
		return reply, err
	}
	choices, ok := root["choices"].([]any)
	if !ok || len(choices) != 1 {
		return reply, conversionError("response.choices", "expected one Chat choice")
	}
	choice, ok := choices[0].(map[string]any)
	if !ok {
		return reply, conversionError("response.choices", "invalid Chat choice")
	}
	message, ok := choice["message"].(map[string]any)
	if !ok {
		return reply, conversionError("response.message", "expected an assistant message")
	}
	if err := ChatRelayMessage(message); err != nil {
		return reply, err
	}
	blocks, err := textBlocks(message["content"], "response.message.content", false, false)
	if err != nil {
		return reply, err
	}
	reply.Blocks, err = ChatRelayReasoning(message)
	if err != nil {
		return reply, err
	}
	reply.Blocks = append(reply.Blocks, blocks...)
	if value, ok := root["id"].(string); ok && value != "" {
		reply.ID = value
	}
	reply.ObserveUsage(root, "openai_chat")
	calls, err := chatToolCallList(message["tool_calls"])
	if err != nil {
		return reply, err
	}
	reason, _ := choice["finish_reason"].(string)
	reply.Stop, err = finish(reason, len(calls) > 0)
	if err != nil || reply.Stop != "tool_calls" {
		return reply, err
	}
	// A truncated call may end mid-argument. Only parse complete tool turns.
	tools, err := parseChatToolCalls(calls)
	if err != nil {
		return reply, err
	}
	reply.Blocks = append(reply.Blocks, tools...)
	return reply, nil
}

func ParseChatReplyForResponses(raw []byte, id string) (RelayReply, error) {
	return parseChatReply(raw, id, ResponsesChatRelayStop)
}

func chatToolCallList(value any) ([]any, error) {
	if value == nil {
		return nil, nil
	}
	calls, ok := value.([]any)
	if !ok || len(calls) > 128 {
		return nil, conversionError("response.tool_calls", "expected at most 128 function calls")
	}
	return calls, nil
}

// ChatRelayToolCalls shares invocation validation between JSON and assembled SSE
// calls so duplicate IDs or malformed arguments cannot bypass delivery checks.
func ChatRelayToolCalls(value any) ([]RelayBlock, error) {
	calls, err := chatToolCallList(value)
	if err != nil || calls == nil {
		return nil, err
	}
	return parseChatToolCalls(calls)
}

func parseChatToolCalls(calls []any) ([]RelayBlock, error) {
	blocks := make([]RelayBlock, 0, len(calls))
	seen := map[string]bool{}
	for _, value := range calls {
		block, err := parseChatCall(value)
		if err != nil {
			return nil, err
		}
		if seen[block.ID] {
			return nil, conversionError("response.tool_calls.id", "duplicate invocation ID")
		}
		seen[block.ID] = true
		blocks = append(blocks, block)
	}
	return blocks, nil
}

func parseChatCall(value any) (RelayBlock, error) {
	block := RelayBlock{Type: "tool_use"}
	call, ok := value.(map[string]any)
	if !ok || call["type"] != "function" {
		return block, conversionError("response.tool_calls", "expected a function call")
	}
	if err := fieldsOnly(call, "response.tool_calls.", "id", "type", "function"); err != nil {
		return block, err
	}
	function, ok := call["function"].(map[string]any)
	if !ok {
		return block, conversionError("response.tool_calls.function", "expected a function")
	}
	if err := fieldsOnly(function, "response.tool_calls.function.", "name", "arguments"); err != nil {
		return block, err
	}
	var err error
	block.ID, err = requiredString(call["id"], "response.tool_calls.id")
	if err != nil {
		return block, err
	}
	block.Name, _ = function["name"].(string)
	if !relayFunctionName(block.Name, "openai_chat") {
		return block, conversionError("response.tool_calls.function.name", "invalid function name")
	}
	args, ok := function["arguments"].(string)
	if !ok {
		return block, conversionError("response.tool_calls.function.arguments", "expected JSON object arguments")
	}
	block.Input, err = DecodeProtocolJSON([]byte(args))
	if err != nil {
		return block, conversionError("response.tool_calls.function.arguments", "expected JSON object arguments")
	}
	return block, nil
}
