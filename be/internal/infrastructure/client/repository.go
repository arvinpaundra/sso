// Package client stores Clients and Connections with GORM.
package client

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/client"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository implements client.ClientReader and client.ConnectionWriter.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// clientRow is the clients table as GORM sees it.
type clientRow struct {
	ID           int64
	ClientID     string
	Name         string
	LogoURL      sql.NullString
	SecretHash   string
	RedirectURIs textArray `gorm:"type:text[]"`

	PostLogoutRedirectURIs textArray `gorm:"type:text[]"`
	BackchannelLogoutURI   sql.NullString
	InitiateLoginURI       sql.NullString
	CanDeleteAccounts      bool
}

func (clientRow) TableName() string {
	return "clients"
}

// connectionRow is the connections table as GORM sees it.
type connectionRow struct {
	AccountID   int64
	ClientID    int64
	FirstUsedAt time.Time
	LastUsedAt  time.Time
}

func (connectionRow) TableName() string {
	return "connections"
}

func (r *Repository) FindByClientID(ctx context.Context, clientID string) (*client.Client, error) {
	return r.findLive(ctx, "client_id = ?", clientID)
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*client.Client, error) {
	return r.findLive(ctx, "id = ?", id)
}

// findLive returns the Client that matches the condition and is not deleted.
func (r *Repository) findLive(ctx context.Context, condition string, arg any) (*client.Client, error) {
	var row clientRow

	err := r.db.
		WithContext(ctx).
		Where(condition, arg).
		Where("deleted_at IS NULL").
		Take(&row).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, client.ErrClientNotFound
	}
	if err != nil {
		return nil, err
	}

	return &client.Client{
		ID:           row.ID,
		ClientID:     row.ClientID,
		Name:         row.Name,
		LogoURL:      row.LogoURL.String,
		SecretHash:   row.SecretHash,
		RedirectURIs: row.RedirectURIs,

		PostLogoutRedirectURIs: row.PostLogoutRedirectURIs,
		BackchannelLogoutURI:   row.BackchannelLogoutURI.String,
		InitiateLoginURI:       row.InitiateLoginURI.String,
		CanDeleteAccounts:      row.CanDeleteAccounts,
	}, nil
}

// Record inserts the Connection on first use and moves last_used_at on every later one. A sign-in
// after an unlink clears revoked_at, so the Account is linked again. first_used_at is never changed
// after the insert.
func (r *Repository) Record(ctx context.Context, accountID, clientID int64, at time.Time) error {
	row := connectionRow{
		AccountID:   accountID,
		ClientID:    clientID,
		FirstUsedAt: at,
		LastUsedAt:  at,
	}

	return r.db.
		WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "account_id"},
				{Name: "client_id"},
			},
			// The inserted row has no revoked_at, so copying it from the insert sets it to NULL.
			DoUpdates: clause.AssignmentColumns([]string{"last_used_at", "revoked_at"}),
		}).
		Create(&row).
		Error
}

// textArray scans a Postgres text[] into a string slice. The driver sends the array in its text form, {a,"b c"}.
type textArray []string

func (a *textArray) Scan(src any) error {
	var text string

	switch v := src.(type) {
	case nil:
		*a = nil

		return nil
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("scan text array: unsupported type %T", src)
	}

	parsed, err := parseTextArray(text)
	if err != nil {
		return err
	}

	*a = parsed

	return nil
}

// parseTextArray reads the one-dimensional text form of a Postgres array.
// Elements may be double-quoted, and a backslash escapes the next byte.
func parseTextArray(text string) ([]string, error) {
	if len(text) < 2 || text[0] != '{' || text[len(text)-1] != '}' {
		return nil, fmt.Errorf("parse text array %q: missing braces", text)
	}

	body := text[1 : len(text)-1]
	if body == "" {
		return []string{}, nil
	}

	var (
		elements []string
		current  strings.Builder
		quoted   bool
	)

	for i := 0; i < len(body); i++ {
		c := body[i]

		switch {
		case c == '\\' && i+1 < len(body):
			i++
			current.WriteByte(body[i])
		case c == '"':
			quoted = !quoted
		case c == ',' && !quoted:
			elements = append(elements, current.String())
			current.Reset()
		default:
			current.WriteByte(c)
		}
	}

	return append(elements, current.String()), nil
}
