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

// model is the sessions row. Only the mapping lives here; the domain Session has no GORM tags.
type model struct {
	ID         int64      `gorm:"column:id;primaryKey"`
	IDHash     []byte     `gorm:"column:id_hash"`
	SID        string     `gorm:"column:sid;<-:false"`
	AccountID  int64      `gorm:"column:account_id"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
	LastUsedAt time.Time  `gorm:"column:last_used_at"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
}

func (model) TableName() string {
	return "sessions"
}

func (m model) toDomain() *session.Session {
	return &session.Session{
		ID:         m.ID,
		IDHash:     m.IDHash,
		SID:        m.SID,
		AccountID:  m.AccountID,
		CreatedAt:  m.CreatedAt,
		LastUsedAt: m.LastUsedAt,
		RevokedAt:  m.RevokedAt,
	}
}

func (r *Repository) FindByIDHash(ctx context.Context, idHash []byte) (*session.Session, error) {
	var m model

	err := r.db.
		WithContext(ctx).
		Where("id_hash = ?", idHash).
		Take(&m).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, session.ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}

	return m.toDomain(), nil
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*session.Session, error) {
	var m model

	err := r.db.
		WithContext(ctx).
		Where("id = ?", id).
		Take(&m).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, session.ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}

	return m.toDomain(), nil
}

func (r *Repository) Create(ctx context.Context, s *session.Session) error {
	m := model{
		IDHash:     s.IDHash,
		AccountID:  s.AccountID,
		CreatedAt:  s.CreatedAt,
		LastUsedAt: s.LastUsedAt,
		RevokedAt:  s.RevokedAt,
	}

	err := r.db.
		WithContext(ctx).
		Create(&m).
		Error
	if err != nil {
		return err
	}

	s.ID = m.ID

	return nil
}

// Touch moves last_used_at to at, which restarts the idle limit. The row must still be live in the
// database, so a Session that ended after the caller read it cannot be revived by this write.
func (r *Repository) Touch(ctx context.Context, id int64, at time.Time) error {
	result := r.db.
		WithContext(ctx).
		Model(&model{}).
		Where(
			"id = ? AND revoked_at IS NULL AND last_used_at > ? AND created_at > ?",
			id,
			at.Add(-session.IdleLimit),
			at.Add(-session.AbsoluteLimit),
		).
		Update("last_used_at", at)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return session.ErrSessionNotFound
	}

	return nil
}
