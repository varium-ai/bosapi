package interfaces

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bosapi/backend/internal/platform/errorcode"
)

func TestRealtimeReconnectDoesNotDuplicateUsageStatistics(t *testing.T) {
	for _, organizationQuota := range []bool{false, true} {
		t.Run(fmt.Sprint(organizationQuota), func(t *testing.T) {
			a, repo, secret := newQuotaTestApp(t, true, nil, nil)
			a.usageQueue = make(chan usageEvent, 8)
			if organizationQuota {
				a.organizationQuota = &organizationQuotaStub{allowed: true}
			}
			r := realtimeAccountingRequest(secret)
			for range 2 {
				if !a.settleRealtimeFrame(r, a.data.Providers[0], newRealtimeUsageTracker(), realtimeTerminal("replayed", "model")) {
					t.Fatal("settlement failed")
				}
			}
			if len(repo.records) != 1 || len(a.usageQueue) != 1 {
				t.Fatalf("ledger=%d statistics=%d; want one of each", len(repo.records), len(a.usageQueue))
			}
			a.processUsageEvent(<-a.usageQueue)
			stats := a.data.Usage[digest(secret)]
			if stats.Requests != 1 || stats.InputTokens+stats.OutputTokens != 101000 || math.Abs(stats.Cost-repo.records[0].CostAmount) > 1e-9 {
				t.Fatalf("statistics disagree with ledger: stats=%+v record=%+v", stats, repo.records[0])
			}
		})
	}
}

func TestSSEUsageRequiresProtocolTermination(t *testing.T) {
	for _, tc := range []struct {
		name, frames, terminal string
	}{
		{"anthropic", "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10}}}\n\n", "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":0}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"},
		{"responses", "data: {\"type\":\"response.created\",\"response\":{\"usage\":{\"input_tokens\":10}}}\n\n", "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":10}}}\n\n"},
		{"chat", "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10}}\n\n", "data: [DONE]\n\n"},
		{"gemini", "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}]}}],\"usageMetadata\":{\"promptTokenCount\":10}}\n\n", "data: {\"candidates\":[{\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":10}}\n\n"},
	} {
		for _, complete := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/complete=%t", tc.name, complete), func(t *testing.T) {
				a, repo, secret := newQuotaTestApp(t, true, nil, nil)
				r := realtimeAccountingRequest(secret)
				state := &usageMetricsState{}
				r = r.WithContext(context.WithValue(r.Context(), gatewayUsageStateContextKey{}, state))
				body := tc.frames
				if complete {
					body += tc.terminal
				}
				a.forwardInspectedBody(httptest.NewRecorder(), r, strings.NewReader(body), http.StatusOK, "text/event-stream")
				a.recordRequest(r, a.data.Providers[0], http.StatusOK, time.Second, "")
				if len(repo.records) != 1 {
					t.Fatalf("records=%d", len(repo.records))
				}
				want, reason := "incomplete", "missing_terminal_event"
				if complete {
					want, reason = "observed", ""
				}
				got := repo.records[0]
				if got.UsageStatus != want || got.UsageError != reason || got.InputTokens != 10 {
					t.Fatalf("usage=%+v; want %s/%s with 10 input tokens", got, want, reason)
				}
			})
		}
	}
}

func TestRealtimeDoneUsesResponseStatus(t *testing.T) {
	for _, status := range []string{"failed", "cancelled", "canceled", "completed"} {
		t.Run(status, func(t *testing.T) {
			a, repo, secret := newQuotaTestApp(t, true, nil, nil)
			a.usageQueue = make(chan usageEvent, 1)
			payload := fmt.Sprintf(`{"type":"response.done","response":{"id":"done","status":%q,"usage":{"input_tokens":10,"output_tokens":2}}}`, status)
			if !a.settleRealtimeFrame(realtimeAccountingRequest(secret), a.data.Providers[0], newRealtimeUsageTracker(), []byte(payload)) {
				t.Fatal("settlement failed")
			}
			wantStatus, wantCode := uint16(http.StatusBadGateway), string(errorcode.UpstreamError)
			if status == "completed" {
				wantStatus, wantCode = http.StatusOK, ""
			}
			if len(repo.records) != 1 || repo.records[0].StatusCode != wantStatus || repo.records[0].ErrorCode != wantCode {
				t.Fatalf("records=%+v; want %d/%s", repo.records, wantStatus, wantCode)
			}
			event := <-a.usageQueue
			if event.Status != int(wantStatus) || string(event.ErrorCode) != wantCode {
				t.Fatalf("queued result differs from ledger: %+v", event)
			}
			a.processUsageEvent(event)
			stats := a.data.Usage[digest(secret)]
			if status != "completed" && (stats.Successes != 0 || stats.Errors != 1) {
				t.Fatalf("failed response counted as success: %+v", stats)
			}
		})
	}
}

func TestSSECompletionUsesProtocolSpecificTerminal(t *testing.T) {
	for _, wire := range []string{
		"event: message_start\ndata: {\"message\":{\"usage\":{\"input_tokens\":10}}}\n\ndata: [DONE]\n\n",
		"data: {\"type\":\"response.created\",\"response\":{\"usage\":{\"input_tokens\":10}}}\n\ndata: [DONE]\n\n",
	} {
		state := &usageMetricsState{}
		// Split every CRLF and JSON token boundary across successive reads.
		for _, b := range []byte(strings.ReplaceAll(wire, "\n", "\r\n")) {
			observeSSEUsage(state, []byte{b}, false)
		}
		observeSSEUsage(state, nil, true)
		if state.usageError != "missing_terminal_event" || state.metrics.InputTokens != 10 {
			t.Fatalf("generic sentinel completed %s: %+v", state.streamProtocol, state)
		}
	}
	state := &usageMetricsState{}
	observeSSEUsage(state, []byte("data: invalid\n\ndata: [DONE]\n\n"), true)
	if state.usageError != "invalid_sse_json" {
		t.Fatalf("terminal marker cleared parser error: %s", state.usageError)
	}
}
