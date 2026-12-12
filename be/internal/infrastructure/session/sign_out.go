package session

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
)

func (r *Repository) Revoke(_ context.Context, _ int64, _ time.Time) error {
	return errors.New("not implemented: FR2-T1")
}

func (r *Repository) RecordClient(_ context.Context, _, _ int64, _ time.Time) error {
	return errors.New("not implemented: FR2-T1")
}

func (r *Repository) CreateSignOutRequest(_ context.Context, _ *session.SignOutRequest) error {
	return errors.New("not implemented: FR2-T1")
}

func (r *Repository) FindSignOutRequest(_ context.Context, _ string) (*session.SignOutRequest, error) {
	return nil, errors.New("not implemented: FR2-T1")
}

func (r *Repository) UseSignOutRequest(_ context.Context, _ string, _ time.Time) error {
	return errors.New("not implemented: FR2-T1")
}
