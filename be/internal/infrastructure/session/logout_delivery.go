package session

import (
	"context"
	"errors"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
	"gorm.io/gorm"
)

// LogoutDeliveries implements session.LogoutDeliveryQueue.
type LogoutDeliveries struct {
	db *gorm.DB
}

func NewLogoutDeliveries(db *gorm.DB) *LogoutDeliveries {
	return &LogoutDeliveries{db: db}
}

func (q *LogoutDeliveries) Due(_ context.Context, _ time.Time, _ int) ([]session.LogoutDelivery, error) {
	return nil, errors.New("not implemented: FR2-T2")
}

func (q *LogoutDeliveries) Delivered(_ context.Context, _ int64, _ time.Time) error {
	return errors.New("not implemented: FR2-T2")
}

func (q *LogoutDeliveries) Retry(_ context.Context, _ int64, _ int, _ time.Time) error {
	return errors.New("not implemented: FR2-T2")
}

func (q *LogoutDeliveries) Failed(_ context.Context, _ int64, _ int, _ time.Time) error {
	return errors.New("not implemented: FR2-T2")
}
