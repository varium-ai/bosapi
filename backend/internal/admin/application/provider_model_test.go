package application

import (
	"context"
	"reflect"
	"testing"

	"bosapi/backend/internal/admin/domain"
)

type mockProviderModelRepository struct {
	updateCalled     bool
	lastProvider     uint64
	lastModel        uint64
	lastInput        float64
	lastOutput       float64
	lastStatus       string
	lastCapabilities map[string]any
}

func (m *mockProviderModelRepository) ListProviderModels(ctx context.Context, providerID uint64, status string, page, pageSize int) ([]domain.ProviderModel, int64, error) {
	return nil, 0, nil
}

func (m *mockProviderModelRepository) UpsertProviderModels(ctx context.Context, providerID uint64, models []domain.ProviderModel) error {
	return nil
}

func (m *mockProviderModelRepository) UpdateModelPricing(ctx context.Context, providerID, modelID uint64, priceInput, priceOutput, priceCacheRead, priceCacheWrite float64, status string, capabilities ...map[string]any) (domain.ProviderModel, error) {
	m.updateCalled = true
	m.lastProvider = providerID
	m.lastModel = modelID
	m.lastInput = priceInput
	m.lastOutput = priceOutput
	m.lastStatus = status
	if len(capabilities) > 0 {
		m.lastCapabilities = capabilities[0]
	}
	return domain.ProviderModel{
		ID:          modelID,
		ProviderID:  providerID,
		ModelName:   "test-model",
		PriceInput:  priceInput,
		PriceOutput: priceOutput,
		Status:      status,
	}, nil
}

func TestUpdateModelPricing(t *testing.T) {
	repo := &mockProviderModelRepository{}
	svc := NewProviderModelService(repo)

	// Valid update
	model, err := svc.UpdatePricing(context.Background(), 1, 10, UpdateModelPricingInput{
		PriceInput:  0.05,
		PriceOutput: 0.10,
		Status:      "active",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !repo.updateCalled || model.PriceInput != 0.05 || model.PriceOutput != 0.10 {
		t.Fatalf("expected pricing updated, got %+v", model)
	}

	// Invalid negative price
	_, err = svc.UpdatePricing(context.Background(), 1, 10, UpdateModelPricingInput{
		PriceInput: -1,
	})
	if err == nil {
		t.Fatalf("expected error for negative input price")
	}

	// Invalid ID
	_, err = svc.UpdatePricing(context.Background(), 0, 10, UpdateModelPricingInput{
		PriceInput: 0.5,
	})
	if err == nil {
		t.Fatalf("expected error for zero provider ID")
	}

	// Valid effort capabilities are normalized before persistence.
	_, err = svc.UpdatePricing(context.Background(), 1, 10, UpdateModelPricingInput{
		Capabilities: map[string]any{
			"reasoning_efforts":        []string{" HIGH ", "medium", "HIGH"},
			"default_reasoning_effort": "HIGH",
		},
	})
	if err != nil {
		t.Fatalf("unexpected capability error: %v", err)
	}
	if !reflect.DeepEqual(repo.lastCapabilities["reasoning_efforts"], []string{"high", "medium"}) {
		t.Fatalf("normalized efforts=%v", repo.lastCapabilities["reasoning_efforts"])
	}
	if repo.lastCapabilities["default_reasoning_effort"] != "high" || repo.lastCapabilities["reasoning"] != true {
		t.Fatalf("capabilities=%v", repo.lastCapabilities)
	}

	// Anthropic thinking budgets normalize before persistence.
	_, err = svc.UpdatePricing(context.Background(), 1, 10, UpdateModelPricingInput{
		Capabilities: map[string]any{
			"reasoning_efforts":                []string{" HIGH "},
			"anthropic_thinking_budget_tokens": map[string]any{"high": 4096.0},
		},
	})
	if err != nil {
		t.Fatalf("unexpected anthropic budget error: %v", err)
	}
	if !reflect.DeepEqual(repo.lastCapabilities["anthropic_thinking_budget_tokens"], map[string]any{"high": int64(4096)}) {
		t.Fatalf("anthropic budgets=%v", repo.lastCapabilities["anthropic_thinking_budget_tokens"])
	}

	// Invalid effort capabilities never reach persistence.
	for name, capabilities := range map[string]map[string]any{
		"unknown effort":              {"reasoning_efforts": []string{"fast"}},
		"default outside efforts":     {"reasoning_efforts": []string{"low"}, "default_reasoning_effort": "high"},
		"empty efforts with true":     {"reasoning": true, "reasoning_efforts": []string{}},
		"nonempty efforts with false": {"reasoning": false, "reasoning_efforts": []string{"low"}},
		"efforts is not array":        {"reasoning_efforts": map[string]any{}},
		"efforts contains nonstring":  {"reasoning_efforts": []any{"low", 1}},
		"too many efforts": {
			"reasoning_efforts": []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "low"},
		},
		"anthropic budget too small": {
			"reasoning_efforts":                []string{"low"},
			"anthropic_thinking_budget_tokens": map[string]any{"low": 1023},
		},
		"anthropic budget outside efforts": {
			"reasoning_efforts":                []string{"low"},
			"anthropic_thinking_budget_tokens": map[string]any{"high": 4096},
		},
		"anthropic budget not integer": {
			"reasoning_efforts":                []string{"low"},
			"anthropic_thinking_budget_tokens": map[string]any{"low": 1024.5},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.UpdatePricing(context.Background(), 1, 10, UpdateModelPricingInput{Capabilities: capabilities})
			if err == nil {
				t.Fatal("expected invalid capabilities error")
			}
		})
	}
}
