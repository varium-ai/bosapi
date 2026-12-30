package interfaces

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newAnthropicReasoningTestApp(t *testing.T) (*app, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	a := testApp(t)
	a.database = db
	return a, mock
}

func decodeAnthropicReasoningPayload(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(payload, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestMapAnthropicReasoningEffortKeepsValidAdaptiveEffort(t *testing.T) {
	a := testApp(t)
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"ultra","messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if _, exists := root["reasoning_effort"]; exists {
		t.Fatalf("reasoning_effort leaked: %v", root)
	}
	if !reflect.DeepEqual(root["thinking"], map[string]any{"type": "adaptive"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "ultra"}) {
		t.Fatalf("upstream controls: %v", root)
	}
}

func TestMapAnthropicReasoningEffortUsesConfiguredBudget(t *testing.T) {
	a, mock := newAnthropicReasoningTestApp(t)
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models`").
		WithArgs(uint64(5), "actual", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).
			AddRow(`{"reasoning":true,"reasoning_efforts":["high"],"anthropic_thinking_budget_tokens":{"high":2048}}`))
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"high","max_tokens":4096,"messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if _, exists := root["reasoning_effort"]; exists {
		t.Fatalf("reasoning_effort leaked: %v", root)
	}
	if !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "high"}) {
		t.Fatalf("output_config=%v", root["output_config"])
	}
	if !reflect.DeepEqual(root["thinking"], map[string]any{"budget_tokens": float64(2048), "type": "enabled"}) || root["max_tokens"] != float64(4096) {
		t.Fatalf("upstream controls: %v", root)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMapAnthropicReasoningEffortCapsBudgetBelowDefaultMax(t *testing.T) {
	a, mock := newAnthropicReasoningTestApp(t)
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models`").
		WithArgs(uint64(5), "actual", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).
			AddRow(`{"anthropic_thinking_budget_tokens":{"high":4096}}`))
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"high","messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if !reflect.DeepEqual(root["thinking"], map[string]any{"budget_tokens": float64(4095), "type": "enabled"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "high"}) {
		t.Fatalf("upstream controls: %v", root)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMapAnthropicReasoningEffortUnknownEffortUsesAdaptiveHigh(t *testing.T) {
	a := testApp(t)
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"provider-defined","messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if _, exists := root["reasoning_effort"]; exists {
		t.Fatalf("reasoning_effort leaked: %v", root)
	}
	if !reflect.DeepEqual(root["thinking"], map[string]any{"type": "adaptive"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "high"}) {
		t.Fatalf("upstream controls: %v", root)
	}
}

func TestMapAnthropicReasoningEffortMissingBudgetKeepsValidEffort(t *testing.T) {
	a, mock := newAnthropicReasoningTestApp(t)
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models`").
		WithArgs(uint64(5), "actual", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).
			AddRow(`{"anthropic_thinking_budget_tokens":{"high":2048}}`))
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"medium","messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if _, exists := root["reasoning_effort"]; exists {
		t.Fatalf("reasoning_effort leaked: %v", root)
	}
	if !reflect.DeepEqual(root["thinking"], map[string]any{"type": "adaptive"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "medium"}) {
		t.Fatalf("upstream controls: %v", root)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMapAnthropicReasoningEffortRejectsThinkingConflict(t *testing.T) {
	a := testApp(t)
	p := provider{ID: 5, APIFormat: "anthropic_messages"}
	for _, body := range []string{
		`{"model":"alias","reasoning_effort":"high","thinking":{"type":"adaptive"},"messages":[]}`,
		`{"model":"alias","reasoning_effort":"high","output_config":{"effort":"high"},"messages":[]}`,
	} {
		_, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(body))
		if err == nil || err.Error() != "reasoning_effort: conflicts with explicit thinking or output_config" {
			t.Fatalf("body=%s err=%v", body, err)
		}
	}
}

func TestMapAnthropicReasoningEffortUsesConfiguredDefault(t *testing.T) {
	a, mock := newAnthropicReasoningTestApp(t)
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models`").
		WithArgs(uint64(5), "actual", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).
			AddRow(`{"reasoning":true,"reasoning_efforts":["low","medium"],"default_reasoning_effort":"medium","anthropic_thinking_budget_tokens":{"medium":1024}}`))
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"high","max_tokens":4096,"messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if _, exists := root["reasoning_effort"]; exists {
		t.Fatalf("reasoning_effort leaked: %v", root)
	}
	if !reflect.DeepEqual(root["thinking"], map[string]any{"budget_tokens": float64(1024), "type": "enabled"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "medium"}) {
		t.Fatalf("upstream controls: %v", root)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMapAnthropicReasoningEffortCapsBudgetBelowMaxCompletion(t *testing.T) {
	a, mock := newAnthropicReasoningTestApp(t)
	mock.ExpectQuery("SELECT `capabilities_json` FROM `provider_models`").
		WithArgs(uint64(5), "actual", "active", 1).
		WillReturnRows(sqlmock.NewRows([]string{"capabilities_json"}).
			AddRow(`{"anthropic_thinking_budget_tokens":{"high":2048}}`))
	p := provider{ID: 5, APIFormat: "anthropic_messages", ModelMapping: map[string]string{"alias": "actual"}}
	payload, err := a.mapAnthropicReasoningEffort(context.Background(), p, []byte(`{"model":"alias","reasoning_effort":"high","max_completion_tokens":2048,"messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	root := decodeAnthropicReasoningPayload(t, payload)
	if !reflect.DeepEqual(root["thinking"], map[string]any{"budget_tokens": float64(2047), "type": "enabled"}) || !reflect.DeepEqual(root["output_config"], map[string]any{"effort": "high"}) {
		t.Fatalf("upstream controls: %v", root)
	}
	if root["max_completion_tokens"] != float64(2048) {
		t.Fatalf("max_completion_tokens=%v", root["max_completion_tokens"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
