package infrastructure

import (
	"reflect"
	"testing"
)

func TestMergeDiscoveredCapabilitiesPreservesManualEfforts(t *testing.T) {
	existing := map[string]any{
		"reasoning":                false,
		"reasoning_efforts":        []string{"low", "high"},
		"default_reasoning_effort": "high",
	}
	merged, err := mergeDiscoveredCapabilities(existing, map[string]any{"reasoning": false, "tools": true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged["reasoning_efforts"], []string{"low", "high"}) {
		t.Fatalf("efforts=%v", merged["reasoning_efforts"])
	}
	if merged["default_reasoning_effort"] != "high" || merged["reasoning"] != true {
		t.Fatalf("capabilities=%v", merged)
	}
	if merged["tools"] != true {
		t.Fatalf("discovered capabilities were not retained: %v", merged)
	}
}

func TestMergeDiscoveredCapabilitiesPreservesManualBudgets(t *testing.T) {
	existing := map[string]any{
		"reasoning":                        true,
		"reasoning_efforts":                []string{"low", "high"},
		"anthropic_thinking_budget_tokens": map[string]any{"high": 4096},
	}
	merged, err := mergeDiscoveredCapabilities(existing, map[string]any{"tools": true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged["anthropic_thinking_budget_tokens"], map[string]any{"high": int64(4096)}) {
		t.Fatalf("budgets=%v", merged["anthropic_thinking_budget_tokens"])
	}
}

func TestMergeDiscoveredCapabilitiesAllowsExplicitUpstreamEfforts(t *testing.T) {
	merged, err := mergeDiscoveredCapabilities(
		map[string]any{"reasoning_efforts": []string{"low", "high"}, "default_reasoning_effort": "high"},
		map[string]any{"reasoning": true, "reasoning_efforts": []string{"medium"}, "default_reasoning_effort": "medium"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged["reasoning_efforts"], []string{"medium"}) || merged["default_reasoning_effort"] != "medium" {
		t.Fatalf("capabilities=%v", merged)
	}
}
