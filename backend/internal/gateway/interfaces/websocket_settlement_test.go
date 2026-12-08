package interfaces

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bosapi/backend/internal/platform/errorcode"
	"github.com/coder/websocket"
)

func realtimeAccountingRequest(secret string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/responses?model=initial", nil)
	r.Header.Set("Authorization", "Bearer "+secret)
	ctx := context.WithValue(r.Context(), gatewayAPIKeyRequestKey{}, apiKey{ID: 7, OrgID: 2, Hash: digest(secret)})
	ctx = context.WithValue(ctx, gatewayPersistentKeyRequestKey{}, true)
	ctx = context.WithValue(ctx, gatewayUsageStateContextKey{}, &usageMetricsState{realtimeSettled: true})
	return r.WithContext(ctx)
}

func realtimeTerminal(id, model string) []byte {
	return []byte(fmt.Sprintf(`{"type":"response.completed","response":{"id":%q,"model":%q,"usage":{"input_tokens":100000,"output_tokens":1000,"input_tokens_details":{"cached_tokens":90000,"cache_write_tokens":5000}}}}`, id, model))
}

func TestRealtimeSettlementPerResponseIdentityModelAndDay(t *testing.T) {
	a, repo, secret := newQuotaTestApp(t, true, nil, nil)
	r := realtimeAccountingRequest(secret)
	tracker := newRealtimeUsageTracker()
	at := time.Date(2026, 12, 8, 23, 59, 59, 0, time.UTC)
	tracker.now = func() time.Time { return at }
	p := a.data.Providers[0]
	for i, model := range []string{"first", "second"} {
		id := fmt.Sprintf("resp_%d", i)
		if !a.settleRealtimeFrame(r, p, tracker, realtimeTerminal(id, model)) {
			t.Fatal("settlement stopped")
		}
		at = at.Add(2 * time.Second)
	}
	// Duplicate terminal types and reconnects share the same ledger receipt.
	duplicate := strings.Replace(string(realtimeTerminal("resp_0", "first")), "response.completed", "response.done", 1)
	if !a.settleRealtimeFrame(r, p, tracker, []byte(duplicate)) {
		t.Fatal("duplicate stopped")
	}
	if !a.settleRealtimeFrame(r, p, newRealtimeUsageTracker(), realtimeTerminal("resp_0", "first")) {
		t.Fatal("reconnect stopped")
	}
	// Connection close must not create an additional aggregate charge.
	a.recordRequest(r, p, 200, time.Second, errorcode.Code(""))
	if len(repo.records) != 2 || repo.key.QuotaUsedTokens != 202000 {
		t.Fatalf("records=%+v used=%d", repo.records, repo.key.QuotaUsedTokens)
	}
	if repo.records[0].Model != "first" || repo.records[1].Model != "second" || repo.records[0].CreatedAt.Day() != 8 || repo.records[1].CreatedAt.Day() != 9 {
		t.Fatalf("attribution=%+v", repo.records)
	}
	for _, record := range repo.records {
		if record.CacheReadTokens != 90000 || record.CacheWriteTokens != 5000 || !record.CacheReadObserved || !record.CacheWriteObserved {
			t.Fatalf("usage=%+v", record)
		}
	}
}

func TestRealtimeSettlementFailureRetainsIdentityForRetry(t *testing.T) {
	a, repo, secret := newQuotaTestApp(t, true, nil, nil)
	r := realtimeAccountingRequest(secret)
	admission := &quotaAdmission{}
	r = r.WithContext(context.WithValue(r.Context(), gatewayQuotaAdmissionRequestKey{}, admission))
	repo.chargeErr = errors.New("database unavailable")
	if a.settleRealtimeFrame(r, a.data.Providers[0], newRealtimeUsageTracker(), realtimeTerminal("retry", "model")) {
		t.Fatal("failed settlement must stop new turns")
	}
	if admission.pending == nil {
		t.Fatal("missing retry receipt")
	}
	identity := admission.pending.UsageID
	repo.chargeErr = nil
	if err := a.settleGatewayQuota(*admission.pending); err != nil {
		t.Fatal(err)
	}
	if !a.settleRealtimeFrame(r, a.data.Providers[0], newRealtimeUsageTracker(), realtimeTerminal("retry", "model")) {
		t.Fatal("replay stopped")
	}
	if len(repo.records) != 1 || repo.records[0].UsageID != identity || repo.key.QuotaUsedTokens != 101000 {
		t.Fatalf("retry changed charge: %+v", repo.records)
	}
}

