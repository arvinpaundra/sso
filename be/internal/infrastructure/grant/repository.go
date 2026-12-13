// Package grant stores Auth Requests and Authorization Codes with GORM.
package grant

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/grant"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository implements the grant repositories. Codes are stored as SHA-256 hashes.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// authRequestRow is the auth_requests table.
type authRequestRow struct {
	ID                  string `gorm:"primaryKey"`
	ClientID            int64
	RedirectURI         string
	State               string
	Nonce               string
	Scopes              stringArray
	ResponseType        string
	CodeChallenge       string
	CodeChallengeMethod string
	Prompt              stringArray
	LoginHint           string
	MaxAgeSeconds       *int
	AccountID           *int64
	SessionID           *int64
	AuthTime            *time.Time
	Done                bool
	GoogleOutcome       *string
	GoogleOutcomeEmail  string
	CreatedAt           time.Time
	ExpiresAt           time.Time
	RevokedAt           *time.Time
}

func (authRequestRow) TableName() string {
	return "auth_requests"
}

// codeRow is the authorization_codes table.
type codeRow struct {
	CodeHash      []byte `gorm:"primaryKey"`
	AuthRequestID string
	ExpiresAt     time.Time
	UsedAt        *time.Time
}

func (codeRow) TableName() string {
	return "authorization_codes"
}

// accountRef reads the ID of a live Account.
type accountRef struct {
	ID int64
}

func (accountRef) TableName() string {
	return "accounts"
}

// clientRef reads the public client_id of a live Client.
type clientRef struct {
	ClientID string
}

func (clientRef) TableName() string {
	return "clients"
}

func (r *Repository) FindByID(ctx context.Context, id string) (*grant.AuthRequest, error) {
	if !grant.IsID(id) {
		return nil, grant.ErrAuthRequestNotFound
	}

	var row authRequestRow

	err := r.db.
		WithContext(ctx).
		Where("id = ? AND revoked_at IS NULL", id).
		Take(&row).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, grant.ErrAuthRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find auth request: %w", err)
	}

	return row.toDomain(), nil
}

func (r *Repository) Create(ctx context.Context, req *grant.AuthRequest) error {
	row := authRequestRowFrom(req)

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("create auth request: %w", err)
	}

	return nil
}

// Complete marks a pending, unexpired Auth Request signed in. Any other row matches nothing and is not found.
func (r *Repository) Complete(ctx context.Context, id string, accountID, sessionID int64, at time.Time) error {
	if !grant.IsID(id) {
		return grant.ErrAuthRequestNotFound
	}

	result := r.db.WithContext(ctx).
		Model(&authRequestRow{}).
		Where("id = ? AND done = ? AND expires_at > ?", id, false, at).
		Updates(map[string]any{
			"account_id": accountID,
			"session_id": sessionID,
			"auth_time":  at,
			"done":       true,
		})
	if result.Error != nil {
		return fmt.Errorf("complete auth request: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return grant.ErrAuthRequestNotFound
	}

	return nil
}

// SaveGoogleOutcome records how a Google sign-in for a pending, unexpired Auth Request ended. The
// expiry is checked by the database clock in the same statement, so a request that ends between a
// read and this write is not updated.
func (r *Repository) SaveGoogleOutcome(ctx context.Context, id string, outcome grant.GoogleOutcome, email string) error {
	if !grant.IsID(id) {
		return grant.ErrAuthRequestNotFound
	}

	result := r.db.WithContext(ctx).
		Model(&authRequestRow{}).
		Where("id = ? AND done = ? AND expires_at > now()", id, false).
		Updates(map[string]any{
			"google_outcome":       string(outcome),
			"google_outcome_email": email,
		})
	if result.Error != nil {
		return fmt.Errorf("save google outcome: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return grant.ErrAuthRequestNotFound
	}

	return nil
}

// SaveCode stores the hash of an Authorization Code issued for an Auth Request.
func (r *Repository) SaveCode(ctx context.Context, authRequestID string, codeHash []byte, expiresAt time.Time) error {
	row := codeRow{
		CodeHash:      codeHash,
		AuthRequestID: authRequestID,
		ExpiresAt:     expiresAt,
	}

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("save authorization code: %w", err)
	}

	return nil
}

// ConsumeCode marks a live Authorization Code used and returns its Auth Request. The code row is locked for the
// whole read and write, so two concurrent exchanges of the same code cannot both succeed.
func (r *Repository) ConsumeCode(ctx context.Context, codeHash []byte, at time.Time) (*grant.AuthRequest, error) {
	var req *grant.AuthRequest

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var code codeRow

		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("code_hash = ?", codeHash).
			Take(&code).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return grant.ErrAuthorizationCodeNotFound
		}
		if err != nil {
			return fmt.Errorf("find authorization code: %w", err)
		}

		if code.UsedAt != nil || !at.Before(code.ExpiresAt) {
			return grant.ErrAuthorizationCodeNotFound
		}

		err = tx.Model(&codeRow{}).
			Where("code_hash = ?", codeHash).
			Update("used_at", at).Error
		if err != nil {
			return fmt.Errorf("mark authorization code used: %w", err)
		}

		var row authRequestRow

		// A revoked Auth Request refuses its code. Returning the error rolls back the code's use too.
		err = tx.Where("id = ? AND revoked_at IS NULL", code.AuthRequestID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return grant.ErrAuthorizationCodeNotFound
		}
		if err != nil {
			return fmt.Errorf("find auth request of code: %w", err)
		}

		req = row.toDomain()

		return nil
	})
	if err != nil {
		return nil, err
	}

	return req, nil
}

