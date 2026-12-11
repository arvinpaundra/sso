// Package session stores SSO Sessions with GORM.
package session

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
	"gorm.io/gorm"
)

// Repository implements session.SessionReader and session.SessionWriter.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindByIDHash(ctx context.Context, idHash []byte) (*session.Session, error) {
	return nil, errors.New("not implemented: FR1-T2")
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*session.Session, error) {
	return nil, errors.New("not implemented: FR1-T2")
}

func (r *Repository) Create(ctx context.Context, s *session.Session) error {
	return errors.New("not implemented: FR1-T2")
}

func (r *Repository) Touch(ctx context.Context, id int64, at time.Time) error {
	return errors.New("not implemented: FR1-T2")
}
