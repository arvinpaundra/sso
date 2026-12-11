// Package grant stores Auth Requests and Authorization Codes with GORM.
package grant

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/grant"
	"gorm.io/gorm"
)

// Repository implements the grant repositories. Codes are stored as SHA-256 hashes.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindByID(ctx context.Context, id string) (*grant.AuthRequest, error) {
	return nil, errors.New("not implemented: FR1-T4")
}

func (r *Repository) Complete(ctx context.Context, id string, accountID, sessionID int64, at time.Time) error {
	return errors.New("not implemented: FR1-T4")
}
