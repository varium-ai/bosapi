package interfaces

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	codexTurnStateHeader         = "X-Codex-Turn-State"
	codexTurnStateEnvelopePrefix = "bos_ts_v1."
	codexConversationHeader      = "X-BOS-Conversation-ID"
	codexTurnStateTTL            = 30 * time.Minute
	codexTurnStateMaxBytes       = 4096
	codexTurnStateMaxLocal       = 4096
	codexTurnStateRedisReadWait  = 150 * time.Millisecond
	codexTurnStateRedisWriteWait = 300 * time.Millisecond
	codexTurnStateKeyPrefix      = "bos:gateway:codex-turn-state:v1:"
)

type codexTurnStateEntry struct {
	TurnState  string    `json:"turn_state"`
	ProviderID int       `json:"provider_id"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func sanitizeCodexHeaderValue(raw string, maxLen int) string {
	val := strings.TrimSpace(raw)
	if val == "" || len(val) > maxLen {
		return ""
	}
	for i := 0; i < len(val); i++ {
		if val[i] < 0x20 || val[i] == 0x7f {
			return ""
		}
	}
	return val
}

func canonicalCodexDigestJSON(raw json.RawMessage) string {
	var parsed any
	if json.Unmarshal(raw, &parsed) == nil {
		if normalized, err := json.Marshal(parsed); err == nil {
			return string(normalized)
		}
	}
	var compacted bytes.Buffer
	if json.Compact(&compacted, raw) == nil {
		return compacted.String()
	}
	return strings.TrimSpace(string(raw))
}

func hashCodexDigestSegment(prev, segment string) string {
	sum := sha256.Sum256([]byte(prev + "\x00" + segment))
	return hex.EncodeToString(sum[:16])
}

// buildCodexDigestPrefix computes a stable digest of the opening message prefix
// (instructions/system + first message/input item) so multi-turn requests
// without explicit session headers still share a consistent session anchor.
func buildCodexDigestPrefix(payload []byte) string {
	var root struct {
		System       json.RawMessage   `json:"system"`
		Messages     []json.RawMessage `json:"messages"`
		Input        json.RawMessage   `json:"input"`
		Instructions json.RawMessage   `json:"instructions"`
	}
	if json.Unmarshal(payload, &root) != nil {
		return ""
	}
	items := root.Messages
	responses := false
	if len(items) == 0 && len(root.Input) > 0 && string(bytes.TrimSpace(root.Input)) != "null" {
		responses = true
		if json.Unmarshal(root.Input, &items) != nil {
			var text string
			if json.Unmarshal(root.Input, &text) != nil || text == "" {
				return ""
			}
			items = []json.RawMessage{root.Input}
		}
	}
	if len(items) == 0 {
		return ""
	}
	prev := ""
	if responses {
		prev = hashCodexDigestSegment("responses", canonicalCodexDigestJSON(root.Instructions))
	}
	if len(root.System) > 0 && string(bytes.TrimSpace(root.System)) != "null" {
		prev = hashCodexDigestSegment("sys", canonicalCodexDigestJSON(root.System))
	}
	for _, raw := range items {
		prev = hashCodexDigestSegment(prev, canonicalCodexDigestJSON(raw))
		var msg struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(raw, &msg) != nil || (msg.Role != "system" && msg.Role != "developer") {
			break
		}
	}
	return prev
}

// codexMappedSessionID deterministically maps a client session identifier into a
// standard UUID scoped by provider and API key. This keeps OpenAI prompt-cache
// affinity stable per conversation while isolating tenants sharing one OAuth
// account and hiding non-standard third-party client prefixes.
func codexMappedSessionID(p provider, key apiKey, rawSession string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("codex-session:%d:%d:%d:%s", p.ID, key.OrgID, key.ID, rawSession)))
	return claudeUUID(sum[:16])
}

func codexSessionSource(r *http.Request, promptCacheKey, digestPrefix string) string {
	if r != nil {
		if id := sanitizeCodexHeaderValue(r.Header.Get("session_id"), 512); id != "" {
			return "hdr_sess:" + id
		}
		if id := sanitizeCodexHeaderValue(r.Header.Get("conversation_id"), 512); id != "" {
			return "hdr_conv:" + id
		}
		if id := sanitizeCodexHeaderValue(r.Header.Get(codexConversationHeader), 512); id != "" {
			return "bos_conv:" + id
		}
	}
	if key := sanitizeCodexHeaderValue(promptCacheKey, 512); key != "" {
		return "cache_key:" + key
	}
	if digestPrefix != "" {
		return "digest:" + digestPrefix
	}
	return ""
}

func codexTurnStateStorageKey(key apiKey, sessionSource string) string {
	return codexTurnStateKeyPrefix + digest(fmt.Sprintf("%d:%d:%s:%s", key.OrgID, key.ID, key.Hash, sessionSource))
}

func requestAPIKeyFromContext(r *http.Request) apiKey {
	if r == nil {
		return apiKey{}
	}
	key, _ := r.Context().Value(gatewayAPIKeyRequestKey{}).(apiKey)
	return key
}

func wrapCodexTurnState(providerID int, raw string) string {
	if providerID <= 0 || raw == "" {
		return raw
	}
	wrapped := fmt.Sprintf("%s%d.%s", codexTurnStateEnvelopePrefix, providerID, raw)
	if len(wrapped) > codexTurnStateMaxBytes {
		return raw
	}
	return wrapped
}

func unwrapCodexTurnState(value string) (int, string, bool) {
	if !strings.HasPrefix(value, codexTurnStateEnvelopePrefix) {
		return 0, value, false
	}
	rest := strings.TrimPrefix(value, codexTurnStateEnvelopePrefix)
	dot := strings.IndexByte(rest, '.')
	if dot <= 0 || dot >= len(rest)-1 {
		return 0, "", true
	}
	providerID, err := strconv.Atoi(rest[:dot])
	if err != nil || providerID <= 0 {
		return 0, "", true
	}
	return providerID, rest[dot+1:], true
}

func (a *app) loadCodexTurnState(ctx context.Context, key apiKey, sessionSource string) (codexTurnStateEntry, bool) {
	if a == nil || sessionSource == "" || (key.ID <= 0 && key.Hash == "") {
		return codexTurnStateEntry{}, false
	}
	storageKey := codexTurnStateStorageKey(key, sessionSource)
	if a.redisClient != nil {
		opCtx, cancel := context.WithTimeout(ctx, codexTurnStateRedisReadWait)
		raw, err := a.redisClient.Get(opCtx, storageKey).Bytes()
		cancel()
		if err == nil && len(raw) > 0 {
			var entry codexTurnStateEntry
			if json.Unmarshal(raw, &entry) == nil && entry.TurnState != "" {
				return entry, true
			}
		}
		// Redis miss or outage: fall back to the local in-memory store.
	}

	now := time.Now()
	a.codexTurnStatesMu.Lock()
	defer a.codexTurnStatesMu.Unlock()
	if len(a.codexTurnStates) == 0 {
		return codexTurnStateEntry{}, false
	}
	entry, ok := a.codexTurnStates[storageKey]
	if !ok {
		return codexTurnStateEntry{}, false
	}
	if !entry.ExpiresAt.After(now) {
		delete(a.codexTurnStates, storageKey)
		return codexTurnStateEntry{}, false
	}
	return entry, entry.TurnState != ""
}

func (a *app) saveCodexTurnState(_ context.Context, key apiKey, p provider, sessionSource, turnState string) {
	if a == nil || sessionSource == "" || turnState == "" || (key.ID <= 0 && key.Hash == "") {
		return
	}
	storageKey := codexTurnStateStorageKey(key, sessionSource)
	now := time.Now()
	entry := codexTurnStateEntry{
		TurnState:  turnState,
		ProviderID: p.ID,
		ExpiresAt:  now.Add(codexTurnStateTTL),
	}

	// Always update the local store synchronously so fallback reads never miss
	// and response streaming never blocks on Redis latency.
	a.codexTurnStatesMu.Lock()
	if a.codexTurnStates == nil {
		a.codexTurnStates = make(map[string]codexTurnStateEntry)
	}
	if len(a.codexTurnStates) >= codexTurnStateMaxLocal {
		for k, v := range a.codexTurnStates {
			if !v.ExpiresAt.After(now) {
				delete(a.codexTurnStates, k)
			}
		}
		if len(a.codexTurnStates) >= codexTurnStateMaxLocal {
			clear(a.codexTurnStates)
		}
	}
	a.codexTurnStates[storageKey] = entry
	a.codexTurnStatesMu.Unlock()

	if redisClient := a.redisClient; redisClient != nil {
		if raw, err := json.Marshal(entry); err == nil {
			go func() {
				opCtx, cancel := context.WithTimeout(context.Background(), codexTurnStateRedisWriteWait)
				defer cancel()
				_ = redisClient.Set(opCtx, storageKey, raw, codexTurnStateTTL).Err()
			}()
		}
	}
}

// prepareCodexUpstreamHeaders populates allowlisted Codex shard-affinity headers
// on dst: a deterministically mapped UUID session_id and the opaque
// x-codex-turn-state routing token (echoed from the client or restored from
// gateway storage). Sensitive environment headers like x-codex-turn-metadata are
// deliberately never forwarded.
func (a *app) prepareCodexUpstreamHeaders(ctx context.Context, dst http.Header, r *http.Request, p provider, promptCacheKey, digestPrefix string) string {
	key := requestAPIKeyFromContext(r)
	sessionSource := codexSessionSource(r, promptCacheKey, digestPrefix)
	if captured, _ := ctx.Value(upstreamAffinityRequestKey{}).(string); captured != "" {
		sessionSource = captured
	}
	if sessionSource != "" {
		dst.Set("session_id", codexMappedSessionID(p, key, sessionSource))
	}

	var clientTurnState string
	if r != nil {
		clientTurnState = sanitizeCodexHeaderValue(r.Header.Get(codexTurnStateHeader), codexTurnStateMaxBytes)
	}

	if clientTurnState != "" {
		envProviderID, unwrapped, isWrapped := unwrapCodexTurnState(clientTurnState)
		if isWrapped {
			// Provider scope is embedded in the envelope: validate statelessly without
			// blocking the request hot path on a Redis GET.
			if unwrapped == "" || (p.ID > 0 && envProviderID != p.ID) {
				return sessionSource
			}
			dst.Set(codexTurnStateHeader, unwrapped)
			return sessionSource
		}
		// Unwrapped external turn-state: check stored provider binding to drop stale tokens on failover.
		if stored, hasStored := a.loadCodexTurnState(ctx, key, sessionSource); hasStored && stored.ProviderID > 0 && p.ID > 0 && stored.ProviderID != p.ID {
			return sessionSource
		}
		dst.Set(codexTurnStateHeader, clientTurnState)
		return sessionSource
	}

	if stored, hasStored := a.loadCodexTurnState(ctx, key, sessionSource); hasStored && stored.TurnState != "" && (stored.ProviderID == p.ID || stored.ProviderID == 0 || p.ID == 0) {
		dst.Set(codexTurnStateHeader, stored.TurnState)
	}
	return sessionSource
}

// captureCodexTurnState records the upstream x-codex-turn-state token for
// gateway fallback and optionally forwards it back to native Codex clients.
func (a *app) captureCodexTurnState(ctx context.Context, w http.ResponseWriter, r *http.Request, p provider, res *http.Response, sessionSource string, forwardToClient bool) {
	if res == nil {
		return
	}
	turnState := sanitizeCodexHeaderValue(res.Header.Get(codexTurnStateHeader), codexTurnStateMaxBytes)
	if turnState == "" {
		return
	}
	if forwardToClient && w != nil {
		w.Header().Set(codexTurnStateHeader, wrapCodexTurnState(p.ID, turnState))
	}
	if sessionSource != "" {
		a.saveCodexTurnState(ctx, requestAPIKeyFromContext(r), p, sessionSource, turnState)
	}
}
