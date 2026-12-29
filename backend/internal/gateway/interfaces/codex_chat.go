package interfaces

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	gatewayinfra "bosapi/backend/internal/gateway/infrastructure"
	"bosapi/backend/internal/platform/errorcode"
	"bosapi/backend/internal/platform/logging"
)

func (a *app) codexChat(w http.ResponseWriter, r *http.Request, p provider) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, requestBodyLimit(r)))
	if err != nil {
		crossFailure(w, r, "chat", 400, errorcode.InvalidRequest, &gatewayinfra.ConversionError{Field: "body", Reason: "request body could not be read within the request limit"})
		return
	}
	q, err := gatewayinfra.ParseRelayRequest(raw, "chat", "openai_responses")
	if err != nil {
		crossFailure(w, r, "chat", 400, errorcode.UnsupportedConversion, err)
		return
	}
	if strictTools := countStrictTools(q.Tools); strictTools > 0 {
		logging.Printf(r.Context(), "WARN", "gateway.conversion.strict_tool_advisory", "provider_id=%d source_protocol=chat target_protocol=openai_responses strict_tools=%d strict_enforced=upstream", p.ID, strictTools)
	}
	public := q.Model
	if model := requestModel(r); model != "" && model != public {
		crossFailure(w, r, "chat", 400, errorcode.UnsupportedConversion, &gatewayinfra.ConversionError{Field: "model", Reason: "body model must match the authorized request model"})
		return
	}
	if mapped := p.ModelMapping[q.Model]; mapped != "" {
		q.Model = mapped
	}
	q.ReasoningEffort = a.resolveModelReasoningEffort(r.Context(), p, q.Model, q.ReasoningEffort)
	if tier := q.ServiceTier; tier != "" && !gatewayinfra.CodexServesServiceTier(tier) {
		logging.Printf(r.Context(), "WARN", "gateway.conversion.service_tier_dropped", "provider_id=%d source_protocol=chat target_protocol=openai_responses param=service_tier requested_tier=%s action=dropped", p.ID, tier)
	}
	if effort := q.ReasoningEffort; effort != "" {
		if clamped := gatewayinfra.ClampReasoningEffort(effort); clamped != effort {
			logging.Printf(r.Context(), "WARN", "gateway.conversion.reasoning_effort_clamped", "provider_id=%d source_protocol=chat target_protocol=openai_responses param=reasoning_effort requested_effort=%s mapped_effort=%s", p.ID, effort, clamped)
		}
	}
	var digestPrefix string
	if q.PromptCacheKey == "" && sanitizeCodexHeaderValue(r.Header.Get("session_id"), 512) == "" && sanitizeCodexHeaderValue(r.Header.Get("conversation_id"), 512) == "" {
		digestPrefix = buildCodexDigestPrefix(raw)
	}
	extraHeaders := make(http.Header)
	sessionSource := a.prepareCodexUpstreamHeaders(r.Context(), extraHeaders, r, p, q.PromptCacheKey, digestPrefix)
	if q.PromptCacheKey == "" && sessionSource != "" {
		q.PromptCacheKey = codexMappedSessionID(p, requestAPIKeyFromContext(r), sessionSource)
	}
	payload, err := q.CodexUpstream()
	if err != nil {
		crossFailure(w, r, "chat", 400, errorcode.UnsupportedConversion, err)
		return
	}
	// The OAuth backend always streams, even for a non-streaming caller. Bound
	// response headers rather than cancelling a healthy long-running SSE turn.
	client := *a.client
	timeout := client.Timeout
	if timeout > 0 {
		client.Timeout = 0
	}
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(context.Canceled)
	var timer *time.Timer
	var expired chan struct{}
	if timeout > 0 {
		expired = make(chan struct{})
		timer = time.AfterFunc(timeout, func() { cancel(context.DeadlineExceeded); close(expired) })
	}
	res, err := a.upstreamRequestWithHeaders(ctx, p, "/responses", payload, extraHeaders, &client)
	if timer != nil && !timer.Stop() {
		<-expired
		if res != nil {
			res.Body.Close()
		}
		err = context.DeadlineExceeded
	}
	if err != nil {
		fail(w, upstreamErrorStatus(r.Context(), err), upstreamErrorCode(r.Context(), err))
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		writeUpstreamLimitError(w, res, time.Now())
		return
	}
	if res.StatusCode != 200 {
		fail(w, upstreamStatus(res.StatusCode), upstreamCode(res.StatusCode))
		return
	}
	a.captureCodexTurnState(r.Context(), w, r, p, res, sessionSource, false)
	body, err := codexChatStream(res)
	if err != nil {
		crossFailure(w, r, "chat", 502, errorcode.UnsupportedUpstreamFeature, err)
		return
	}
	if state := usageState(r); state != nil {
		state.streaming = q.Stream
	}
	a.convertCodexChat(w, r, body, q, public)
}

