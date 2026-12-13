package identity

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// ListConnected reads the Accounts and their Connections in one query, so an Account unlinked or deleted
// before it is never returned.
func (r *Repository) ListConnected(_ context.Context, _ int64, _ []identity.Subject) ([]*identity.Account, error) {
	return nil, errors.New("not implemented: FR8-T1")
}
