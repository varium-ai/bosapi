package reasoningmapping

import (
	"reflect"
	"testing"
)

func TestNormalizeAnthropicThinkingBudgets(t *testing.T) {
	capabilities := map[string]any{
		"anthropic_thinking_budget_tokens": map[string]any{
			" HIGH ": float64(4096),
			"low":    float64(1024),
		},
	}
	if err := NormalizeAnthropicThinkingBudgets(capabilities); err != nil {
		t.Fatal(err)
	}
	budgets, present, err := ParseAnthropicThinkingBudgets(capabilities)
	if err != nil || !present {
		t.Fatalf("present=%v err=%v", present, err)
	}
	if !reflect.DeepEqual(budgets, AnthropicThinkingBudgets{"high": 4096, "low": 1024}) {
		t.Fatalf("budgets=%+v", budgets)
	}
}

func TestNormalizeAnthropicThinkingBudgetsValidation(t *testing.T) {
	for name, capabilities := range map[string]map[string]any{
		"unknown effort": {"anthropic_thinking_budget_tokens": map[string]any{"fast": 1024}},
		"too small":      {"anthropic_thinking_budget_tokens": map[string]any{"low": 1023}},
		"fraction":       {"anthropic_thinking_budget_tokens": map[string]any{"low": 1024.5}},
		"negative":       {"anthropic_thinking_budget_tokens": map[string]any{"low": -1}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := NormalizeAnthropicThinkingBudgets(capabilities); err == nil {
				t.Fatal("expected invalid budgets rejection")
			}
		})
	}
}

func TestNormalizeAnthropicThinkingBudgetsClearsEmpty(t *testing.T) {
	capabilities := map[string]any{"anthropic_thinking_budget_tokens": map[string]any{}}
	if err := NormalizeAnthropicThinkingBudgets(capabilities); err != nil {
		t.Fatal(err)
	}
	if _, exists := capabilities["anthropic_thinking_budget_tokens"]; exists {
		t.Fatal("empty budgets were retained")
	}
}
