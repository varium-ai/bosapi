package interfaces

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"bosapi/backend/internal/platform/errorcode"
	"bosapi/backend/internal/platform/logging"
)

type realtimeResponseUsage struct {
	state   usageMetricsState
	started time.Time
}

// This tracker is owned by the upstream reader under toolMu. The ledger's
// receipt identity additionally deduplicates terminal events across connections.
type realtimeRequestUsage struct {
	model   string
	started time.Time
}

type realtimeUsageTracker struct {
	pending      []realtimeRequestUsage
	sessionModel string
	active       map[string]*realtimeResponseUsage
	settled      map[string]struct{}
	now          func() time.Time
}

func newRealtimeUsageTracker() *realtimeUsageTracker {
	return &realtimeUsageTracker{active: make(map[string]*realtimeResponseUsage), settled: make(map[string]struct{}), now: time.Now}
}

func (a *app) settleRealtimeFrame(r *http.Request, p provider, tracker *realtimeUsageTracker, payload []byte) bool {
	var value map[string]any
	if json.Unmarshal(payload, &value) != nil {
		return true
	}
	eventType, _ := value["type"].(string)
	response, _ := value["response"].(map[string]any)
	id, _ := response["id"].(string)
	if id == "" {
		id, _ = value["response_id"].(string)
	}
	terminal := usageEventIsTerminal(eventType) && eventType != "error"
	if id == "" {
		// Session/error frames carry no billable response. A malformed terminal is
		// observable, rather than inventing an upstream identity or a zero charge.
		if terminal {
			logging.Printf(r.Context(), "ERROR", "gateway.usage.observation", "transport=websocket usage_status=missing reason=missing_response_id")
		}
		return !terminal
	}
	if _, done := tracker.settled[id]; done {
		return true
	}
	turn := tracker.active[id]
	if turn == nil {
		if len(tracker.active) >= 128 {
			return false
		}
		turn = &realtimeResponseUsage{started: tracker.now()}
		if len(tracker.pending) > 0 {
			request := tracker.pending[0]
			tracker.pending = tracker.pending[1:]
			turn.started = request.started
			turn.state.model = request.model
		}
		tracker.active[id] = turn
	}
	if model := usageModel(value); model != "" && turn.state.model == "" {
		turn.state.model = model
	}
	observeUsageValue(&turn.state, value, eventType)
	if !terminal {
		return true
	}
	at := tracker.now().UTC()
	key, _ := r.Context().Value(gatewayAPIKeyRequestKey{}).(apiKey)
	scope := fmt.Sprintf("%d:%d", key.OrgID, key.ID)
	persistent, _ := r.Context().Value(gatewayPersistentKeyRequestKey{}).(bool)
	if !persistent {
		scope += ":" + key.Hash
	}
	identity := digest(fmt.Sprintf("%s:%d:%s", scope, p.ID, id))
	turn.state.metrics.Realtime = true
	turn.state.settlement = &realtimeSettlement{RequestID: "ws_" + identity, UsageID: "response_" + identity[:32], Model: turn.state.model, At: at}
	if !extractUsage(value).Known {
		turn.state.usageError = "missing_terminal_usage"
	}
	status, code := http.StatusOK, errorcode.Code("")
	responseStatus, _ := response["status"].(string)
	if eventType == "response.failed" || eventType == "response.cancelled" || eventType == "response.canceled" ||
		responseStatus == "failed" || responseStatus == "cancelled" || responseStatus == "canceled" {
		status, code = http.StatusBadGateway, errorcode.UpstreamError
	}
	ctx := context.WithValue(r.Context(), gatewayUsageStateContextKey{}, &turn.state)
	// A socket-wide first-token timer cannot describe later responses.
	ctx = context.WithValue(ctx, gatewayFirstTokenKey{}, (*firstTokenTiming)(nil))
	a.recordRequest(r.Clone(ctx), p, status, at.Sub(turn.started), code)
	tracker.settled[id] = struct{}{}
	delete(tracker.active, id)
	return !turn.state.settlementFailed
}

func (tracker *realtimeUsageTracker) close(r *http.Request) {
	for range tracker.active {
		logging.Printf(r.Context(), "WARN", "gateway.usage.observation", "transport=websocket usage_status=incomplete reason=missing_terminal_event")
	}
}

// An open socket must see charges from preceding turns before admitting more
// work. Tenant/key changes require a new connection and routing admission.
func (a *app) realtimeQuotaCode(r *http.Request) errorcode.Code {
	original, _ := r.Context().Value(gatewayAPIKeyRequestKey{}).(apiKey)
	key, found, persistent := a.authenticatedKeyWithSource(r)
	expectedPersistent, _ := r.Context().Value(gatewayPersistentKeyRequestKey{}).(bool)
	if !found || persistent != expectedPersistent || key.ID != original.ID || key.OrgID != original.OrgID {
		return errorcode.Unauthorized
	}
	if gatewayQuotaDenial(key, time.Now()) != nil {
		return errorcode.QuotaExceeded
	}
	if a.organizationQuota != nil && key.OrgID > 0 {
		allowed, _, err := a.organizationQuota.Check(r.Context(), uint64(key.OrgID), time.Now())
		if err != nil {
			return errorcode.QuotaAccountingUnavailable
		}
		if !allowed {
			return errorcode.QuotaExceeded
		}
	}
	return ""
}

func (tracker *realtimeUsageTracker) rememberRequest(payload []byte) bool {
	var value map[string]any
	if json.Unmarshal(payload, &value) != nil {
		return true
	}
	kind, _ := value["type"].(string)
	model := usageModel(value)
	if kind == "session.update" && model != "" {
		tracker.sessionModel = model
	}
	if kind != "response.create" {
		return true
	}
	if len(tracker.pending) >= 128 || len(tracker.settled) >= 4096 {
		return false
	}
	if model == "" {
		model = tracker.sessionModel
	}
	tracker.pending = append(tracker.pending, realtimeRequestUsage{model: model, started: tracker.now()})
	return true
}
