package interfaces

import (
	"fmt"
	"net/http"
	"strings"

	"bosapi/backend/internal/platform/logging"
)

// Keep only explicit diagnostic fields. Never serialize the response, output,
// request input, or arbitrary nested error objects into logs or client errors.
func codexStreamFailure(r *http.Request, frame int, kind string, event map[string]any) error {
	p, _ := r.Context().Value(gatewayProviderRequestKey{}).(provider)
	response, _ := event["response"].(map[string]any)
	details, _ := event["error"].(map[string]any)
	if details == nil {
		details, _ = response["error"].(map[string]any)
	}
	if details == nil && kind == "error" {
		// Responses error events may carry code/message at the top level.
		details = event
	}
	clean := func(value any, limit int) string {
		text, _ := value.(string)
		if secret := requestSecret(r); secret != "" {
			text = strings.ReplaceAll(text, secret, "[REDACTED]")
		}
		return logging.Sanitize(safeUpstreamDiagnostic(text, p), limit)
	}
	incomplete, _ := response["incomplete_details"].(map[string]any)
	summary := fmt.Sprintf("stream_frame=%d stream_event=%q upstream_response_status=%q upstream_error_code=%q upstream_error_type=%q upstream_incomplete_reason=%q",
		frame, kind, clean(response["status"], 96), clean(details["code"], 96), clean(details["type"], 96), clean(incomplete["reason"], 96))
	// Persist the structural evidence with both failure and completion records.
	if state, _ := r.Context().Value(gatewayDiagnosticKey{}).(*gatewayDiagnosticState); state != nil {
		state.mu.Lock()
		state.stream = summary
		state.mu.Unlock()
	}
	// The bounded, redacted message has its own event so completion metadata
	// cannot truncate it. Provider text must never be returned to the caller.
	logging.Printf(r.Context(), "ERROR", "gateway.upstream.stream_failed", "provider_id=%d %s upstream_error_message=%q",
		p.ID, summary, clean(details["message"], 512))
	return &upstreamStreamFailure{kind: kind}
}
