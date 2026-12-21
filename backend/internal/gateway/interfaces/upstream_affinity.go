package interfaces

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"bosapi/backend/internal/platform/errorcode"

	"github.com/gin-gonic/gin"
)

var upstreamClaudeSessionPattern = regexp.MustCompile(`_session_([A-Za-z0-9_-]{8,128})$`)

type upstreamAffinityRequestKey struct{}

// gatewayUpstreamAffinityMiddleware captures the client identity before model
// rewriting, protocol conversion, and subscription envelopes alter the body.
func (a *app) gatewayUpstreamAffinityMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		if !upstreamAffinityEndpoint(r) {
			c.Next()
			return
		}
		var payload []byte
		if r.Body != nil && r.Method == http.MethodPost {
			var err error
			payload, err = io.ReadAll(http.MaxBytesReader(c.Writer, r.Body, requestBodyLimit(r)))
			if err != nil {
				fail(c.Writer, http.StatusBadRequest, errorcode.InvalidRequest)
				c.Abort()
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(payload))
		}
		source := upstreamAffinitySource(r, payload)
		c.Request = r.WithContext(context.WithValue(r.Context(), upstreamAffinityRequestKey{}, source))
		c.Next()
	}
}

func upstreamAffinityEndpoint(r *http.Request) bool {
	path := strings.TrimPrefix(r.URL.Path, "/v1")
	if r.Method == http.MethodGet {
		return path == "/responses" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
	}
	if r.Method != http.MethodPost {
		return false
	}
	return path == "/chat/completions" || path == "/responses" || path == "/responses/compact" || path == "/messages" ||
		strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent")
}

func upstreamAffinitySource(r *http.Request, payload []byte) string {
	var body struct {
		PromptCacheKey string `json:"prompt_cache_key"`
		Metadata       struct {
			ConversationID string `json:"bos_conversation_id"`
			SessionID      string `json:"session_id"`
			UserID         string `json:"user_id"`
		} `json:"metadata"`
	}
	if len(payload) > 0 && json.Unmarshal(payload, &body) != nil {
		return ""
	}
	for _, name := range []string{"session_id", "conversation_id", codexConversationHeader, "X-Claude-Code-Session-Id", "Session-Id", "X-Session-Id", "Conversation-Id", "X-OpenCode-Session", "X-Session-Affinity", "X-Conversation-ID"} {
		if id := sanitizeCodexHeaderValue(r.Header.Get(name), 512); id != "" {
			return "session:" + id
		}
	}
	for _, value := range []string{body.Metadata.ConversationID, body.Metadata.SessionID} {
		if id := sanitizeCodexHeaderValue(value, 512); id != "" {
			return "session:" + id
		}
	}
	if matches := upstreamClaudeSessionPattern.FindStringSubmatch(body.Metadata.UserID); len(matches) == 2 {
		return "session:" + matches[1]
	}
	var identity struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal([]byte(body.Metadata.UserID), &identity) == nil {
		if id := sanitizeCodexHeaderValue(identity.SessionID, 512); id != "" {
			return "session:" + id
		}
	}
	if id := sanitizeCodexHeaderValue(body.PromptCacheKey, 512); id != "" {
		return "cache:" + id
	}
	chain := upstreamAffinityDigestChain(payload)
	if len(chain) > 0 {
		return "digest:" + chain[0]
	}
	return ""
}

// upstreamAffinityDigestChain anchors routing to the first user boundary without
// importing the internal edition's configurable routing or session storage.
func upstreamAffinityDigestChain(payload []byte) []string {
	var root struct {
		Messages          []json.RawMessage `json:"messages"`
		Contents          []json.RawMessage `json:"contents"`
		System            json.RawMessage   `json:"system"`
		SystemInstruction json.RawMessage   `json:"systemInstruction"`
		Input             json.RawMessage   `json:"input"`
		Instructions      json.RawMessage   `json:"instructions"`
	}
	if json.Unmarshal(payload, &root) != nil {
		return nil
	}
	if len(root.Input) > 0 && string(bytes.TrimSpace(root.Input)) != "null" {
		return responsesAffinityDigestChain(root.Input, root.Instructions)
	}
	if len(root.Contents) > 0 {
		return affinityMessageDigestChain(root.Contents, root.SystemInstruction, true)
	}
	return affinityMessageDigestChain(root.Messages, root.System, false)
}

func affinityMessageDigestChain(items []json.RawMessage, system json.RawMessage, gemini bool) []string {
	if len(items) == 0 {
		return nil
	}
	prev := ""
	if len(system) > 0 && string(bytes.TrimSpace(system)) != "null" {
		prev = hashCodexDigestSegment("sys", canonicalCodexDigestJSON(system))
	}
	for i, raw := range items {
		if i >= 64 {
			break
		}
		prev = hashCodexDigestSegment(prev, canonicalCodexDigestJSON(raw))
		var item struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(raw, &item) == nil && (item.Role == "user" || gemini && item.Role == "") {
			return []string{prev}
		}
	}
	return nil
}

