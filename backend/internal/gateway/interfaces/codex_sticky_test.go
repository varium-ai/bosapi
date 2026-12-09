package interfaces

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"
)

var codexUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func codexStickyTestApp(t *testing.T) (*app, string, string) {
	t.Helper()
	a, key1 := crossTestApp(t, "openai_responses")
	p := a.data.Providers[0]
	p.Type = "oauth"
	p.Platform = "openai"
	p.AccessToken = "oauth-token"
	p.AccountID = "acct-20"
	p.ExpiresAt = time.Now().Add(time.Hour)
	a.data.Providers[0] = p

	key2 := "sk-gw-" + random(32)
	second := a.data.Keys[0]
	second.ID = second.ID + 1
	second.Name = "tenant-2"
	second.Hash = digest(key2)
	a.data.Keys = append(a.data.Keys, second)
	return a, key1, key2
}

func TestCodexResponsesStickyHeadersAndMetadataDrop(t *testing.T) {
	a, key1, _ := codexStickyTestApp(t)
	var seen []http.Header
	turn := 0
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		turn++
		seen = append(seen, r.Header.Clone())
		hdr := http.Header{"Content-Type": {"text/event-stream"}}
		if turn == 1 {
			hdr.Set(codexTurnStateHeader, "ts-shard-d-v1")
		} else {
			hdr.Set(codexTurnStateHeader, "ts-shard-d-v2")
		}
		return &http.Response{
			StatusCode: 200,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(codexMetadataStream)),
		}, nil
	})}

	// Turn 1: client sends non-UUID session_id and sensitive x-codex-turn-metadata.
	r1 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"alias","input":[{"role":"user","content":"turn 1"}],"stream":true}`))
	r1.Header.Set("Authorization", "Bearer "+key1)
	r1.Header.Set("session_id", "opencode-custom-prefix-123")
	r1.Header.Set("x-codex-turn-metadata", `{"cwd":"/Users/alice/secret"}`)
	w1 := httptest.NewRecorder()
	a.routes().ServeHTTP(w1, r1)
	if w1.Code != 200 {
		t.Fatalf("turn 1 status=%d body=%s", w1.Code, w1.Body.String())
	}
	turn1ClientTS := w1.Header().Get(codexTurnStateHeader)
	if want := wrapCodexTurnState(1, "ts-shard-d-v1"); turn1ClientTS != want {
		t.Fatalf("turn 1 response %s = %q, want %q", codexTurnStateHeader, turn1ClientTS, want)
	}
	if len(seen) != 1 {
		t.Fatalf("expected 1 upstream call, got %d", len(seen))
	}
	sess1 := seen[0].Get("session_id")
	if !codexUUIDPattern.MatchString(sess1) || sess1 == "opencode-custom-prefix-123" {
		t.Fatalf("expected mapped standard UUID session_id, got %q", sess1)
	}
	if meta := seen[0].Get("x-codex-turn-metadata"); meta != "" {
		t.Fatalf("x-codex-turn-metadata must never be forwarded, got %q", meta)
	}

	// Turn 2: client echoes wrapped turn-state; upstream receives unwrapped raw token and same mapped session_id.
	r2 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"alias","input":[{"role":"user","content":"turn 1"},{"role":"user","content":"turn 2"}],"stream":true}`))
	r2.Header.Set("Authorization", "Bearer "+key1)
	r2.Header.Set("session_id", "opencode-custom-prefix-123")
	r2.Header.Set(codexTurnStateHeader, turn1ClientTS)
	w2 := httptest.NewRecorder()
	a.routes().ServeHTTP(w2, r2)
	if w2.Code != 200 {
		t.Fatalf("turn 2 status=%d body=%s", w2.Code, w2.Body.String())
	}
	if got := seen[1].Get("session_id"); got != sess1 {
		t.Fatalf("turn 2 session_id = %q, want %q", got, sess1)
	}
	if got := seen[1].Get(codexTurnStateHeader); got != "ts-shard-d-v1" {
		t.Fatalf("turn 2 upstream %s = %q, want ts-shard-d-v1", codexTurnStateHeader, got)
	}
	if got, want := w2.Header().Get(codexTurnStateHeader), wrapCodexTurnState(1, "ts-shard-d-v2"); got != want {
		t.Fatalf("turn 2 response %s = %q, want %q", codexTurnStateHeader, got, want)
	}
}

