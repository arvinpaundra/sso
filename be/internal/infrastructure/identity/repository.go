// Package identity stores Accounts, Identities and Sign-in Failures with GORM.
package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// accountModel is the accounts table. Nullable columns are pointers, so NULL stays NULL.
type accountModel struct {
	ID               int64      `gorm:"column:id;primaryKey"`
	Subject          string     `gorm:"column:subject"`
	Name             string     `gorm:"column:name"`
	Email            string     `gorm:"column:email"`
	EmailConfirmedAt *time.Time `gorm:"column:email_confirmed_at"`
	PasswordHash     *string    `gorm:"column:password_hash"`
	PictureURL       *string    `gorm:"column:picture_url"`
}

func (accountModel) TableName() string {
	return "accounts"
}

// identityModel is the identities table: one provider login of an Account.
type identityModel struct {
	ID              int64  `gorm:"column:id;primaryKey"`
	AccountID       int64  `gorm:"column:account_id"`
	Provider        string `gorm:"column:provider"`
	ProviderSubject string `gorm:"column:provider_subject"`
	Email           string `gorm:"column:email"`
}

func (identityModel) TableName() string {
	return "identities"
}

// signInFailureModel is the sign_in_failures table.
type signInFailureModel struct {
	ID       int64     `gorm:"column:id;primaryKey"`
	Email    string    `gorm:"column:email"`
	FailedAt time.Time `gorm:"column:failed_at"`
}

func (signInFailureModel) TableName() string {
	return "sign_in_failures"
}

// Repository implements identity.AccountReader and identity.SignInFailureStore.
type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindByID(ctx context.Context, id int64) (*identity.Account, error) {
	var row accountModel

	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&row).
		Error

	return toAccount(row, err)
}

func (r *Repository) FindByPasswordEmail(ctx context.Context, email string) (*identity.Account, error) {
	var row accountModel

	err := r.db.WithContext(ctx).
		Where("email = ? AND password_hash IS NOT NULL AND deleted_at IS NULL", email).
		Take(&row).
		Error

	return toAccount(row, err)
}

// FindByIdentity locks the Account row, since the callers that find it go on to update it.
func (r *Repository) FindByIdentity(ctx context.Context, provider, providerSubject string) (*identity.Account, error) {
	var row accountModel

	err := r.db.WithContext(ctx).
		Model(&accountModel{}).
		Select("accounts.*").
		Joins("JOIN identities ON identities.account_id = accounts.id AND identities.deleted_at IS NULL").
		Where("identities.provider = ? AND identities.provider_subject = ?", provider, providerSubject).
		Where("accounts.deleted_at IS NULL").
		Clauses(clause.Locking{
			Strength: "UPDATE",
			Table:    clause.Table{Name: clause.CurrentTable},
		}).
		Take(&row).
		Error

	return toAccount(row, err)
}

func (r *Repository) Record(ctx context.Context, email string, at time.Time) error {
	row := signInFailureModel{
		Email:    email,
		FailedAt: at,
	}

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("insert sign-in failure: %w", err)
	}

	return nil
}

// ListSince returns the failure times of an email from since on, oldest first. Cleared failures are left out.
func (r *Repository) ListSince(ctx context.Context, email string, since time.Time) ([]time.Time, error) {
	var failedAt []time.Time

	err := r.db.WithContext(ctx).
		Model(&signInFailureModel{}).
		Where("email = ? AND failed_at >= ? AND cleared_at IS NULL", email, since).
		Order("failed_at").
		Pluck("failed_at", &failedAt).
		Error
	if err != nil {
		return nil, fmt.Errorf("list sign-in failures: %w", err)
	}

	return failedAt, nil
}

// UnitOfWork implements identity.UnitOfWork.
type UnitOfWork struct {
	db *gorm.DB
}

func NewUnitOfWork(db *gorm.DB) *UnitOfWork {
	return &UnitOfWork{db: db}
}

func (u *UnitOfWork) Begin(ctx context.Context) (identity.Tx, error) {
	tx := u.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, fmt.Errorf("begin transaction: %w", tx.Error)
	}

	return &transaction{db: tx}, nil
}

// transaction implements identity.Tx on one GORM transaction.
type transaction struct {
	db *gorm.DB
}

func (t *transaction) Accounts() identity.AccountReader {
	return &Repository{db: t.db}
}

// CreateGoogleAccount inserts the Account and its Google Identity. The Account gets its ID.
func (t *transaction) CreateGoogleAccount(ctx context.Context, account *identity.Account, providerSubject string) error {
	row := accountModel{
		Subject:          string(account.Subject),
		Name:             account.Name,
		Email:            account.Email,
		EmailConfirmedAt: account.EmailConfirmedAt,
		PictureURL:       nullableString(account.PictureURL),
	}

	if err := t.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("insert account: %w", err)
	}

	account.ID = row.ID

	link := identityModel{
		AccountID:       row.ID,
		Provider:        identity.ProviderGoogle,
		ProviderSubject: providerSubject,
		Email:           account.Email,
	}

	if err := t.db.WithContext(ctx).Create(&link).Error; err != nil {
		return fmt.Errorf("insert identity: %w", err)
	}

	return nil
}

// UpdateProfile writes the name, email and picture of an Account. Updates name their columns,
// since a struct update would skip the empty picture that clears it.
func (t *transaction) UpdateProfile(ctx context.Context, account *identity.Account) error {
	err := t.db.WithContext(ctx).
		Model(&accountModel{}).
		Where("id = ? AND deleted_at IS NULL", account.ID).
		Updates(map[string]any{
			"name":        account.Name,
			"email":       account.Email,
			"picture_url": nullableString(account.PictureURL),
			"updated_at":  gorm.Expr("now()"),
		}).
		Error
	if err != nil {
		return fmt.Errorf("update account profile: %w", err)
	}

	return nil
}

func (t *transaction) Commit() error {
	return t.db.Commit().Error
}

func (t *transaction) Rollback() error {
	return t.db.Rollback().Error
}

// toAccount maps a row to the domain, and a missing row to identity.ErrAccountNotFound.
func toAccount(row accountModel, err error) (*identity.Account, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, identity.ErrAccountNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find account: %w", err)
	}

	return &identity.Account{
		ID:               row.ID,
		Subject:          identity.Subject(row.Subject),
		Name:             row.Name,
		Email:            row.Email,
		EmailConfirmedAt: row.EmailConfirmedAt,
		PasswordHash:     derefString(row.PasswordHash),
		PictureURL:       derefString(row.PictureURL),
	}, nil
}

// nullableString maps an empty string to NULL.
func nullableString(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