// responsesAffinityDigestChain normalizes string input and user-message arrays
// to the same Responses input_text shape before hashing their first turn.
func responsesAffinityDigestChain(input, instructions json.RawMessage) []string {
	var items []json.RawMessage
	if err := json.Unmarshal(input, &items); err != nil {
		var text string
		if json.Unmarshal(input, &text) != nil || text == "" {
			return nil
		}
		item, _ := json.Marshal(struct {
			Role    string `json:"role"`
			Content []any  `json:"content"`
		}{"user", []any{map[string]string{"type": "input_text", "text": text}}})
		items = []json.RawMessage{item}
	}
	prev := hashCodexDigestSegment("responses", canonicalCodexDigestJSON(instructions))
	for _, raw := range items {
		var item struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(raw, &item) != nil {
			return nil
		}
		if item.Role == "user" {
			var fields map[string]json.RawMessage
			if json.Unmarshal(raw, &fields) != nil {
				return nil
			}
			var messageType string
			if json.Unmarshal(fields["type"], &messageType) == nil && messageType == "message" {
				delete(fields, "type")
			}
			var text string
			if json.Unmarshal(item.Content, &text) == nil {
				content, _ := json.Marshal([]any{map[string]string{"type": "input_text", "text": text}})
				fields["content"] = content
			}
			if normalized, err := json.Marshal(fields); err == nil {
				raw = normalized
			}
		}
		prev = hashCodexDigestSegment(prev, canonicalCodexDigestJSON(raw))
		if item.Role == "user" {
			return []string{prev}
		}
	}
	return nil
}

// applyUpstreamAffinity supplies an opaque routing hint while retaining native
// Codex session IDs and their associated turn-state mapping.
func applyUpstreamAffinity(ctx context.Context, headers http.Header, p provider) {
	source, _ := ctx.Value(upstreamAffinityRequestKey{}).(string)
	key, _ := ctx.Value(gatewayAPIKeyRequestKey{}).(apiKey)
	if source == "" || key.ID <= 0 || key.OrgID <= 0 || p.ID <= 0 {
		return
	}
	id := headers.Get("session_id")
	if id == "" {
		sum := sha256.Sum256([]byte(fmt.Sprintf("upstream-affinity:%d:%d:%d:%s", p.ID, key.OrgID, key.ID, source)))
		id = claudeUUID(sum[:16])
		headers.Set("session_id", id)
	}
	if headers.Get("X-Session-ID") == "" {
		headers.Set("X-Session-ID", id)
	}
}

// applyClaudeAffinityHeader keeps the native Claude header consistent with the
// final metadata after OAuth identity rewriting and optional session masking.
func applyClaudeAffinityHeader(headers http.Header, p provider, payload []byte) {
	if p.APIFormat != "anthropic_messages" || headers.Get("session_id") == "" {
		return
	}
	var body struct {
		Metadata struct {
			UserID string `json:"user_id"`
		} `json:"metadata"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return
	}
	id := ""
	if matches := upstreamClaudeSessionPattern.FindStringSubmatch(body.Metadata.UserID); len(matches) == 2 {
		id = matches[1]
	}
	var identity struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal([]byte(body.Metadata.UserID), &identity) == nil {
		id = identity.SessionID
	}
	if id = sanitizeCodexHeaderValue(id, 512); id == "" {
		id = headers.Get("session_id")
	}
	headers.Set("X-Claude-Code-Session-Id", id)
}

// antigravityAffinityPayload uses Antigravity's native sessionId field; public
// Gemini endpoints must not receive this private protocol extension.
func antigravityAffinityPayload(ctx context.Context, p provider, path string, payload []byte) ([]byte, error) {
	if p.Platform != "antigravity" || p.Type != "oauth" {
		return payload, nil
	}
	model, _, ok := geminiModelAction(path)
	if !ok || !strings.HasPrefix(model, "claude-") {
		return payload, nil
	}
	headers := make(http.Header)
	applyUpstreamAffinity(ctx, headers, p)
	id := headers.Get("session_id")
	if id == "" {
		return payload, nil
	}
	// The native field uses a negative decimal int64 encoded as a string.
	sum := sha256.Sum256([]byte(id))
	session := "-" + strconv.FormatUint(binary.BigEndian.Uint64(sum[:8])&0x7fffffffffffffff, 10)
	// Preserve unknown provider extensions and opaque tool signatures verbatim.
	var body map[string]json.RawMessage
	if err := json.Unmarshal(payload, &body); err != nil {
		return nil, fmt.Errorf("decode Antigravity affinity payload: %w", err)
	}
	if body == nil {
		return nil, fmt.Errorf("invalid Antigravity affinity payload")
	}
	body["sessionId"], _ = json.Marshal(session)
	result, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode Antigravity affinity payload: %w", err)
	}
	return result, nil
}
