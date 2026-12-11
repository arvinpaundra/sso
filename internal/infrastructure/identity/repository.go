// Package identity stores Accounts, Identities and Sign-in Failures with GORM.
package identity

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	"gorm.io/gorm"
)

// Repository implements identity.AccountReader and identity.SignInFailureStore.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*identity.Account, error) {
	return nil, errors.New("not implemented: FR1-T1")
}

func (r *Repository) FindByPasswordEmail(ctx context.Context, email string) (*identity.Account, error) {
	return nil, errors.New("not implemented: FR1-T1")
}

func (r *Repository) FindByIdentity(ctx context.Context, provider, providerSubject string) (*identity.Account, error) {
	return nil, errors.New("not implemented: FR1-T1")
}

func (r *Repository) Record(ctx context.Context, email string, at time.Time) error {
	return errors.New("not implemented: FR1-T1")
}

func (r *Repository) ListSince(ctx context.Context, email string, since time.Time) ([]time.Time, error) {
	return nil, errors.New("not implemented: FR1-T1")
}

// UnitOfWork implements identity.UnitOfWork.
type UnitOfWork struct {
	db *gorm.DB
}

func NewUnitOfWork(db *gorm.DB) *UnitOfWork {
	return &UnitOfWork{db: db}
}

func (u *UnitOfWork) Begin(ctx context.Context) (identity.Tx, error) {
	return nil, errors.New("not implemented: FR1-T1")
}
