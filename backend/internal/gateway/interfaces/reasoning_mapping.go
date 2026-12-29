package interfaces

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	gatewayinfra "bosapi/backend/internal/gateway/infrastructure"
	"bosapi/backend/internal/platform/logging"
)

func normalizedReasoningEffort(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return value
	}
	return ""
}

func mappedReasoningEffort(p provider, effort string) string {
	key := normalizedReasoningEffort(effort)
	if key == "" {
		return effort
	}
	mappings, _ := p.Capabilities["reasoning_effort_mappings"].(map[string]any)
	for source, value := range mappings {
		if normalizedReasoningEffort(source) == key {
			target, _ := value.(string)
			if mapped := normalizedReasoningEffort(target); mapped != "" {
				return mapped
			}
		}
	}
	return effort
}

// Resolve aliases before calling this helper. The channel mapping takes
// precedence over the caller's value, then the upstream model constrains it.
func (a *app) resolveModelReasoningEffort(ctx context.Context, p provider, model, effort string) string {
	if effort == "" {
		return effort
	}
	effort = mappedReasoningEffort(p, effort)
	config, err := gatewayinfra.NewModelCatalogRepository(a.database).ModelEfforts(ctx, uint64(p.ID), model)
	if err != nil {
		logging.Printf(ctx, "WARN", "gateway.reasoning_effort.lookup_failed", "provider_id=%d error_type=%T", p.ID, err)
		return effort
	}
	if len(config.Efforts) == 0 || len(config.Efforts) > 8 {
		return effort
	}
	for i, allowed := range config.Efforts {
		config.Efforts[i] = normalizedReasoningEffort(allowed)
		if config.Efforts[i] == "" {
			return effort
		}
	}
	requested := normalizedReasoningEffort(effort)
	if slices.Contains(config.Efforts, requested) {
		return requested
	}
	fallback := normalizedReasoningEffort(config.Default)
	if !slices.Contains(config.Efforts, fallback) {
		return effort
	}
	if requested == "" {
		requested = "unknown"
	}
	logging.Printf(ctx, "INFO", "gateway.reasoning_effort.default_fallback", "provider_id=%d requested_effort=%s configured_effort=%s", p.ID, requested, fallback)
	return fallback
}

// Leave the original request intact unless an explicit effort changes.
func (a *app) rewriteChatReasoningEffort(ctx context.Context, p provider, payload []byte) []byte {
	if a.database == nil && p.Capabilities["reasoning_effort_mappings"] == nil {
		return payload
	}
	var probe struct {
		Model  string `json:"model"`
		Effort string `json:"reasoning_effort"`
	}
	if json.Unmarshal(payload, &probe) != nil || probe.Effort == "" {
		return payload
	}
	resolved := a.resolveModelReasoningEffort(ctx, p, probe.Model, probe.Effort)
	if resolved == probe.Effort {
		return payload
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return payload
	}
	fields["reasoning_effort"], _ = json.Marshal(resolved)
	rewritten, err := json.Marshal(fields)
	if err != nil {
		return payload
	}
	return rewritten
}
