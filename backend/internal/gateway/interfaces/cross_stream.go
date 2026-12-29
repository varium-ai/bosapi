package interfaces

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	gatewayinfra "bosapi/backend/internal/gateway/infrastructure"
	"bosapi/backend/internal/platform/errorcode"
)

type crossStreamBlock struct {
	kind                   string
	id, name               string
	tool                   int
	hasArguments           bool
	initialArguments       bool
	arguments              []byte
	thinking               gatewayinfra.RelayBlock
	thinkingText           strings.Builder
	thinkingSignature      strings.Builder
	textOffset, toolOffset int
}

type upstreamStreamFailure struct{ kind string }

func (failure *upstreamStreamFailure) Error() string {
	return "upstream emitted an SSE error event: " + failure.kind
}

func newUpstreamStreamFailure(root map[string]any) error {
	details, _ := root["error"].(map[string]any)
	kind, _ := details["type"].(string)
	switch kind {
	case "overloaded_error", "api_error", "rate_limit_error", "authentication_error", "permission_error", "invalid_request_error":
	default:
		kind = "unknown"
	}
	return &upstreamStreamFailure{kind: kind}
}

type crossStreamRenderer struct {
	source, model       string
	q                   gatewayinfra.RelayRequest
	reply               gatewayinfra.RelayReply
	writer              *toolBodyWriter
	responses           *responsesChatOutput
	started             bool
	nextBlock, nextTool int
	thinkingOpen        bool
	thinkingIndex       int
	thinkingField       string
	textOpen            bool
	textIndex           int
	textBytes           int
}