// Some Codex responses contain a valid SSE body without declaring the SSE media
// type. Inspect only the bounded first field, replaying every buffered byte. The
// event parser still validates JSON, known types and a terminal response; HTML,
// JSON error pages and arbitrary plain text must not become successful streams.
func codexChatStream(res *http.Response) (io.Reader, error) {
	if strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream") {
		return res.Body, nil
	}
	// Sniff before first-token observation, then replay through that observer.
	// Otherwise a mislabelled stream's metadata would count as its first token.
	body := res.Body
	observed, _ := body.(*firstTokenBody)
	if observed != nil {
		body = observed.ReadCloser
	}
	reader := bufio.NewReaderSize(body, 4096)
	for _, prefix := range []string{"data:", "event:", ":", "id:", "retry:"} {
		peek, err := reader.Peek(len(prefix))
		if string(peek) == prefix {
			if observed != nil {
				observed.stream = &usageMetricsState{}
				observed.ReadCloser = &diagnosticResponseBody{Reader: reader, Closer: body}
				return observed, nil
			}
			return reader, nil
		}
		if err != nil && err != io.EOF {
			return nil, responseFieldError("stream", "upstream stream interrupted before its first SSE field")
		}
	}
	return nil, responseFieldError("content-type", "expected an SSE stream or a recognizable SSE body")
}

func codexReply(root map[string]any, fallback string) (gatewayinfra.RelayReply, error) {
	reply := gatewayinfra.RelayReply{ID: fallback, Stop: "stop"}
	if id, ok := root["id"].(string); ok && id != "" {
		reply.ID = id
	}
	if status, ok := root["status"].(string); ok && status != "completed" {
		details, _ := root["incomplete_details"].(map[string]any)
		if status != "incomplete" || details["reason"] != "max_output_tokens" {
			return reply, responseFieldError("status", "response did not complete")
		}
		reply.Stop = "length"
	}
	output, ok := root["output"].([]any)
	if !ok {
		return reply, responseFieldError("output", "expected output items")
	}
	calls := []any{}
	for _, entry := range output {
		item, ok := entry.(map[string]any)
		if !ok {
			return reply, responseFieldError("output", "invalid output item")
		}
		switch item["type"] {
		case "reasoning":
			block, err := gatewayinfra.CodexReasoningBlock(item, "response.output.")
			if err != nil {
				return reply, err
			}
			reply.Blocks = append(reply.Blocks, block)
		case "message":
			content, ok := item["content"].([]any)
			if !ok {
				return reply, responseFieldError("output.content", "expected content array")
			}
			for _, c := range content {
				part, ok := c.(map[string]any)
				if !ok {
					return reply, responseFieldError("output.content", "invalid content")
				}
				if part["type"] != "output_text" {
					return reply, responseFieldError("output.content.type", "unsupported response content")
				}
				text, ok := part["text"].(string)
				if !ok {
					return reply, responseFieldError("output.content.text", "expected text")
				}
				if annotations, exists := part["annotations"]; exists && annotations != nil {
					if values, ok := annotations.([]any); !ok || len(values) > 0 {
						return reply, responseFieldError("output.content.annotations", "annotations cannot be represented")
					}
				}
				reply.Blocks = append(reply.Blocks, gatewayinfra.RelayBlock{Type: "text", Text: text})
			}
		case "function_call":
			id, _ := item["call_id"].(string)
			name, _ := item["name"].(string)
			args, _ := item["arguments"].(string)
			calls = append(calls, map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}})
			blocks, err := gatewayinfra.ChatRelayToolCalls(calls[len(calls)-1:])
			if err != nil {
				return reply, err
			}
			reply.Blocks = append(reply.Blocks, blocks...)
		default:
			return reply, responseFieldError("output.type", "output item cannot be represented in Chat")
		}
	}
	// Calls were appended in output order above. Validate the complete set for
	// duplicate IDs and the call limit without appending or reordering it.
	if _, err := gatewayinfra.ChatRelayToolCalls(calls); err != nil {
		return reply, err
	}
	if len(calls) > 0 && reply.Stop != "length" {
		reply.Stop = "tool_calls"
	}
	if usage, ok := root["usage"].(map[string]any); ok {
		number := func(name string) (int64, error) {
			n, ok := usage[name].(json.Number)
			if !ok {
				return 0, errors.New("invalid usage")
			}
			v, e := n.Int64()
			if e != nil || v < 0 {
				return 0, errors.New("invalid usage")
			}
			return v, nil
		}
		in, e1 := number("input_tokens")
		out, e2 := number("output_tokens")
		if e1 != nil || e2 != nil || in > int64(^uint64(0)>>1)-out {
			return reply, responseFieldError("usage", "invalid token counts")
		}
		reply.Input = in
		reply.Output = out
		reply.HasUsage = true
		if details, ok := usage["output_tokens_details"].(map[string]any); ok && details["reasoning_tokens"] != nil {
			n, ok := details["reasoning_tokens"].(json.Number)
			if !ok {
				return reply, responseFieldError("usage.reasoning_tokens", "invalid reasoning token count")
			}
			thoughts, err := n.Int64()
			if err != nil || thoughts < 0 || thoughts > out {
				return reply, responseFieldError("usage.reasoning_tokens", "invalid reasoning token count")
			}
			reply.Thoughts = thoughts
		}
		if details, ok := usage["input_tokens_details"].(map[string]any); ok {
			for _, field := range []string{"cached_tokens", "cache_write_tokens"} {
				if details[field] == nil {
					continue
				}
				n, ok := details[field].(json.Number)
				if !ok {
					return reply, responseFieldError("usage."+field, "invalid cache token count")
				}
				count, err := n.Int64()
				if err != nil || count < 0 || count > reply.Input {
					return reply, responseFieldError("usage."+field, "invalid cache token count")
				}
				if field == "cached_tokens" {
					reply.CacheRead = count
				} else {
					reply.CacheWrite = count
				}
				reply.Input -= count
			}
		}
	}
	return reply, nil
}

