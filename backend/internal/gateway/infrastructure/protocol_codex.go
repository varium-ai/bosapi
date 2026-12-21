package infrastructure

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// CodexUpstream renders the validated common Chat subset as Responses input.
// Unsupported controls are rejected rather than silently changing semantics.
// Temperature is accepted for Chat client compatibility but omitted because
// the Codex OAuth backend rejects it. Other unsupported values map to the
// closest served value instead: unsupported service tiers are dropped
// (CodexServesServiceTier), and reasoning effort none/minimal clamps to low
// (ClampReasoningEffort).
func (q RelayRequest) CodexUpstream() ([]byte, error) {
	keys := make([]string, 0, len(q.Controls))
	for key := range q.Controls {
		if key != "max_tokens" && key != "temperature" {
			keys = append(keys, key)
		}
	}
	if len(keys) > 0 {
		sort.Strings(keys)
		return nil, conversionError(keys[0], "Codex OAuth support for this control is not established")
	}
	input := []any{}
	instructions := ""
	if len(q.System) > 0 {
		role := q.SystemRole
		if role == "" {
			role = "developer"
		}
		if role == "system" {
			instructions = strings.Join(q.System, "\n\n")
		} else {
			input = append(input, map[string]any{"type": "message", "role": role, "content": strings.Join(q.System, "\n\n")})
		}
	}
	for i, message := range q.Messages {
		parts := []any{}
		flush := func() {
			if len(parts) > 0 {
				input = append(input, map[string]any{"type": "message", "role": message.Role, "content": parts})
				parts = []any{}
			}
		}
		for _, block := range message.Blocks {
			switch block.Type {
			case "text":
				kind := "input_text"
				if message.Role == "assistant" {
					kind = "output_text"
				}
				parts = append(parts, map[string]any{"type": kind, "text": block.Text})
			case "image":
				if message.Role != "user" {
					return nil, conversionError(fmt.Sprintf("messages[%d].content", i), "images require user role")
				}
				image := map[string]any{"type": "input_image", "image_url": relayImageURL(block)}
				if block.ImageDetail != "" {
					image["detail"] = block.ImageDetail
				}
				parts = append(parts, image)
			case "tool_use":
				flush()
				args, err := json.Marshal(block.Input)
				if err != nil {
					return nil, err
				}
				input = append(input, map[string]any{"type": "function_call", "call_id": block.ID, "name": block.Name, "arguments": string(args)})
			case "tool_result":
				flush()
				input = append(input, map[string]any{"type": "function_call_output", "call_id": block.ID, "output": block.Text})
			case "codex_reasoning":
				flush()
				input = append(input, block.Input)
			default:
				return nil, conversionError(fmt.Sprintf("messages[%d].content", i), "content cannot be represented by Codex")
			}
		}
		flush()
	}
	root := map[string]any{"model": q.Model, "input": input, "instructions": instructions, "stream": true, "store": false}
	// The Codex backend rejects tiers it cannot serve (flex/priority/scale/fast
	// return a 400); auto and default both mean the upstream default layer.
	if CodexServesServiceTier(q.ServiceTier) {
		root["service_tier"] = q.ServiceTier
	}
	if q.PromptCacheKey != "" {
		root["prompt_cache_key"] = q.PromptCacheKey
	}
	// Preserve encrypted reasoning for stateless tool/history continuation.
	root["include"] = []string{"reasoning.encrypted_content"}
	if q.CodexTextFormat != nil {
		root["text"] = map[string]any{"format": q.CodexTextFormat}
	}
	if limit, exists := q.Controls["max_tokens"]; exists {
		root["max_output_tokens"] = limit
	}
	if q.ReasoningEffort != "" {
		root["reasoning"] = map[string]any{"effort": ClampReasoningEffort(q.ReasoningEffort)}
	}
	if len(q.Tools) > 0 {
		tools := []any{}
		for _, tool := range q.Tools {
			if !relayFunctionName(tool.Name, "openai_responses") {
				return nil, conversionError("tools.name", "invalid function name")
			}
			function := map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": tool.Schema}
			if tool.Strict != nil {
				function["strict"] = *tool.Strict
			}
			tools = append(tools, function)
		}
		root["tools"] = tools
	}
	if len(q.Tools) > 0 || q.Choice != "auto" {
		choice := any(q.Choice)
		if q.Choice == "any" {
			choice = "required"
		}
		if q.Choice == "tool" {
			choice = map[string]any{"type": "function", "name": q.ChoiceName}
		}
		root["tool_choice"] = choice
		if q.DisableParallel {
			root["parallel_tool_calls"] = false
		}
	}
	return json.Marshal(root)
}

// CodexServesServiceTier reports whether the OAuth backend serves the tier
// directly; the rest return a 400 and are dropped by CodexUpstream.
func CodexServesServiceTier(tier string) bool {
	return tier == "auto" || tier == "default"
}

// ClampReasoningEffort maps a caller-requested reasoning effort to a value the
// Codex backend serves. It rejects 'none' and 'minimal' with a 400, and both
// mean "as little reasoning as possible", so they clamp to its lowest level.
func ClampReasoningEffort(effort string) string {
	if effort == "none" || effort == "minimal" {
		return "low"
	}
	return effort
}

// ClampResponsesReasoning clamps a native Responses payload's reasoning effort
// the same way converted Codex requests are clamped, preserving unknown fields
// verbatim. It reports whether the effort was rewritten.
func ClampResponsesReasoning(request map[string]json.RawMessage) bool {
	raw, exists := request["reasoning"]
	if !exists || len(raw) == 0 {
		return false
	}
	var reasoning map[string]json.RawMessage
	if json.Unmarshal(raw, &reasoning) != nil {
		return false
	}
	var effort string
	if json.Unmarshal(reasoning["effort"], &effort) != nil {
		return false
	}
	clamped := ClampReasoningEffort(effort)
	if effort == clamped {
		return false
	}
	reasoning["effort"] = json.RawMessage(`"` + clamped + `"`)
	updated, err := json.Marshal(reasoning)
	if err != nil {
		return false
	}
	request["reasoning"] = updated
	return true
}
