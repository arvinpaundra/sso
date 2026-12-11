// Package client stores Clients and Connections with GORM.
package client

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"gorm.io/gorm"
)

// Repository implements client.ClientReader and client.ConnectionWriter.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindByClientID(ctx context.Context, clientID string) (*client.Client, error) {
	return nil, errors.New("not implemented: FR1-T3")
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*client.Client, error) {
	return nil, errors.New("not implemented: FR1-T3")
}

func (r *Repository) Record(ctx context.Context, accountID, clientID int64, at time.Time) error {
	return errors.New("not implemented: FR1-T3")
}
