package application

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrQuotaSelfResetForbidden prevents keys from restarting unauthorized quota periods.
var ErrQuotaSelfResetForbidden = errors.New("quota self reset is not permitted")

// KeyQuotaSelfResetRepository atomically checks the current policy before resetting usage.
type KeyQuotaSelfResetRepository interface {
	ResetOwnPeriodicQuota(context.Context, uint64, uint64, string, time.Time) (bool, error)
}

// KeyQuotaSelfResetService limits portal mutations to individually authorized quota periods.
type KeyQuotaSelfResetService struct{ repository KeyQuotaSelfResetRepository }

// NewKeyQuotaSelfResetService supplies persistence for permission-checked quota resets.
func NewKeyQuotaSelfResetService(repository KeyQuotaSelfResetRepository) *KeyQuotaSelfResetService {
	return &KeyQuotaSelfResetService{repository: repository}
}

// Reset restarts one period for the authenticated key without changing billing history.
func (service *KeyQuotaSelfResetService) Reset(ctx context.Context, id, organizationID uint64, period string) error {
	if period != "daily" && period != "weekly" && period != "monthly" {
		return ErrInvalidQuotaPeriod
	}
	if id == 0 || organizationID == 0 {
		return ErrQuotaSelfResetForbidden
	}
	allowed, err := service.repository.ResetOwnPeriodicQuota(ctx, id, organizationID, period, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("reset own periodic quota: %w", err)
	}
	if !allowed {
		return ErrQuotaSelfResetForbidden
	}
	return nil
}
