package interfaces

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"bosapi/backend/internal/platform/errorcode"
)

func TestUpstreamErrorClassification(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	timedOut, cancelTimeout := context.WithCancelCause(context.Background())
	cancelTimeout(context.DeadlineExceeded)
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		err    error
		code   errorcode.Code
		status int
	}{
		{"canceled error", context.Background(), context.Canceled, errorcode.ClientDisconnected, 502},
		{"wrapped cancellation", context.Background(), &url.Error{Op: "Post", URL: "https://example.com", Err: context.Canceled}, errorcode.ClientDisconnected, 502},
		{"canceled request", canceled, errors.New("connection closed"), errorcode.ClientDisconnected, 502},
		{"deadline", context.Background(), context.DeadlineExceeded, errorcode.UpstreamTimeout, 504},
		{"deadline cancellation cause", timedOut, context.Canceled, errorcode.UpstreamTimeout, 504},
		{"network timeout", context.Background(), &net.DNSError{Err: "timeout", IsTimeout: true}, errorcode.UpstreamTimeout, 504},
		{"transport failure", context.Background(), errors.New("connection refused"), errorcode.ProviderUnavailable, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := upstreamErrorCode(tc.ctx, tc.err); code != tc.code {
				t.Fatalf("code=%s want=%s", code, tc.code)
			}
			if status := upstreamErrorStatus(tc.ctx, tc.err); status != tc.status {
				t.Fatalf("status=%d want=%d", status, tc.status)
			}
		})
	}
}

func TestHeaderCancellationLogsAndUsageAgree(t *testing.T) {
	for _, target := range []string{"openai_chat", "anthropic_messages"} {
		for _, stream := range []bool{false, true} {
			name := target + "/json"
			if stream {
				name = target + "/stream"
			}
			t.Run(name, func(t *testing.T) {
				logs := captureUpstreamLogs(t)
				a, key := crossTestApp(t, target)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				calls := 0
				a.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					cancel()
					return nil, r.Context().Err()
				})}
				payload := crossChatRequest
				if stream {
					payload = strings.Replace(payload, `"model":`, `"stream":true,"model":`, 1)
				}
				r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload)).WithContext(ctx)
				r.Header.Set("Authorization", "Bearer "+key)
				w := httptest.NewRecorder()
				a.routes().ServeHTTP(w, r)
				if calls != 1 || w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "client_disconnected") {
					t.Fatalf("calls=%d status=%d body=%s", calls, w.Code, w.Body.String())
				}
				line := completedDiagnostic(t, logs.String())
				if !strings.Contains(line, "level=WARN") || !strings.Contains(line, "error_code=client_disconnected") || strings.Contains(line, "provider_unavailable") {
					t.Fatalf("cancellation misclassified: %s", line)
				}
				select {
				case event := <-a.usageQueue:
					if event.ErrorCode != errorcode.ClientDisconnected || event.Status != http.StatusBadGateway {
						t.Fatalf("usage and completion differ: usage=%+v log=%s", event, line)
					}
				default:
					t.Fatal("missing usage event")
				}
			})
		}
	}
}
