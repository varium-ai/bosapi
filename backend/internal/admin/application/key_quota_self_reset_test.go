package application

import (
	"context"
	"errors"
	"testing"
	"time"
)

type selfResetRepositoryStub struct {
	allowed bool
	err     error
	calls   int
}

func (repository *selfResetRepositoryStub) ResetOwnPeriodicQuota(_ context.Context, id, org uint64, period string, at time.Time) (bool, error) {
	repository.calls++
	return repository.allowed, repository.err
}

func TestKeyQuotaSelfResetServiceEnforcesPeriodAndScope(t *testing.T) {
	failure := errors.New("database unavailable")
	for _, test := range []struct {
		name, period           string
		id, org                uint64
		allowed                bool
		repositoryErr, wantErr error
		calls                  int
	}{
		{"daily", "daily", 7, 3, true, nil, nil, 1},
		{"weekly", "weekly", 7, 3, true, nil, nil, 1},
		{"monthly", "monthly", 7, 3, true, nil, nil, 1},
		{"permission denied", "daily", 7, 3, false, nil, ErrQuotaSelfResetForbidden, 1},
		{"all forbidden", "all", 7, 3, true, nil, ErrInvalidQuotaPeriod, 0},
		{"injection rejected", "daily; DROP TABLE api_keys", 7, 3, true, nil, ErrInvalidQuotaPeriod, 0},
		{"missing key", "daily", 0, 3, true, nil, ErrQuotaSelfResetForbidden, 0},
		{"missing org", "daily", 7, 0, true, nil, ErrQuotaSelfResetForbidden, 0},
		{"database failure", "daily", 7, 3, false, failure, failure, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &selfResetRepositoryStub{allowed: test.allowed, err: test.repositoryErr}
			err := NewKeyQuotaSelfResetService(repository).Reset(context.Background(), test.id, test.org, test.period)
			if !errors.Is(err, test.wantErr) || repository.calls != test.calls {
				t.Fatalf("err=%v calls=%d", err, repository.calls)
			}
		})
	}
}