func (stream *crossStreamRenderer) emit(event string, value any) error {
	payload := sseJSON(event, value)
	if len(payload) > 8<<20 {
		return responseFieldError("stream", "converted event exceeds delivery limit")
	}
	if !stream.writer.write(payload) {
		if stream.writer.chatHistoryErr != nil {
			return stream.writer.chatHistoryErr
		}
		return io.ErrClosedPipe
	}
	return nil
}
func (stream *crossStreamRenderer) chat(delta map[string]any, finish any) error {
	// Text, reasoning, and tool deltas have different shapes in this protocol envelope.
	chunk := map[string]any{"id": stream.reply.ID, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": stream.model, "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	if stream.q.IncludeUsage && stream.q.ContinuousUsageStats && stream.reply.HasUsage {
		// Reuse the latest upstream snapshot rather than estimating token counts.
		chunk["usage"] = stream.reply.ChatUsage()
	}
	return stream.emit("", chunk)
}
func (stream *crossStreamRenderer) reasoning(text string) error {
	if text == "" {
		return nil
	}
	if stream.source == "gemini" {
		if !stream.q.IncludeThoughts {
			return nil
		}
		return stream.geminiChunk([]any{map[string]any{"text": text, "thought": true}}, "", false)
	}
	return stream.chat(map[string]any{"reasoning_content": text}, nil)
}
func (stream *crossStreamRenderer) geminiChunk(parts []any, finish string, usage bool) error {
	candidate := map[string]any{"index": 0, "content": map[string]any{"role": "model", "parts": parts}}
	if finish != "" {
		candidate["finishReason"] = finish
	}
	root := map[string]any{"candidates": []any{candidate}}
	if stream.reply.ID != "" {
		root["responseId"] = stream.reply.ID
	}
	if usage && stream.reply.HasUsage {
		input := stream.reply.Input + stream.reply.CacheRead + stream.reply.CacheWrite
		metrics := map[string]any{"promptTokenCount": input, "candidatesTokenCount": max(int64(0), stream.reply.Output-stream.reply.Thoughts), "totalTokenCount": input + stream.reply.Output}
		if stream.reply.CacheRead > 0 {
			metrics["cachedContentTokenCount"] = stream.reply.CacheRead
		}
		if stream.reply.Thoughts > 0 {
			metrics["thoughtsTokenCount"] = stream.reply.Thoughts
		}
		root["usageMetadata"] = metrics
	}
	return stream.emit("", root)
}
func (stream *crossStreamRenderer) start() error {
	if stream.started {
		return nil
	}
	stream.started = true
	if stream.source == "responses" {
		stream.responses = newResponsesChatOutput(stream.model)
		stream.responses.namespaces = stream.q.ResponsesNamespaces
		if err := stream.responsesEvent("response.created", map[string]any{"response": stream.responses.root}); err != nil {
			return err
		}
		return stream.responsesEvent("response.in_progress", map[string]any{"response": stream.responses.root})
	}
	if stream.source == "chat" {
		return stream.chat(map[string]any{"role": "assistant", "content": ""}, nil)
	}
	if stream.source == "gemini" {
		return nil
	}
	return stream.emit("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": stream.reply.ID, "type": "message", "role": "assistant", "model": stream.model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": stream.reply.MessagesUsage()}})
}
func (stream *crossStreamRenderer) text(text string) error {
	if text == "" {
		return nil
	}
	if stream.source == "responses" {
		return stream.responsesPart("message", text)
	}
	if err := stream.stopThinking(); err != nil {
		return err
	}
	if stream.source == "chat" {
		stream.textBytes += len(text)
		return stream.chat(map[string]any{"content": text}, nil)
	}
	if stream.source == "gemini" {
		return stream.geminiChunk([]any{map[string]any{"text": text}}, "", false)
	}
	if !stream.textOpen {
		stream.textOpen = true
		stream.textIndex = stream.nextBlock
		stream.nextBlock++
		if err := stream.emit("content_block_start", map[string]any{"type": "content_block_start", "index": stream.textIndex, "content_block": map[string]any{"type": "text", "text": ""}}); err != nil {
			return err
		}
	}
	return stream.emit("content_block_delta", map[string]any{"type": "content_block_delta", "index": stream.textIndex, "delta": map[string]any{"type": "text_delta", "text": text}})
}

func (stream *crossStreamRenderer) stopText() error {
	if !stream.textOpen {
		return nil
	}
	stream.textOpen = false
	return stream.emit("content_block_stop", map[string]any{"type": "content_block_stop", "index": stream.textIndex})
}

func (stream *crossStreamRenderer) toolStart(block gatewayinfra.RelayBlock) (int, error) {
	if err := stream.stopText(); err != nil {
		return 0, err
	}
	if err := stream.stopThinking(); err != nil {
		return 0, err
	}
	if stream.nextTool >= 128 {
		return 0, responseFieldError("tools", "too many tool invocations")
	}
	index := stream.nextTool
	stream.nextTool++
	if stream.source == "responses" {
		if err := stream.closeResponsesPart("completed"); err != nil {
			return 0, err
		}
		index, item := stream.responses.addItem("function_call", map[string]any{"call_id": block.ID, "name": block.Name, "arguments": ""})
		return index, stream.responsesEvent("response.output_item.added", map[string]any{"output_index": index, "item": item})
	}
	if stream.source == "chat" {
		return index, stream.chat(map[string]any{"tool_calls": []any{map[string]any{"index": index, "id": block.ID, "type": "function", "function": map[string]any{"name": block.Name, "arguments": ""}}}}, nil)
	}
	if stream.source == "gemini" {
		return index, stream.geminiChunk([]any{map[string]any{"functionCall": map[string]any{"id": block.ID, "name": block.Name, "args": block.Input}}}, "", false)
	}
	index = stream.nextBlock
	stream.nextBlock++
	return index, stream.emit("content_block_start", map[string]any{"type": "content_block_start", "index": index, "content_block": map[string]any{"type": "tool_use", "id": block.ID, "name": block.Name, "input": map[string]any{}}})
}
func (stream *crossStreamRenderer) toolArguments(index int, args string) error {
	if stream.source == "responses" {
		item := stream.responses.items[index]
		item["arguments"] = args
		return stream.responsesEvent("response.function_call_arguments.delta", map[string]any{"output_index": index, "item_id": item["id"], "delta": args})
	}
	if stream.source == "chat" {
		return stream.chat(map[string]any{"tool_calls": []any{map[string]any{"index": index, "function": map[string]any{"arguments": args}}}}, nil)
	}
	if stream.source == "gemini" {
		return nil
	}
	return stream.emit("content_block_delta", map[string]any{"type": "content_block_delta", "index": index, "delta": map[string]any{"type": "input_json_delta", "partial_json": args}})
}
func (stream *crossStreamRenderer) toolStop(index int) error {
	if stream.source == "responses" {
		item := stream.responses.items[index]
		fields := map[string]any{"output_index": index, "item_id": item["id"], "arguments": item["arguments"], "name": item["name"]}
		if item["namespace"] != nil {
			fields["namespace"] = item["namespace"]
		}
		if err := stream.responsesEvent("response.function_call_arguments.done", fields); err != nil {
			return err
		}
		item["status"] = "completed"
		return stream.responsesEvent("response.output_item.done", map[string]any{"output_index": index, "item": item})
	}
	if stream.source == "chat" || stream.source == "gemini" {
		return nil
	}
	return stream.emit("content_block_stop", map[string]any{"type": "content_block_stop", "index": index})
}
func (stream *crossStreamRenderer) finish() error {
	if (stream.source == "messages" || stream.q.IncludeUsage) && !stream.reply.HasUsage {
		return responseFieldError("usage", "upstream did not provide required usage metrics")
	}
	if err := stream.stopText(); err != nil {
		return err
	}
	if err := stream.stopThinking(); err != nil {
		return err
	}
	if err := stream.start(); err != nil {
		return err
	}
	if stream.source == "responses" {
		status := "completed"
		if stream.reply.Stop == "length" || stream.reply.Stop == "content_filter" {
			status = "incomplete"
		}
		if err := stream.closeResponsesPart(status); err != nil {
			return err
		}
		event := stream.responses.completed(stream.reply)
		return stream.responsesEvent(event, map[string]any{"response": stream.responses.root})
	}
	if stream.source == "messages" {
		if err := stream.emit("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stream.reply.MessagesStop(), "stop_sequence": nil}, "usage": stream.reply.MessagesUsage()}); err != nil {
			return err
		}
		return stream.emit("message_stop", map[string]any{"type": "message_stop"})
	}
	if stream.source == "gemini" {
		finishReason := "STOP"
		switch stream.reply.Stop {
		case "length":
			finishReason = "MAX_TOKENS"
		case "content_filter":
			finishReason = "SAFETY"
		case "stop", "tool_calls":
		default:
			return responseFieldError("finish_reason", "OpenAI Chat finish reason cannot be represented in Gemini")
		}
		return stream.geminiChunk([]any{}, finishReason, true)
	}
	if err := stream.chat(map[string]any{}, stream.reply.Stop); err != nil {
		return err
	}
	if stream.q.IncludeUsage && stream.reply.HasUsage {
		if err := stream.emit("", map[string]any{"id": stream.reply.ID, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": stream.model, "choices": []any{}, "usage": stream.reply.ChatUsage()}); err != nil {
			return err
		}
	}
	if !stream.writer.write([]byte("data: [DONE]\n\n")) {
		return io.ErrClosedPipe
	}
	return nil
}
func responseFieldError(field, reason string) error {
	return &gatewayinfra.ConversionError{Field: "response." + field, Reason: reason}
}

func (a *app) crossProtocolStream(w http.ResponseWriter, r *http.Request, body io.Reader, q gatewayinfra.RelayRequest, target, source, model, id string, save func([]byte) error) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	writer := &toolBodyWriter{app: a, request: r, writer: w, filter: a.toolDeliveryFilter(r), scanner: securityAuditScanner{app: a, request: r}, isSSE: true, inspectTools: true, saveChatHistory: save}
	upstreamUsage := &usageMetricsState{}
	// Billing is based solely on upstream metrics, never synthesized protocol
	// start events or an optional client-facing usage chunk.
	defer func() {
		// Run on every exit, including EOF, parser errors, and upstream errors.
		// Client-facing frames can omit usage or synthesize initial counters;
		// both counters and completeness must come from the upstream stream.
		finalizeSSEUsage(upstreamUsage)
		if state := usageState(r); state != nil {
			state.metrics = upstreamUsage.metrics
			state.usageError = upstreamUsage.usageError
		}
	}()
	renderer := &crossStreamRenderer{source: source, model: model, q: q, reply: gatewayinfra.RelayReply{ID: id}, writer: writer}
	chat := &chatStreamRelay{renderer: renderer, calls: map[int]*chatStreamCall{}}
	blocks := map[int]*crossStreamBlock{}
	closed := map[int]bool{}
	seenCalls := map[string]bool{}
	terminal, started := false, false
	argumentBytes := 0
	thinkingBytes := 0
	frameIndex := 0
	emitFailure := func(code errorcode.Code, err error) {
		if state := usageState(r); state != nil {
			state.streamFailure = code
		}
		// Do not flush held executable tool fragments on an incomplete/error turn.
		envelope := conversionEnvelope(source, code, err)
		event := ""
		if source == "messages" {
			event = "error"
		} else if source == "responses" {
			event = "error"
			detail := envelope["error"].(map[string]any)
			sequence := 0
			if renderer.responses != nil {
				sequence = renderer.responses.sequence
			}
			envelope = map[string]any{"type": "error", "code": code, "message": detail["message"], "param": detail["param"], "sequence_number": sequence}
		}
		if !writeToolChunks(w, [][]byte{sseJSON(event, envelope)}) {
			recordGatewayFailure(r, "response_write", errorcode.DeliveryInterrupted, "response.body", "downstream response write failed")
		}
	}
	failure := func(err error) {
		if writer.chatHistoryErr != nil {
			_, code, failure := chatHistoryWriteFailure(writer.chatHistoryErr)
			recordGatewayFailure(r, "response_write", code, failure.Field, failure.Reason)
			emitFailure(code, failure)
			return
		}
		if errors.Is(err, io.ErrClosedPipe) {
			recordGatewayFailure(r, "response_write", errorcode.DeliveryInterrupted, "response.body", "downstream response write failed")
			return
		}
		var upstreamFailure *upstreamStreamFailure
		if errors.As(err, &upstreamFailure) {
			recordGatewayFailure(r, "upstream_stream", errorcode.UpstreamError, "response.error", upstreamFailure.Error())
			emitFailure(errorcode.UpstreamError, responseFieldError("error", upstreamFailure.Error()))
			return
		}
		recordConversionFailure(r, errorcode.UnsupportedUpstreamFeature, err)
		emitFailure(errorcode.UnsupportedUpstreamFeature, err)
	}
	handle := func(payload []byte, event string) error {
		if (target == "openai_chat" || target == "") && string(payload) == "[DONE]" {
			upstreamUsage.streamTerminal = true
			if !chat.finished {
				return responseFieldError("stream", "missing Chat finish reason")
			}
			if err := renderer.finish(); err != nil {
				return err
			}
			terminal = true
			return nil
		}
		root, err := gatewayinfra.DecodeProtocolJSON(payload)
		if err != nil {
			return responseFieldError("stream", "invalid SSE JSON")
		}
		streamEvent := event
		if target == "openai_chat" || target == "" {
			streamEvent = "chat.chunk"
		} else if target == "gemini" {
			streamEvent = "gemini.chunk"
		}
		setGatewayStreamDiagnostic(r.Context(), frameIndex, streamEvent, root)
		if terminal {
			return responseFieldError("stream", "events after terminal message")
		}
		observeSSECompletion(upstreamUsage, root, event)
		if root["error"] != nil {
			return newUpstreamStreamFailure(root)
		}
		if target == "openai_chat" || target == "" {
			if err := gatewayinfra.ValidateChatRelayUsage(root); err != nil {
				return err
			}
		}
		renderer.reply.ObserveUsage(root, target)
		observeUsageValue(upstreamUsage, root, "cross_protocol_usage")
		if target == "openai_chat" || target == "" {
			if source == "responses" {
				observeResponsesChatFinish(r, root)
			}
			return chat.handle(root)
		}
		if target == "gemini" {
			parts, reason, err := gatewayinfra.GeminiRelayParts(root, fmt.Sprintf("%s_%d", id, frameIndex))
			if renderer.reply.Stop != "" && len(parts) > 0 {
				return responseFieldError("stream", "content after finish reason")
			}
			if err != nil {
				return err
			}
			if !renderer.started {
				if responseID, ok := root["responseId"].(string); ok && responseID != "" {
					renderer.reply.ID = responseID
				}
			}
			if err := renderer.start(); err != nil {
				return err
			}
			for _, block := range parts {
				if block.Type == "text" {
					if err := renderer.text(block.Text); err != nil {
						return err
					}
					continue
				}
				if seenCalls[block.ID] {
					return responseFieldError("functionCall.id", "duplicate/partial tool invocations cannot be preserved")
				}
				seenCalls[block.ID] = true
				args, _ := json.Marshal(block.Input)
				argumentBytes += len(args)
				if argumentBytes > 8<<20 {
					return responseFieldError("functionCall.args", "tool arguments exceed conversion limit")
				}
				index, err := renderer.toolStart(block)
				if err != nil {
					return err
				}
				if err := renderer.toolArguments(index, string(args)); err != nil {
					return err
				}
				if err := renderer.toolStop(index); err != nil {
					return err
				}
			}
			if reason != "" {
				renderer.reply.Stop, err = geminiStop(reason, len(seenCalls) > 0)
				return err
			}
			return nil
		}
		kind, _ := root["type"].(string)
		if kind == "" {
			kind = event
		}
		switch kind {
		case "ping":
			if source == "messages" {
				return renderer.emit("ping", map[string]any{"type": "ping"})
			}
			if !writeToolChunks(w, [][]byte{[]byte(": ping\n\n")}) {
				return io.ErrClosedPipe
			}
			return nil
		case "message_start":
			if started {
				return responseFieldError("message_start", "duplicate start")
			}
			started = true
			message, ok := root["message"].(map[string]any)
			if !ok {
				return responseFieldError("message_start", "missing message")
			}
			content, ok := message["content"].([]any)
			if !ok || len(content) > 0 {
				return responseFieldError("message_start.content", "expected empty streamed content")
			}
			if messageID, ok := message["id"].(string); ok && messageID != "" {
				renderer.reply.ID = messageID
			}
			return renderer.start()
		case "message_delta":
			delta, _ := root["delta"].(map[string]any)
			if reason, ok := delta["stop_reason"].(string); ok && reason != "" {
				renderer.reply.Stop, err = anthropicStop(reason)
				return err
			}
			return nil
		case "message_stop":
			if !started || len(blocks) > 0 || renderer.reply.Stop == "" {
				return responseFieldError("message_stop", "incomplete message or tool block")
			}
			terminal = true
			return renderer.finish()
		case "error":
			return newUpstreamStreamFailure(root)
		case "content_block_start", "content_block_delta", "content_block_stop":
			if !started {
				return responseFieldError("stream", "content before message_start")
			}
			value, ok := root["index"].(json.Number)
			if !ok {
				return responseFieldError("index", "invalid block index")
			}
			number, err := value.Int64()
			if err != nil || number < 0 || number > 1024 {
				return responseFieldError("index", "invalid block index")
			}
			index := int(number)
			if kind == "content_block_start" {
				for _, open := range blocks {
					if open.kind == "thinking" || open.kind == "redacted_thinking" {
						return responseFieldError("content_block", "thinking block must finish before the next block")
					}
				}
				if blocks[index] != nil || closed[index] {
					return responseFieldError("index", "duplicate block index")
				}
				block, ok := root["content_block"].(map[string]any)
				if !ok {
					return responseFieldError("content_block", "missing block")
				}
				if err := gatewayinfra.ValidateAnthropicRelayBlockMetadata(block, "response.content_block."); err != nil {
					return err
				}
				typeName, _ := block["type"].(string)
				entry := &crossStreamBlock{kind: typeName}
				blocks[index] = entry
				switch typeName {
				case "thinking", "redacted_thinking":
					entry.thinking = gatewayinfra.RelayBlock{Type: typeName, ReasoningField: "reasoning_content"}
					entry.textOffset, entry.toolOffset = renderer.textBytes, renderer.nextTool
					text, _ := block["thinking"].(string)
					signature, _ := block["signature"].(string)
					entry.thinking.Data, _ = block["data"].(string)
					thinkingBytes += len(text) + len(signature) + len(entry.thinking.Data)
					if thinkingBytes > 8<<20 {
						return responseFieldError("thinking", "thinking history exceeds conversion limit")
					}
					entry.thinkingText.WriteString(text)
					entry.thinkingSignature.WriteString(signature)
					if text != "" {
						return renderer.reasoning(text)
					}
					return nil
				case "text":
					text, ok := block["text"].(string)
					if !ok {
						return responseFieldError("content_block.text", "expected text")
					}
					return renderer.text(text)
				case "tool_use":
					name, _ := block["name"].(string)
					callID, _ := block["id"].(string)
					input, ok := block["input"].(map[string]any)
					if name == "" || callID == "" || !ok || seenCalls[callID] {
						return responseFieldError("content_block", "invalid invocation")
					}
					seenCalls[callID] = true
					entry.id, entry.name = callID, name
					if source != "gemini" {
						entry.tool, err = renderer.toolStart(gatewayinfra.RelayBlock{ID: callID, Name: name})
						if err != nil {
							return err
						}
					}
					if len(input) > 0 {
						args, _ := json.Marshal(input)
						entry.hasArguments = true
						entry.initialArguments = true
						entry.arguments = args
						argumentBytes += len(args)
						if argumentBytes > 8<<20 {
							return responseFieldError("tool_use.input", "tool arguments exceed conversion limit")
						}
						if source != "gemini" {
							return renderer.toolArguments(entry.tool, string(args))
						}
						return nil
					}
					return nil
				default:
					return responseFieldError("content_block.type", "media and server tools cannot be preserved")
				}
			}
			entry := blocks[index]
			if entry == nil {
				return responseFieldError("index", "delta/stop without a start")
			}
			if kind == "content_block_stop" {
				delete(blocks, index)
				closed[index] = true
				if entry.kind == "thinking" || entry.kind == "redacted_thinking" {
					entry.thinking.Text = entry.thinkingText.String()
					entry.thinking.Signature = entry.thinkingSignature.String()
					if _, err := gatewayinfra.ParseAnthropicThinking(entry.thinking.AnthropicThinking(), "response.content_block."); err != nil {
						return err
					}
					if source == "gemini" {
						return nil // Gemini has no field for Anthropic signatures or redacted blocks.
					}
					return renderer.chat(map[string]any{"anthropic_thinking": []any{entry.thinking.ChatThinking(entry.textOffset, entry.toolOffset)}}, nil)
				}
				if entry.kind == "tool_use" {
					arguments := map[string]any{}
					if entry.hasArguments {
						parsed, err := gatewayinfra.DecodeProtocolJSON(entry.arguments)
						if err != nil {
							return responseFieldError("tool_use.input", "incomplete or invalid JSON tool arguments")
						}
						arguments = parsed
					}
					if source == "gemini" {
						toolIndex, err := renderer.toolStart(gatewayinfra.RelayBlock{ID: entry.id, Name: entry.name, Input: arguments})
						if err != nil {
							return err
						}
						return renderer.toolStop(toolIndex)
					}
					if !entry.hasArguments {
						if err := renderer.toolArguments(entry.tool, "{}"); err != nil {
							return err
						}
					}
					return renderer.toolStop(entry.tool)
				}
				return nil
			}
			delta, ok := root["delta"].(map[string]any)
			if !ok {
				return responseFieldError("delta", "missing delta")
			}
			if err := gatewayinfra.ValidateAnthropicRelayDeltaFields(delta, "response.delta."); err != nil {
				return err
			}
			if entry.kind == "thinking" {
				field, _ := delta["type"].(string)
				switch field {
				case "thinking_delta":
					text, ok := delta["thinking"].(string)
					if !ok || entry.thinkingSignature.Len() > 0 {
						return responseFieldError("delta.thinking", "expected thinking text before its signature")
					}
					thinkingBytes += len(text)
					if thinkingBytes > 8<<20 {
						return responseFieldError("thinking", "thinking history exceeds conversion limit")
					}
					entry.thinkingText.WriteString(text)
					return renderer.reasoning(text)
				case "signature_delta":
					signature, ok := delta["signature"].(string)
					if !ok {
						return responseFieldError("delta.signature", "expected a signature string")
					}
					thinkingBytes += len(signature)
					if thinkingBytes > 8<<20 {
						return responseFieldError("thinking", "thinking history exceeds conversion limit")
					}
					entry.thinkingSignature.WriteString(signature)
					return nil
				}
			}
			if entry.kind == "text" && delta["type"] == "text_delta" {
				text, ok := delta["text"].(string)
				if !ok {
					return responseFieldError("delta.text", "expected text")
				}
				return renderer.text(text)
			}
			if entry.kind == "tool_use" && delta["type"] == "input_json_delta" {
				if entry.initialArguments {
					return responseFieldError("delta.partial_json", "argument deltas cannot follow complete initial input")
				}
				args, ok := delta["partial_json"].(string)
				if !ok {
					return responseFieldError("delta.partial_json", "expected text")
				}
				entry.hasArguments = true
				argumentBytes += len(args)
				if argumentBytes > 8<<20 {
					return responseFieldError("tool_use.input", "tool arguments exceed conversion limit")
				}
				entry.arguments = append(entry.arguments, args...)
				if source != "gemini" {
					return renderer.toolArguments(entry.tool, args)
				}
				return nil
			}
			return responseFieldError("delta.type", "unsupported content delta")
		default:
			return responseFieldError("type", "unsupported upstream event")
		}
	}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	data := []string{}
	event := ""
	size := 0
	dispatch := func() error {
		if len(data) == 0 {
			size = 0
			event = ""
			return nil
		}
		frameIndex++
		setGatewayStreamDiagnostic(r.Context(), frameIndex, event, nil)
		payload := []byte(strings.Join(data, "\n"))
		data = nil
		size = 0
		err := handle(payload, event)
		event = ""
		return err
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := dispatch(); err != nil {
				failure(err)
				return
			}
			if terminal {
				writer.finish(io.EOF)
				return
			}
			continue
		}
		size += len(line)
		if size > 1<<20 {
			setGatewayStreamDiagnostic(r.Context(), frameIndex+1, event, nil)
			failure(responseFieldError("stream", "SSE frame exceeds limit"))
			return
		}
		if strings.HasPrefix(line, ":") {
			if !writeToolChunks(w, [][]byte{[]byte(line + "\n\n")}) {
				recordGatewayFailure(r, "response_write", errorcode.DeliveryInterrupted, "response.body", "downstream response write failed")
				return
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		setGatewayStreamDiagnostic(r.Context(), frameIndex+1, "read", nil)
		if errors.Is(err, bufio.ErrTooLong) {
			failure(responseFieldError("stream", "SSE frame exceeds limit"))
			return
		}
		code := recordResponseReadFailure(r, "response.stream", err)
		emitFailure(code, responseFieldError("stream", "upstream stream interrupted"))
		return
	}
	if err := dispatch(); err != nil {
		failure(err)
		return
	}
	if target == "gemini" {
		if renderer.reply.Stop == "" {
			failure(responseFieldError("stream", "missing finish reason"))
			return
		}
		if err := renderer.finish(); err != nil {
			failure(err)
			return
		}
	} else if !terminal {
		failure(responseFieldError("stream", "missing terminal event"))
		return
	}
	writer.finish(io.EOF)
}
func anthropicStop(reason string) (string, error) {
	switch reason {
	case "end_turn", "stop_sequence":
		return "stop", nil
	case "max_tokens":
		return "length", nil
	case "tool_use":
		return "tool_calls", nil
	case "refusal":
		return "content_filter", nil
	}
	return "", responseFieldError("stop_reason", "unsupported finish reason")
}
func geminiStop(reason string, tools bool) (string, error) {
	switch reason {
	case "STOP":
		if tools {
			return "tool_calls", nil
		}
		return "stop", nil
	case "MAX_TOKENS":
		return "length", nil
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return "content_filter", nil
	}
	return "", responseFieldError("finishReason", "unsupported finish reason")
}
