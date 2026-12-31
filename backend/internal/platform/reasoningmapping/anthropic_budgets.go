package reasoningmapping

import (
	"fmt"
	"math"
	"strings"
)

const (
	// CapabilityKeyAnthropicThinkingBudgets stores per-effort Anthropic thinking
	// token budgets in model capabilities. A zero budget disables thinking for
	// that effort; omitted efforts fall back to adaptive thinking.
	CapabilityKeyAnthropicThinkingBudgets = "anthropic_thinking_budget_tokens"
	// MaxAnthropicThinkingBudgets bounds configured per-effort overrides.
	MaxAnthropicThinkingBudgets = 8
	// MinAnthropicThinkingBudget is Anthropic's smallest enabled thinking budget.
	MinAnthropicThinkingBudget = 1024
)

// AnthropicThinkingBudgets maps validated source efforts to token budgets.
type AnthropicThinkingBudgets map[string]int64

// ParseAnthropicThinkingBudgets reads and validates model-level Anthropic
// thinking budgets. Present is false when capabilities omit the map, so callers
// can distinguish "not configured" from an intentionally empty configuration.
func ParseAnthropicThinkingBudgets(capabilities map[string]any) (AnthropicThinkingBudgets, bool, error) {
	if capabilities == nil {
		return nil, false, nil
	}
	raw, present := capabilities[CapabilityKeyAnthropicThinkingBudgets]
	if !present || raw == nil {
		return nil, false, nil
	}
	entries, ok := raw.(map[string]any)
	if !ok {
		return nil, true, fmt.Errorf("anthropic thinking budgets must be an object")
	}
	if len(entries) > MaxAnthropicThinkingBudgets {
		return nil, true, fmt.Errorf("anthropic thinking budgets support at most %d entries", MaxAnthropicThinkingBudgets)
	}
	budgets := make(AnthropicThinkingBudgets, len(entries))
	for source, rawBudget := range entries {
		key := strings.ToLower(strings.TrimSpace(source))
		if !IsValidEffort(key) {
			return nil, true, fmt.Errorf("unknown anthropic thinking effort %q", source)
		}
		budget, err := parseAnthropicBudget(rawBudget)
		if err != nil {
			return nil, true, fmt.Errorf("anthropic thinking budget %q: %v", source, err)
		}
		budgets[key] = budget
	}
	if len(budgets) == 0 {
		return nil, false, nil
	}
	return budgets, true, nil
}

// NormalizeAnthropicThinkingBudgets validates and normalizes the capability
// in-place. An empty or null map is treated as unconfigured.
func NormalizeAnthropicThinkingBudgets(capabilities map[string]any) error {
	if capabilities == nil {
		return nil
	}
	if _, exists := capabilities[CapabilityKeyAnthropicThinkingBudgets]; !exists {
		return nil
	}
	budgets, present, err := ParseAnthropicThinkingBudgets(capabilities)
	if err != nil {
		return err
	}
	if !present {
		delete(capabilities, CapabilityKeyAnthropicThinkingBudgets)
		return nil
	}
	normalized := make(map[string]any, len(budgets))
	for effort, budget := range budgets {
		normalized[effort] = budget
	}
	capabilities[CapabilityKeyAnthropicThinkingBudgets] = normalized
	return nil
}

func parseAnthropicBudget(value any) (int64, error) {
	switch value := value.(type) {
	case int:
		return int64(value), validateAnthropicBudget(int64(value))
	case int64:
		return value, validateAnthropicBudget(value)
	case float64:
		if value != float64(int64(value)) {
			return 0, fmt.Errorf("expected an integer")
		}
		return int64(value), validateAnthropicBudget(int64(value))
	default:
		return 0, fmt.Errorf("expected an integer token budget")
	}
}

func validateAnthropicBudget(value int64) error {
	if value < 0 {
		return fmt.Errorf("expected a non-negative token budget")
	}
	if value > math.MaxInt32 {
		return fmt.Errorf("token budget exceeds the supported range")
	}
	if value > 0 && value < MinAnthropicThinkingBudget {
		return fmt.Errorf("enabled thinking requires at least %d tokens", MinAnthropicThinkingBudget)
	}
	return nil
}
