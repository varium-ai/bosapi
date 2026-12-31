package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"bosapi/backend/internal/platform/reasoningmapping"
	"bosapi/backend/internal/platform/upstreamurl"

	"gorm.io/gorm"
)

// AvailableModel contains safe discovery metadata for an available upstream model.
type AvailableModel struct {
	ID        string `gorm:"column:model_name"`
	Platform  string
	APIFormat string
}

// PublishedModels normalizes model IDs as clients see them and removes duplicates.
func PublishedModels(models []AvailableModel) []AvailableModel {
	items := make([]AvailableModel, 0, len(models))
	seen := make(map[string]bool)
	for _, model := range models {
		model.ID = upstreamurl.ModelID(model.APIFormat, model.ID)
		if model.ID == "" || model.ID == "*" || seen[model.ID] {
			continue
		}
		seen[model.ID] = true
		items = append(items, model)
	}
	return items
}

// ModelCatalogRepository reads models available to the authenticated organization.
type ModelCatalogRepository struct{ database *gorm.DB }

func NewModelCatalogRepository(database *gorm.DB) *ModelCatalogRepository {
	return &ModelCatalogRepository{database: database}
}

func (repository *ModelCatalogRepository) ModelEfforts(ctx context.Context, providerID uint64, model string) (reasoningmapping.ModelEfforts, error) {
	capabilities, err := repository.ModelCapabilities(ctx, providerID, model)
	if err != nil {
		return reasoningmapping.ModelEfforts{}, err
	}
	return reasoningmapping.ParseModelEfforts(capabilities)
}

// ListAvailableModels includes explicitly assigned channels.
func (repository *ModelCatalogRepository) ListAvailableModels(ctx context.Context, organizationID uint64, formats ...string) ([]AvailableModel, error) {
	return repository.ListAvailableModelsForKey(ctx, organizationID, nil, nil, formats...)
}

// ModelCapabilities reads raw model capabilities for one provider/model pair.
// Missing rows are reported as an absent configuration.
func (repository *ModelCatalogRepository) ModelCapabilities(ctx context.Context, providerID uint64, model string) (map[string]any, error) {
	if repository == nil || repository.database == nil || providerID == 0 || model == "" {
		return nil, nil
	}
	var row struct{ CapabilitiesJSON []byte }
	err := repository.database.WithContext(ctx).Table("provider_models").
		Select("capabilities_json").
		Where("account_id = ? AND model_name = ? AND status = ?", providerID, model, "active").
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if len(row.CapabilitiesJSON) == 0 {
		return nil, nil
	}
	var capabilities map[string]any
	if err := json.Unmarshal(row.CapabilitiesJSON, &capabilities); err != nil {
		return nil, err
	}
	return capabilities, nil
}

// ListAvailableModelsForKey reads the catalog visible to one API key.
func (repository *ModelCatalogRepository) ListAvailableModelsForKey(ctx context.Context, organizationID uint64, providers []uint64, models []string, formats ...string) ([]AvailableModel, error) {
	items := make([]AvailableModel, 0)
	if organizationID == 0 {
		return items, nil
	}
	query := repository.database.WithContext(ctx).Table("provider_models AS pm").
		Select("pm.model_name, a.platform, a.api_format").
		Joins("JOIN accounts AS a ON a.id = pm.account_id").
		Joins("JOIN organizations AS o ON o.id = ?", organizationID).
		Joins("LEFT JOIN organization_provider_bindings AS b ON b.account_id = a.id AND b.organization_id = o.id AND b.status = ?", "active").
		Where("o.id = ?", organizationID).
		Where("pm.status = ? AND a.status = ? AND o.status = ?", "active", "active", "active").
		Where("a.schedulable = ?", true).
		Where("(b.model_allowlist IS NULL OR JSON_TYPE(b.model_allowlist) = 'NULL' OR JSON_LENGTH(b.model_allowlist) = 0 OR JSON_CONTAINS(b.model_allowlist, JSON_QUOTE(pm.model_name)) OR (a.api_format = 'gemini' AND (JSON_CONTAINS(b.model_allowlist, JSON_QUOTE(CASE WHEN a.api_format = 'gemini' AND pm.model_name LIKE 'models/%' THEN SUBSTRING(pm.model_name, 8) ELSE pm.model_name END)) OR JSON_CONTAINS(b.model_allowlist, JSON_QUOTE(CONCAT('models/', CASE WHEN a.api_format = 'gemini' AND pm.model_name LIKE 'models/%' THEN SUBSTRING(pm.model_name, 8) ELSE pm.model_name END))))))").
		Distinct().Order("pm.model_name ASC, a.platform ASC")
	if len(formats) > 0 {
		query = query.Where("a.api_format IN ?", formats)
	}
	query = query.Where("b.account_id IS NOT NULL")
	if len(providers) > 0 {
		query = query.Where("a.id IN ?", providers)
	}
	if len(models) > 0 {
		normalized := make([]string, len(models))
		for i, model := range models {
			normalized[i] = strings.TrimPrefix(model, "models/")
		}
		query = query.Where("pm.model_name IN ? OR (a.api_format = 'gemini' AND CASE WHEN pm.model_name LIKE 'models/%' THEN SUBSTRING(pm.model_name, 8) ELSE pm.model_name END IN ?)", models, normalized)
	}
	err := query.Scan(&items).Error
	return items, err
}
