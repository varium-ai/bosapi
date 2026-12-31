package infrastructure

import (
	"reflect"
	"testing"
)

func TestPlanAnthropicThinkingKeepsValidAdaptiveEffort(t *testing.T) {
	for _, effort := range []string{"minimal", "low", "medium", "high", "xhigh", "max", "ultra"} {
		plan, err := PlanAnthropicThinking(effort, nil, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "adaptive"}) || plan.Effort != effort {
			t.Fatalf("effort=%q plan=%+v", effort, plan)
		}
	}
}

func TestPlanAnthropicThinkingDefaultsInvalidEffortToHigh(t *testing.T) {
	for _, effort := range []string{"provider-defined", ""} {
		plan, err := PlanAnthropicThinking(effort, nil, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "adaptive"}) || plan.Effort != "high" {
			t.Fatalf("effort=%q plan=%+v", effort, plan)
		}
	}
}

func TestPlanAnthropicThinkingUsesConfiguredBudgets(t *testing.T) {
	budgets := map[string]int64{"high": 2048}
	maxTokens := int64(4096)
	plan, err := PlanAnthropicThinking("high", budgets, true, &maxTokens)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "enabled", "budget_tokens": int64(2048)}) || plan.Effort != "high" {
		t.Fatalf("plan=%+v", plan)
	}
}

func TestPlanAnthropicThinkingMissingBudgetKeepsEffort(t *testing.T) {
	budgets := map[string]int64{"high": 2048}
	plan, err := PlanAnthropicThinking("medium", budgets, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "adaptive"}) || plan.Effort != "medium" {
		t.Fatalf("plan=%+v", plan)
	}
}

func TestPlanAnthropicThinkingCapsBudgetBelowCallerMax(t *testing.T) {
	budgets := map[string]int64{"high": 4096}
	maxTokens := int64(4096)
	plan, err := PlanAnthropicThinking("high", budgets, true, &maxTokens)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "enabled", "budget_tokens": int64(4095)}) || plan.Effort != "high" {
		t.Fatalf("plan=%+v", plan)
	}
}

func TestPlanAnthropicThinkingCapsBudgetBelowDefaultMax(t *testing.T) {
	budgets := map[string]int64{"high": 8192}
	plan, err := PlanAnthropicThinking("high", budgets, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Thinking, map[string]any{"type": "enabled", "budget_tokens": int64(4095)}) || plan.Effort != "high" {
		t.Fatalf("plan=%+v", plan)
	}
}

func TestPlanAnthropicThinkingRejectsBelowMinimumBudget(t *testing.T) {
	budgets := map[string]int64{"low": 1023}
	if _, err := PlanAnthropicThinking("low", budgets, true, nil); err == nil || err.Error() != "Anthropic thinking requires a budget of at least 1024 tokens" {
		t.Fatalf("err=%v", err)
	}
}

func TestPlanAnthropicThinkingRejectsMaxTooSmallForThinking(t *testing.T) {
	budgets := map[string]int64{"high": 4096}
	maxTokens := int64(1024)
	if _, err := PlanAnthropicThinking("high", budgets, true, &maxTokens); err == nil || err.Error() != "max_tokens must be greater than 1024 tokens to enable thinking" {
		t.Fatalf("err=%v", err)
	}
}

func TestPlanAnthropicThinkingNoneAndZeroBudgetsDisableThinking(t *testing.T) {
	plan, err := PlanAnthropicThinking("none", nil, true, nil)
	if err != nil || plan.Thinking != nil || plan.Effort != "" {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
	plan, err = PlanAnthropicThinking("low", map[string]int64{"low": 0}, true, nil)
	if err != nil || plan.Thinking != nil || plan.Effort != "" {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}