func TestCodexStickyTenantIsolationOnSharedAccount(t *testing.T) {
	a, key1, key2 := codexStickyTestApp(t)
	var seen []http.Header
	call := 0
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		call++
		seen = append(seen, r.Header.Clone())
		hdr := http.Header{"Content-Type": {"text/event-stream"}}
		if call == 1 {
			hdr.Set(codexTurnStateHeader, "ts-tenant-1")
		} else if call == 2 {
			hdr.Set(codexTurnStateHeader, "ts-tenant-2")
		}
		return &http.Response{
			StatusCode: 200,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(codexMetadataStream)),
		}, nil
	})}

	// Both tenants share the same OAuth account and send the same hardcoded session_id="default".
	send := func(key string) {
		r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"alias","input":[{"role":"user","content":"hi"}],"stream":true}`))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("session_id", "default")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	}
	send(key1) // call 1 -> stores ts-tenant-1
	send(key2) // call 2 -> stores ts-tenant-2
	send(key1) // call 3 -> gateway restores ts-tenant-1 (not ts-tenant-2)
	send(key2) // call 4 -> gateway restores ts-tenant-2 (not ts-tenant-1)

	if seen[0].Get("session_id") == seen[1].Get("session_id") {
		t.Fatalf("shared account tenants must get distinct mapped session_ids, both got %q", seen[0].Get("session_id"))
	}
	if got := seen[2].Get(codexTurnStateHeader); got != "ts-tenant-1" {
		t.Fatalf("tenant 1 fallback turn-state = %q, want ts-tenant-1", got)
	}
	if got := seen[3].Get(codexTurnStateHeader); got != "ts-tenant-2" {
		t.Fatalf("tenant 2 fallback turn-state = %q, want ts-tenant-2", got)
	}
}

func TestCodexChatGatewayFallbackStickyHeadersAndPromptCacheKey(t *testing.T) {
	a, key1, _ := codexStickyTestApp(t)
	var seenHeaders []http.Header
	var seenBodies []map[string]any
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenHeaders = append(seenHeaders, r.Header.Clone())
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		seenBodies = append(seenBodies, body)
		hdr := http.Header{
			"Content-Type":       {"text/event-stream"},
			codexTurnStateHeader: {"ts-chat-shard-1"},
		}
		return &http.Response{
			StatusCode: 200,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(codexMetadataStream)),
		}, nil
	})}

	// Turn 1: plain /v1/chat/completions without session_id or prompt_cache_key.
	r1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"alias","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"}]}`))
	r1.Header.Set("Authorization", "Bearer "+key1)
	w1 := httptest.NewRecorder()
	a.routes().ServeHTTP(w1, r1)
	if w1.Code != 200 {
		t.Fatalf("turn 1 status=%d body=%s", w1.Code, w1.Body.String())
	}

	// Turn 2: appends assistant + next user message; digest prefix keeps opening anchor identical.
	r2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"alias","messages":[{"role":"system","content":"sys"},{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"user","content":"next"}]}`))
	r2.Header.Set("Authorization", "Bearer "+key1)
	w2 := httptest.NewRecorder()
	a.routes().ServeHTTP(w2, r2)
	if w2.Code != 200 {
		t.Fatalf("turn 2 status=%d body=%s", w2.Code, w2.Body.String())
	}

	sess1 := seenHeaders[0].Get("session_id")
	sess2 := seenHeaders[1].Get("session_id")
	if !codexUUIDPattern.MatchString(sess1) || sess1 != sess2 {
		t.Fatalf("expected stable UUID session_id across chat turns, got %q vs %q", sess1, sess2)
	}
	if seenBodies[0]["prompt_cache_key"] != sess1 || seenBodies[1]["prompt_cache_key"] != sess1 {
		t.Fatalf("expected injected prompt_cache_key=%q, got %#v / %#v", sess1, seenBodies[0]["prompt_cache_key"], seenBodies[1]["prompt_cache_key"])
	}
	if got := seenHeaders[1].Get(codexTurnStateHeader); got != "ts-chat-shard-1" {
		t.Fatalf("turn 2 expected gateway-restored turn-state ts-chat-shard-1, got %q", got)
	}
}

func TestCodexStickyDropsStaleTurnStateOnProviderFailoverAndRejectsInvalidHeaders(t *testing.T) {
	a := testApp(t)
	key := apiKey{ID: 7, OrgID: 1, Hash: "hash-7"}
	p1 := provider{ID: 10, Type: "oauth", Platform: "openai"}
	p2 := provider{ID: 20, Type: "oauth", Platform: "openai"}

	r := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	r = r.WithContext(context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, key))
	r.Header.Set("session_id", "sess-abc")
	r.Header.Set(codexTurnStateHeader, "ts-from-p1")

	// Save turn-state bound to provider 10.
	source := codexSessionSource(r, "", "")
	a.saveCodexTurnState(r.Context(), key, p1, source, "ts-from-p1")

	// On failover to provider 20, stale turn-state from provider 10 must be stripped
	// even if the client echoes an older turn-state value from provider 10.
	dst := make(http.Header)
	a.prepareCodexUpstreamHeaders(r.Context(), dst, r, p2, "", "")
	if got := dst.Get(codexTurnStateHeader); got != "" {
		t.Fatalf("expected stale turn-state stripped on failover, got %q", got)
	}
	rOlder := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	rOlder = rOlder.WithContext(context.WithValue(rOlder.Context(), gatewayAPIKeyRequestKey{}, key))
	rOlder.Header.Set("session_id", "sess-abc")
	rOlder.Header.Set(codexTurnStateHeader, "ts-older-from-p1")
	dstOlder := make(http.Header)
	a.prepareCodexUpstreamHeaders(rOlder.Context(), dstOlder, rOlder, p2, "", "")
	if got := dstOlder.Get(codexTurnStateHeader); got != "" {
		t.Fatalf("expected older stale turn-state stripped on failover, got %q", got)
	}

	// Control characters / header injection attempts must be ignored.
	bad := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	bad = bad.WithContext(context.WithValue(bad.Context(), gatewayAPIKeyRequestKey{}, key))
	bad.Header.Set(codexTurnStateHeader, "bad\r\nX-Injected: 1")
	dstBad := make(http.Header)
	a.prepareCodexUpstreamHeaders(bad.Context(), dstBad, bad, p1, "", "")
	if got := dstBad.Get(codexTurnStateHeader); got != "" {
		t.Fatalf("expected invalid header rejected, got %q", got)
	}
}

func TestCodexChatDigestSeparatesConcurrentSessionsSharingSystemPrompt(t *testing.T) {
	a, key1, _ := codexStickyTestApp(t)
	var seenHeaders []http.Header
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenHeaders = append(seenHeaders, r.Header.Clone())
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(codexMetadataStream)),
		}, nil
	})}

	send := func(body string) {
		r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key1)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	}

	send(`{"model":"alias","messages":[{"role":"system","content":"shared system prompt"},{"role":"user","content":"topic alpha"}]}`)
	send(`{"model":"alias","messages":[{"role":"system","content":"shared system prompt"},{"role":"user","content":"topic beta"}]}`)
	send(`{"model":"alias","messages":[{"role":"system","content":"shared system prompt"},{"role":"user","content":"topic alpha"},{"role":"assistant","content":"ok"},{"role":"user","content":"follow-up"}]}`)

	sessAlpha1 := seenHeaders[0].Get("session_id")
	sessBeta := seenHeaders[1].Get("session_id")
	sessAlpha2 := seenHeaders[2].Get("session_id")
	if sessAlpha1 == sessBeta {
		t.Fatalf("different user conversations sharing system prompt must not collide: both got %q", sessAlpha1)
	}
	if sessAlpha1 != sessAlpha2 {
		t.Fatalf("multi-turn conversation must keep stable session_id: %q vs %q", sessAlpha1, sessAlpha2)
	}
}

func TestCodexWebSocketCapturesAndReturnsHandshakeTurnState(t *testing.T) {
	a := testApp(t)
	key := apiKey{ID: 7, OrgID: 9, Hash: "hash-ws"}
	p := provider{ID: 1, Type: "oauth", Platform: "openai", AccessToken: "tok", AccountID: "acct-1"}

	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(codexTurnStateHeader, "ts-ws-handshake-1")
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		<-r.Context().Done()
	}))
	defer upstreamServer.Close()

	gatewayServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, key))
		headers := make(http.Header)
		sessionSource := a.prepareCodexUpstreamHeaders(r.Context(), headers, r, p, "", "")
		target := "ws" + strings.TrimPrefix(upstreamServer.URL, "http")
		a.bridgeWebSocketWithDialHook(w, r, target, headers, func(res *http.Response) {
			a.captureCodexTurnState(r.Context(), w, r, p, res, sessionSource, true)
		})
	}))
	defer gatewayServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(gatewayServer.URL, "http"), &websocket.DialOptions{
		HTTPHeader: http.Header{"session_id": {"ws-client-session-1"}},
	})
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.CloseNow()

	if got, want := resp.Header.Get(codexTurnStateHeader), wrapCodexTurnState(p.ID, "ts-ws-handshake-1"); got != want {
		t.Fatalf("downstream handshake %s = %q, want %q", codexTurnStateHeader, got, want)
	}
	stored, ok := a.loadCodexTurnState(ctx, key, "hdr_sess:ws-client-session-1")
	if !ok || stored.TurnState != "ts-ws-handshake-1" || stored.ProviderID != p.ID {
		t.Fatalf("expected stored turn-state from websocket handshake, got ok=%v entry=%+v", ok, stored)
	}
}

func TestCodexStickyDropsCrossProviderTurnStateAfterCacheExpiry(t *testing.T) {
	a := testApp(t)
	key := apiKey{ID: 7, OrgID: 1, Hash: "hash-expiry"}
	p1 := provider{ID: 10, Type: "oauth", Platform: "openai"}
	p2 := provider{ID: 20, Type: "oauth", Platform: "openai"}

	// No stored state (simulates TTL expiration or Redis flush): wrapped token still
	// carries provider 10 scope and must be dropped when routed to provider 20.
	r := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	r = r.WithContext(context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, key))
	r.Header.Set("session_id", "sess-expired")
	r.Header.Set(codexTurnStateHeader, wrapCodexTurnState(p1.ID, "ts-from-p1"))

	dstOther := make(http.Header)
	a.prepareCodexUpstreamHeaders(r.Context(), dstOther, r, p2, "", "")
	if got := dstOther.Get(codexTurnStateHeader); got != "" {
		t.Fatalf("expected cross-provider wrapped turn-state dropped after cache expiry, got %q", got)
	}

	// Same provider receives the unwrapped raw token.
	dstSame := make(http.Header)
	a.prepareCodexUpstreamHeaders(r.Context(), dstSame, r, p1, "", "")
	if got := dstSame.Get(codexTurnStateHeader); got != "ts-from-p1" {
		t.Fatalf("expected unwrapped turn-state on matching provider, got %q", got)
	}
}

func TestCodexStickyFallsBackToLocalStoreOnRedisFailure(t *testing.T) {
	a := testApp(t)
	// Point Redis client to a closed local port so every Redis call fails fast.
	a.redisClient = redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  0,
	})
	defer a.redisClient.Close()

	key := apiKey{ID: 9, OrgID: 2, Hash: "hash-redis-fail"}
	p := provider{ID: 15, Type: "oauth", Platform: "openai"}
	ctx := context.Background()

	a.saveCodexTurnState(ctx, key, p, "hdr_sess:redis-down", "ts-local-fallback")
	entry, ok := a.loadCodexTurnState(ctx, key, "hdr_sess:redis-down")
	if !ok || entry.TurnState != "ts-local-fallback" || entry.ProviderID != p.ID {
		t.Fatalf("expected local store fallback when Redis fails, got ok=%v entry=%+v", ok, entry)
	}

	// Wrapped client turn-state must validate statelessly without waiting on Redis.
	r := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	r = r.WithContext(context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, key))
	r.Header.Set("session_id", "redis-down")
	r.Header.Set(codexTurnStateHeader, wrapCodexTurnState(p.ID, "ts-fast-path"))
	dst := make(http.Header)
	start := time.Now()
	a.prepareCodexUpstreamHeaders(ctx, dst, r, p, "", "")
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("wrapped turn-state should skip Redis GET, took %v", elapsed)
	}
	if got := dst.Get(codexTurnStateHeader); got != "ts-fast-path" {
		t.Fatalf("expected unwrapped fast-path turn-state, got %q", got)
	}
}

func TestCodexCompactUsesDigestPrefixFallback(t *testing.T) {
	a, key1, _ := codexStickyTestApp(t)
	var seenHeaders []http.Header
	call := 0
	a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		call++
		seenHeaders = append(seenHeaders, r.Header.Clone())
		hdr := http.Header{
			"Content-Type":       {"text/event-stream"},
			codexTurnStateHeader: {"ts-before-compact"},
		}
		stream := codexMetadataStream
		if call == 2 {
			stream = "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_cmp\",\"output\":[{\"type\":\"compaction\",\"encrypted_content\":\"enc\"}],\"usage\":{\"input_tokens\":10,\"output_tokens\":2}}}\n\n"
		}
		return &http.Response{
			StatusCode: 200,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(stream)),
		}, nil
	})}

	// Turn 1: /v1/responses without explicit session headers stores turn-state under digest prefix.
	r1 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"alias","instructions":"sys","input":[{"role":"user","content":"start"}],"stream":true}`))
	r1.Header.Set("Authorization", "Bearer "+key1)
	w1 := httptest.NewRecorder()
	a.routes().ServeHTTP(w1, r1)
	if w1.Code != 200 {
		t.Fatalf("responses status=%d body=%s", w1.Code, w1.Body.String())
	}

	// Turn 2: /v1/responses/compact without explicit session headers reuses same session_id and turn-state.
	r2 := httptest.NewRequest(http.MethodPost, "/v1/responses/compact", strings.NewReader(`{"model":"alias","instructions":"sys","input":[{"role":"user","content":"start"},{"role":"assistant","content":"reply"}]}`))
	r2.Header.Set("Authorization", "Bearer "+key1)
	w2 := httptest.NewRecorder()
	a.routes().ServeHTTP(w2, r2)
	if w2.Code != 200 {
		t.Fatalf("compact status=%d body=%s", w2.Code, w2.Body.String())
	}

	if seenHeaders[0].Get("session_id") == "" || seenHeaders[0].Get("session_id") != seenHeaders[1].Get("session_id") {
		t.Fatalf("compact must reuse digest session_id: %q vs %q", seenHeaders[0].Get("session_id"), seenHeaders[1].Get("session_id"))
	}
	if got := seenHeaders[1].Get(codexTurnStateHeader); got != "ts-before-compact" {
		t.Fatalf("compact expected restored turn-state ts-before-compact, got %q", got)
	}
}