// AccountIDBySubject returns the ID of the live Account with the given subject.
func (r *Repository) AccountIDBySubject(ctx context.Context, subject string) (int64, error) {
	var ref accountRef

	err := r.db.WithContext(ctx).
		Where("subject = ? AND deleted_at IS NULL", subject).
		Take(&ref).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, grant.ErrAccountNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find account by subject: %w", err)
	}

	return ref.ID, nil
}

// ClientIdentifier returns the client_id a Client is known by, from its ID.
func (r *Repository) ClientIdentifier(ctx context.Context, id int64) (string, error) {
	var ref clientRef

	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&ref).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", grant.ErrClientNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find client identifier: %w", err)
	}

	return ref.ClientID, nil
}

func authRequestRowFrom(req *grant.AuthRequest) authRequestRow {
	var googleOutcome *string

	if req.GoogleOutcome != "" {
		outcome := string(req.GoogleOutcome)
		googleOutcome = &outcome
	}

	return authRequestRow{
		ID:                  req.ID,
		ClientID:            req.ClientID,
		RedirectURI:         req.RedirectURI,
		State:               req.State,
		Nonce:               req.Nonce,
		Scopes:              stringArray(req.Scopes),
		ResponseType:        req.ResponseType,
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: req.CodeChallengeMethod,
		Prompt:              stringArray(req.Prompt),
		LoginHint:           req.LoginHint,
		MaxAgeSeconds:       req.MaxAgeSeconds,
		AccountID:           req.AccountID,
		SessionID:           req.SessionID,
		AuthTime:            req.AuthTime,
		Done:                req.Done,
		GoogleOutcome:       googleOutcome,
		GoogleOutcomeEmail:  req.GoogleOutcomeEmail,
		CreatedAt:           req.CreatedAt,
		ExpiresAt:           req.ExpiresAt,
		RevokedAt:           req.RevokedAt,
	}
}

func (row authRequestRow) toDomain() *grant.AuthRequest {
	var googleOutcome grant.GoogleOutcome

	if row.GoogleOutcome != nil {
		googleOutcome = grant.GoogleOutcome(*row.GoogleOutcome)
	}

	return &grant.AuthRequest{
		ID:                  row.ID,
		ClientID:            row.ClientID,
		RedirectURI:         row.RedirectURI,
		State:               row.State,
		Nonce:               row.Nonce,
		Scopes:              []string(row.Scopes),
		ResponseType:        row.ResponseType,
		CodeChallenge:       row.CodeChallenge,
		CodeChallengeMethod: row.CodeChallengeMethod,
		Prompt:              []string(row.Prompt),
		LoginHint:           row.LoginHint,
		MaxAgeSeconds:       row.MaxAgeSeconds,
		AccountID:           row.AccountID,
		SessionID:           row.SessionID,
		AuthTime:            row.AuthTime,
		Done:                row.Done,
		GoogleOutcome:       googleOutcome,
		GoogleOutcomeEmail:  row.GoogleOutcomeEmail,
		CreatedAt:           row.CreatedAt,
		ExpiresAt:           row.ExpiresAt,
		RevokedAt:           row.RevokedAt,
	}
}

// stringArray maps a PostgreSQL text[] column.
type stringArray []string

// Value writes the array literal, quoting every element so commas and braces in a value stay literal.
func (a stringArray) Value() (driver.Value, error) {
	escaper := strings.NewReplacer(`\`, `\\`, `"`, `\"`)

	quoted := make([]string, len(a))
	for i, s := range a {
		quoted[i] = `"` + escaper.Replace(s) + `"`
	}

	return "{" + strings.Join(quoted, ",") + "}", nil
}

// Scan reads the text form of a text[] that the driver returns.
func (a *stringArray) Scan(src any) error {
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

// parseTextArray reads a one-dimensional PostgreSQL array literal of text.
func parseTextArray(text string) ([]string, error) {
	if len(text) < 2 || text[0] != '{' || text[len(text)-1] != '}' {
		return nil, errors.New("scan text array: not an array literal")
	}

	body := text[1 : len(text)-1]
	if body == "" {
		return []string{}, nil
	}

	var (
		out      []string
		current  strings.Builder
		inQuotes bool
	)

	for i := 0; i < len(body); i++ {
		c := body[i]

		switch {
		case inQuotes && c == '\\' && i+1 < len(body):
			i++
			current.WriteByte(body[i])
		case c == '"':
			inQuotes = !inQuotes
		case c == ',' && !inQuotes:
			out = append(out, current.String())
			current.Reset()
		default:
			current.WriteByte(c)
		}
	}

	out = append(out, current.String())

	return out, nil
}
