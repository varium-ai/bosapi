package interfaces

import (
	"context"
	"encoding/json"
	"fmt"

	gatewayinfra "bosapi/backend/internal/gateway/infrastructure"
	"bosapi/backend/internal/platform/logging"
	"bosapi/backend/internal/platform/reasoningmapping"
)

// mapAnthropicReasoningEffort converts the OpenAI Chat reasoning_effort hint
// into the selected Claude model's configured Anthropic thinking control. The
// configured per-effort budget table wins; otherwise the adaptive effort
// extension is used. Caller-supplied explicit thinking remains authoritative.
func (a *app) mapAnthropicReasoningEffort(ctx context.Context, p provider, payload []byte) ([]byte, error) {
	if p.APIFormat != "anthropic_messages" {
		return payload, nil
	}
	var probe struct {
		Model               string          `json:"model"`
		ReasoningEffort     json.RawMessage `json:"reasoning_effort"`
		Thinking            json.RawMessage `json:"thinking"`
		OutputConfig        json.RawMessage `json:"output_config"`
		MaxTokens           json.RawMessage `json:"max_tokens"`
		MaxCompletionTokens json.RawMessage `json:"max_completion_tokens"`
	}
	if json.Unmarshal(payload, &probe) != nil {
		return payload, nil
	}
	if len(probe.ReasoningEffort) == 0 {
		return payload, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return payload, nil
	}
	if string(probe.ReasoningEffort) == "null" {
		delete(fields, "reasoning_effort")
		return json.Marshal(fields)
	}
	if len(probe.Thinking) > 0 || len(probe.OutputConfig) > 0 {
		return nil, &gatewayinfra.ConversionError{
			Field:  "reasoning_effort",
			Reason: "conflicts with explicit thinking or output_config",
		}
	}
	var effort string
	if json.Unmarshal(probe.ReasoningEffort, &effort) != nil {
		// Let the bounded protocol parser report the precise shape error.
		return payload, nil
	}
	effort = mappedReasoningEffort(p, effort)
	model := probe.Model
	if mapped := p.ModelMapping[model]; mapped != "" {
		model = mapped
	}
	var capabilities map[string]any
	if a.database != nil {
		var err error
		capabilities, err = gatewayinfra.NewModelCatalogRepository(a.database).ModelCapabilities(ctx, uint64(p.ID), model)
		if err != nil {
			logging.Printf(ctx, "WARN", "gateway.reasoning_effort.lookup_failed", "provider_id=%d model=%s err=%v", p.ID, model, err)
		}
	}
	if capabilities != nil {
		if config, err := reasoningmapping.ParseModelEfforts(capabilities); err == nil && config.Present {
			if resolved, allowed := reasoningmapping.ResolveConfiguredEffort(effort, config); allowed {
				effort = resolved
			}
		}
	}
	// Unknown hints still enable adaptive thinking, but the conservative
	// Anthropic effort hint is high.
	if !reasoningmapping.IsValidEffort(effort) {
		effort = "high"
	}
	budgets, hasBudgets, err := reasoningmapping.ParseAnthropicThinkingBudgets(capabilities)
	if err != nil {
		logging.Printf(ctx, "WARN", "gateway.anthropic_thinking_budgets_invalid", "provider_id=%d model=%s err=%v", p.ID, model, err)
	}
	maxTokens := anthropicMaxTokens(probe.MaxTokens, probe.MaxCompletionTokens)
	plan, err := gatewayinfra.PlanAnthropicThinking(effort, budgets, hasBudgets, maxTokens)
	if err != nil {
		return nil, &gatewayinfra.ConversionError{Field: "reasoning_effort", Reason: err.Error()}
	}
	delete(fields, "reasoning_effort")
	if plan.Thinking != nil {
		encoded, err := json.Marshal(plan.Thinking)
		if err != nil {
			return nil, err
		}
		fields["thinking"] = encoded
	}
	if plan.Effort != "" {
		encoded, err := json.Marshal(map[string]any{"effort": plan.Effort})
		if err != nil {
			return nil, err
		}
		fields["output_config"] = encoded
	}
	if plan.Thinking != nil {
		detail := "adaptive"
		if budget, ok := plan.Thinking["budget_tokens"].(int64); ok {
			detail = fmt.Sprintf("budget_tokens=%d", budget)
		}
		logging.Printf(ctx, "INFO", "gateway.anthropic_reasoning_effort_mapped", "provider_id=%d model=%s effort=%s thinking=%s", p.ID, model, effort, detail)
	}
	return json.Marshal(fields)
}

func anthropicMaxTokens(maxTokens, maxCompletionTokens json.RawMessage) *int64 {
	if len(maxTokens) > 0 {
		var value int64
		if json.Unmarshal(maxTokens, &value) == nil {
			return &value
		}
		return nil
	}
	if len(maxCompletionTokens) > 0 {
		var value int64
		if json.Unmarshal(maxCompletionTokens, &value) == nil {
			return &value
		}
	}
	return nil
}
