package session

import (
	"context"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
	"gorm.io/gorm"
)

// leaseDuration moves a claimed notice's next attempt past the time a send can take, so a server that stops
// mid-send does not hold the notice forever.
const leaseDuration = time.Minute

// dueQuery selects the live notices whose attempt is due, with the Client's address for the notice's event and
// the Account's subject. A notice is claimed only when its Client has that address. FOR UPDATE OF locks only the
// notice rows, and SKIP LOCKED leaves out the rows another server has claimed.
const dueQuery = `
	SELECT d.id,
	       d.event,
	       d.created_at,
	       c.client_id,
	       coalesce(
	           CASE WHEN d.event = 'logout' THEN c.backchannel_logout_uri
	                ELSE c.account_deletion_uri
	           END,
	           ''
	       ) AS address,
	       a.subject,
	       coalesce(d.sid::text, '') AS sid,
	       d.attempts
	FROM logout_deliveries d
	JOIN clients c ON c.id = d.client_id
	JOIN accounts a ON a.id = d.account_id
	WHERE d.delivered_at IS NULL
	  AND d.failed_at IS NULL
	  AND d.next_attempt_at <= ?
	  AND c.deleted_at IS NULL
	  AND (
	      (d.event = 'logout' AND c.backchannel_logout_uri IS NOT NULL)
	      OR (d.event = 'account_deleted' AND c.account_deletion_uri IS NOT NULL)
	  )
	ORDER BY d.next_attempt_at, d.id
	LIMIT ?
	FOR UPDATE OF d SKIP LOCKED`

// LogoutDeliveries implements session.LogoutDeliveryQueue.
type LogoutDeliveries struct {
	db *gorm.DB
}

func NewLogoutDeliveries(db *gorm.DB) *LogoutDeliveries {
	return &LogoutDeliveries{db: db}
}

// dueRow is one claimed notice as the due query returns it.
type dueRow struct {
	ID        int64     `gorm:"column:id"`
	Event     string    `gorm:"column:event"`
	CreatedAt time.Time `gorm:"column:created_at"`
	ClientID  string    `gorm:"column:client_id"`
	Address   string    `gorm:"column:address"`
	Subject   string    `gorm:"column:subject"`
	SID       string    `gorm:"column:sid"`
	Attempts  int       `gorm:"column:attempts"`
}

// Due claims up to limit notices due at now and leases them, all in one transaction.
func (q *LogoutDeliveries) Due(ctx context.Context, now time.Time, limit int) ([]session.LogoutDelivery, error) {
	var rows []dueRow

	err := q.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(dueQuery, now, limit).Scan(&rows).Error; err != nil {
			return err
		}

		if len(rows) == 0 {
			return nil
		}

		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}

		return tx.
			Table("logout_deliveries").
			Where("id IN ?", ids).
			Update("next_attempt_at", now.Add(leaseDuration)).
			Error
	})
	if err != nil {
		return nil, err
	}

	deliveries := make([]session.LogoutDelivery, 0, len(rows))
	for _, row := range rows {
		deliveries = append(deliveries, session.LogoutDelivery{
			ID:        row.ID,
			Event:     session.DeliveryEvent(row.Event),
			ClientID:  row.ClientID,
			Address:   row.Address,
			Subject:   row.Subject,
			SID:       row.SID,
			Attempts:  row.Attempts,
			CreatedAt: row.CreatedAt,
		})
	}

	return deliveries, nil
}

func (q *LogoutDeliveries) Delivered(ctx context.Context, id int64, at time.Time) error {
	return q.db.
		WithContext(ctx).
		Table("logout_deliveries").
		Where("id = ?", id).
		Update("delivered_at", at).
		Error
}

func (q *LogoutDeliveries) Retry(ctx context.Context, id int64, attempts int, next time.Time) error {
	return q.db.
		WithContext(ctx).
		Table("logout_deliveries").
		Where("id = ?", id).
		Updates(map[string]any{
			"attempts":        attempts,
			"next_attempt_at": next,
		}).
		Error
}

func (q *LogoutDeliveries) Failed(ctx context.Context, id int64, attempts int, at time.Time) error {
	return q.db.
		WithContext(ctx).
		Table("logout_deliveries").
		Where("id = ?", id).
		Updates(map[string]any{
			"attempts":  attempts,
			"failed_at": at,
		}).
		Error
}
