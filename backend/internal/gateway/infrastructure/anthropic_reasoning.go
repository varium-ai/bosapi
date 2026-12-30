package infrastructure

import (
	"fmt"
)

// minimumAnthropicThinkingBudget matches Anthropic's documented minimum for
// enabled thinking.
const minimumAnthropicThinkingBudget = 1024

// defaultAnthropicMaxTokens matches the Messages relay default output limit.
const defaultAnthropicMaxTokens = int64(4096)

// AnthropicThinkingPlan is the protocol-specific replacement for an OpenAI
// Chat reasoning_effort value.
type AnthropicThinkingPlan struct {
	Thinking map[string]any
	Effort   string
}

// PlanAnthropicThinking maps reasoning effort to Anthropic Messages. It keeps
// the caller's valid effort for output_config and falls back to high when the
// value is unrecognized. A budget configured for the exact effort uses enabled
// thinking; every other effort uses adaptive thinking. Zero disables thinking
// only when explicitly configured for that effort. When a configured budget
// meets or exceeds the caller output limit, the budget is capped below it; the
// caller's max_tokens is never changed.
func PlanAnthropicThinking(effort string, budgets map[string]int64, hasBudgets bool, maxTokens *int64) (AnthropicThinkingPlan, error) {
	plan := AnthropicThinkingPlan{Effort: effort}
	if effort == "none" {
		plan.Effort = ""
		return plan, nil
	}
	if hasBudgets {
		if budget, configured := budgets[effort]; configured {
			if budget == 0 {
				plan.Effort = ""
				return plan, nil
			}
			if budget < minimumAnthropicThinkingBudget {
				return plan, fmt.Errorf("Anthropic thinking requires a budget of at least 1024 tokens")
			}
			limit := defaultAnthropicMaxTokens
			if maxTokens != nil {
				limit = *maxTokens
			}
			if budget >= limit {
				budget = limit - 1
			}
			if budget < minimumAnthropicThinkingBudget {
				return plan, fmt.Errorf("max_tokens must be greater than %d tokens to enable thinking", minimumAnthropicThinkingBudget)
			}
			plan.Thinking = map[string]any{"type": "enabled", "budget_tokens": budget}
			return plan, nil
		}
	}
	plan.Thinking = map[string]any{"type": "adaptive"}
	if !isValidAnthropicEffortHint(effort) {
		plan.Effort = "high"
	}
	return plan, nil
}

func isValidAnthropicEffortHint(effort string) bool {
	switch effort {
	case "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return true
	default:
		return false
	}
}