func (a *app) convertCodexChat(w http.ResponseWriter, r *http.Request, body io.Reader, q gatewayinfra.RelayRequest, model string) {
	id := "relay_" + random(16)
	var renderer *crossStreamRenderer
	var writer *toolBodyWriter
	if q.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(200)
		writer = &toolBodyWriter{app: a, request: r, writer: w, filter: a.toolDeliveryFilter(r), scanner: securityAuditScanner{app: a, request: r}, isSSE: true, inspectTools: true}
		renderer = &crossStreamRenderer{source: "chat", model: model, q: q, reply: gatewayinfra.RelayReply{ID: id}, writer: writer}
	}
	var text strings.Builder
	var reply gatewayinfra.RelayReply
	completedItems := map[int64]any{}
	terminal := false
	frameIndex := 0
	failConversion := func(err error) {
		code := errorcode.UnsupportedUpstreamFeature
		var upstreamFailure *upstreamStreamFailure
		if errors.As(err, &upstreamFailure) {
			code = errorcode.UpstreamError
			recordGatewayFailure(r, "upstream_stream", code, "response.error", upstreamFailure.Error())
			err = responseFieldError("error", upstreamFailure.Error())
		} else {
			recordConversionFailure(r, code, err)
		}
		if state := usageState(r); state != nil {
			state.streamFailure = code
		}
		if q.Stream {
			writeToolChunks(w, [][]byte{sseJSON("", conversionEnvelope("chat", code, err))})
		} else {
			respond(w, 502, conversionEnvelope("chat", code, err))
		}
	}
	handle := func(raw string) error {
		frameIndex++
		if raw == "[DONE]" {
			return nil
		}
		event, err := gatewayinfra.DecodeProtocolJSON([]byte(raw))
		if err != nil {
			return responseFieldError("stream", "invalid SSE JSON")
		}
		kind, _ := event["type"].(string)
		switch kind {
		case "keepalive", "response.keepalive":
			// chatgpt.com sends keepalive heartbeats while the model is
			// reasoning; they carry no content and must not fail the stream.
			return nil
		case "response.metadata":
			// Codex may send auxiliary moderation metadata between text events.
			// It carries no Chat content or completion/usage semantics. Keep
			// requiring response.completed and rejecting unknown event types.
			return nil
		case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done", "response.reasoning_summary_text.delta", "response.reasoning_summary_text.done", "response.reasoning_text.delta", "response.reasoning_text.done":
			// Deliver verified summaries and opaque history from the terminal
			// reasoning items together, once. Never expose encrypted data as text.
			return nil
		case "response.created", "response.in_progress", "response.output_item.added", "response.content_part.added", "response.content_part.done", "response.output_item.done", "response.output_text.done", "response.function_call_arguments.delta", "response.function_call_arguments.done":
			if kind == "response.output_item.done" {
				index, ok := event["output_index"].(json.Number)
				if !ok {
					return responseFieldError("output_index", "missing output index")
				}
				n, err := index.Int64()
				if err != nil || n < 0 || n >= 1024 || completedItems[n] != nil || event["item"] == nil {
					return responseFieldError("output_index", "invalid or duplicate output item")
				}
				completedItems[n] = event["item"]
			}
			if kind == "response.created" && renderer != nil && !renderer.started {
				if response, ok := event["response"].(map[string]any); ok {
					if value, ok := response["id"].(string); ok && value != "" {
						renderer.reply.ID = value
					}
				}
			}
			return nil
		case "response.output_text.delta":
			if renderer != nil && !renderer.started {
				if responseID, ok := event["response_id"].(string); ok && responseID != "" {
					renderer.reply.ID = responseID
				}
			}
			delta, ok := event["delta"].(string)
			if !ok || text.Len()+len(delta) > 8<<20 {
				return responseFieldError("output_text.delta", "invalid or excessive text")
			}
			text.WriteString(delta)
			if renderer != nil {
				if err := renderer.start(); err != nil {
					return err
				}
				return renderer.text(delta)
			}
			return nil
		case "response.completed", "response.incomplete":
			response, ok := event["response"].(map[string]any)
			if !ok {
				return responseFieldError("response", "missing completed response")
			}
			if kind == "response.incomplete" {
				details, _ := response["incomplete_details"].(map[string]any)
				if response["status"] != "incomplete" || details["reason"] != "max_output_tokens" {
					return codexStreamFailure(r, frameIndex, kind, event)
				}
			}
			if output, ok := response["output"].([]any); ok && len(output) == 0 && len(completedItems) > 0 {
				indexes := make([]int, 0, len(completedItems))
				for index := range completedItems {
					indexes = append(indexes, int(index))
				}
				sort.Ints(indexes)
				for _, index := range indexes {
					output = append(output, completedItems[int64(index)])
				}
				response["output"] = output
			}
			reply, err = codexReply(response, id)
			if err != nil {
				return err
			}
			var complete strings.Builder
			for _, block := range reply.Blocks {
				if block.Type == "text" {
					complete.WriteString(block.Text)
				}
			}
			if text.Len() > 0 && text.String() != complete.String() {
				return responseFieldError("output_text", "stream and completed response differ")
			}
			observeUsageValue(usageState(r), response, kind)
			terminal = true
			return nil
		case "response.failed", "error":
			return codexStreamFailure(r, frameIndex, kind, event)
		default:
			return responseFieldError("stream.type", "unsupported Responses event")
		}
	}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	data := []string{}
	size := 0
	dispatch := func() error {
		if len(data) == 0 {
			return nil
		}
		raw := strings.Join(data, "\n")
		data = nil
		size = 0
		return handle(raw)
	}
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if err := dispatch(); err != nil {
				failConversion(err)
				return
			}
			if terminal {
				break
			}
			continue
		}
		size += len(line)
		if size > 1<<20 {
			failConversion(responseFieldError("stream", "SSE frame exceeds limit"))
			return
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		failConversion(responseFieldError("stream", "upstream stream interrupted"))
		return
	}
	if !terminal {
		if err := dispatch(); err != nil {
			failConversion(err)
			return
		}
	}
	if !terminal {
		failConversion(responseFieldError("stream", "missing completed event"))
		return
	}
	if !q.Stream {
		converted, err := reply.JSON("chat", model)
		if err != nil {
			failConversion(err)
			return
		}
		a.writeToolJSON(w, r, 200, converted)
		return
	}
	if q.IncludeUsage && !reply.HasUsage {
		failConversion(responseFieldError("usage", "upstream did not provide required usage metrics"))
		return
	}
	// The first emitted chunk fixes the stream ID for all later chunks.
	if renderer.started {
		reply.ID = renderer.reply.ID
	}
	renderer.reply = reply
	if text.Len() == 0 {
		for _, block := range reply.Blocks {
			if block.Type == "text" {
				if err := renderer.start(); err != nil {
					return
				}
				if err := renderer.text(block.Text); err != nil {
					return
				}
			}
		}
	}
	textOffset, toolOffset := 0, 0
	for _, block := range reply.Blocks {
		if block.Type == "text" {
			textOffset += len(block.Text)
		}
		if block.Type == "codex_reasoning" {
			if err := renderer.start(); err != nil {
				failConversion(err)
				return
			}
			delta := map[string]any{"codex_reasoning": []any{block.ChatCodexReasoning(textOffset, toolOffset)}}
			if block.Text != "" {
				delta["reasoning_content"] = block.Text
			}
			if err := renderer.chat(delta, nil); err != nil {
				failConversion(err)
				return
			}
		}
		if block.Type == "tool_use" {
			toolOffset++
			index, err := renderer.toolStart(block)
			if err != nil {
				failConversion(err)
				return
			}
			args, _ := json.Marshal(block.Input)
			if err = renderer.toolArguments(index, string(args)); err != nil {
				failConversion(err)
				return
			}
			if err = renderer.toolStop(index); err != nil {
				failConversion(err)
				return
			}
		}
	}
	if err := renderer.finish(); err != nil {
		failConversion(err)
		return
	}
	writer.finish(io.EOF)
}

// countStrictTools counts tools that request strict schema enforcement.
func countStrictTools(tools []gatewayinfra.RelayTool) int {
	count := 0
	for _, tool := range tools {
		if tool.Strict != nil && *tool.Strict {
			count++
		}
	}
	return count
}