func TestRealtimeSocketPersistsBeforeConnectionClose(t *testing.T) {
	a, repo, secret := newQuotaTestApp(t, true, nil, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for i := 0; i < 2; i++ {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
			if err := conn.Write(r.Context(), websocket.MessageText, realtimeTerminal(fmt.Sprint(i), fmt.Sprint(i))); err != nil {
				return
			}
		}
		_, _, _ = conn.Read(r.Context())
	}))
	defer upstream.Close()
	done := make(chan struct{})
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		request := realtimeAccountingRequest(secret)
		r = r.WithContext(request.Context())
		r.Header.Set("Authorization", request.Header.Get("Authorization"))
		a.bridgeWebSocket(w, withGatewayProvider(r, a.data.Providers[0]), strings.Replace(upstream.URL, "http://", "ws://", 1), nil)
		a.recordRequest(r, a.data.Providers[0], 200, time.Second, errorcode.Code(""))
	}))
	defer gateway.Close()
	conn, _, err := websocket.Dial(ctx, strings.Replace(gateway.URL, "http://", "ws://", 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	for i := 0; i < 2; i++ {
		if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"response.create"}`)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := conn.Read(ctx); err != nil {
			t.Fatal(err)
		}
		repo.mu.Lock()
		count := len(repo.records)
		repo.mu.Unlock()
		if count != i+1 {
			t.Fatalf("open socket records=%d want=%d", count, i+1)
		}
	}
	_ = conn.CloseNow()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("bridge did not close")
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	if len(repo.records) != 2 {
		t.Fatalf("close double counted: %+v", repo.records)
	}
}

func TestRealtimeLocalReplayReceiptsSurviveReload(t *testing.T) {
	a, _, secret := newQuotaTestApp(t, false, nil, nil)
	a.usageQueue = make(chan usageEvent, 8)
	r := realtimeAccountingRequest(secret)
	r = r.WithContext(context.WithValue(r.Context(), gatewayPersistentKeyRequestKey{}, false))
	p := a.data.Providers[0]
	if !a.settleRealtimeFrame(r, p, newRealtimeUsageTracker(), realtimeTerminal("local", "model")) {
		t.Fatal("settlement failed")
	}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	if !a.settleRealtimeFrame(r, p, newRealtimeUsageTracker(), realtimeTerminal("local", "model")) {
		t.Fatal("replay failed")
	}
	a.mu.Lock()
	used := a.data.Keys[0].QuotaUsedTokens
	a.mu.Unlock()
	if used != 101000 || len(a.usageQueue) != 1 {
		t.Fatalf("local replay double counted: tokens=%d queue=%d", used, len(a.usageQueue))
	}
}

func TestRealtimeQuotaSeesPreviousTurnCharges(t *testing.T) {
	a, repo, secret := newQuotaTestApp(t, true, int64Ptr(101000), nil)
	r := realtimeAccountingRequest(secret)
	if code := a.realtimeQuotaCode(r); code != "" {
		t.Fatalf("initial admission=%s", code)
	}
	if !a.settleRealtimeFrame(r, a.data.Providers[0], newRealtimeUsageTracker(), realtimeTerminal("quota", "model")) {
		t.Fatal("settlement failed")
	}
	if repo.key.QuotaUsedTokens != 101000 || a.realtimeQuotaCode(r) != errorcode.QuotaExceeded {
		t.Fatalf("quota was not exhausted: %+v", repo.key)
	}
}

func TestRealtimeSettlementUsesEachRequestedModel(t *testing.T) {
	a, repo, secret := newQuotaTestApp(t, true, nil, nil)
	tracker := newRealtimeUsageTracker()
	r := realtimeAccountingRequest(secret)
	for i, model := range []string{"alias_first", "alias_second"} {
		if !tracker.rememberRequest([]byte(fmt.Sprintf(`{"type":"response.create","response":{"model":%q}}`, model))) {
			t.Fatal("request refused")
		}
		terminal := realtimeTerminal(fmt.Sprint(i), "upstream-model")
		if !a.settleRealtimeFrame(r, a.data.Providers[0], tracker, terminal) {
			t.Fatal("settlement stopped")
		}
	}
	if len(repo.records) != 2 || repo.records[0].Model != "alias_first" || repo.records[1].Model != "alias_second" {
		t.Fatalf("requested model attribution=%+v", repo.records)
	}
}
