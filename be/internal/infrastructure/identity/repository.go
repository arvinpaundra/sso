// Package identity stores Accounts, Identities and Sign-in Failures with GORM.
package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	infraclient "github.com/arvinpaundra/sso/internal/infrastructure/client"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	infrasession "github.com/arvinpaundra/sso/internal/infrastructure/session"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// accountModel is the accounts table. Nullable columns are pointers, so NULL stays NULL.
// SignsInWithGoogle and GoogleName are read from a subquery or a join only; they are never written.
type accountModel struct {
	ID                int64      `gorm:"column:id;primaryKey"`
	Subject           string     `gorm:"column:subject"`
	Name              string     `gorm:"column:name"`
	Email             string     `gorm:"column:email"`
	EmailConfirmedAt  *time.Time `gorm:"column:email_confirmed_at"`
	PasswordHash      *string    `gorm:"column:password_hash"`
	PictureURL        *string    `gorm:"column:picture_url"`
	SignsInWithGoogle bool       `gorm:"->;column:signs_in_with_google"`
	GoogleName        *string    `gorm:"->;column:google_name"`
}

func (accountModel) TableName() string {
	return "accounts"
}

// confirmationLinkModel is the email_confirmations table. Only the hash of the token is stored.
type confirmationLinkModel struct {
	ID            int64      `gorm:"column:id;primaryKey"`
	TokenHash     []byte     `gorm:"column:token_hash"`
	AccountID     int64      `gorm:"column:account_id"`
	ClientID      *int64     `gorm:"column:client_id"`
	AuthRequestID *string    `gorm:"column:auth_request_id"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	ExpiresAt     time.Time  `gorm:"column:expires_at"`
	UsedAt        *time.Time `gorm:"column:used_at"`
	RevokedAt     *time.Time `gorm:"column:revoked_at"`
}

func (confirmationLinkModel) TableName() string {
	return "email_confirmations"
}

// identityModel is the identities table: one provider login of an Account. Name is the name the
// provider sent at the last sign-in, NULL when none was recorded.
type identityModel struct {
	ID              int64   `gorm:"column:id;primaryKey"`
	AccountID       int64   `gorm:"column:account_id"`
	Provider        string  `gorm:"column:provider"`
	ProviderSubject string  `gorm:"column:provider_subject"`
	Email           string  `gorm:"column:email"`
	Name            *string `gorm:"column:name"`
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
	return findByID(r.db.WithContext(ctx), id, false)
}

func (r *Repository) FindByPasswordEmail(ctx context.Context, email string) (*identity.Account, error) {
	var row accountModel

	err := r.db.WithContext(ctx).
		Where("email = ? AND password_hash IS NOT NULL AND deleted_at IS NULL", email).
		Take(&row).
		Error

	return toAccount(row, err)
}

// FindByEmail returns the live Account of an email, the password Account first. The subquery
// tells whether a Google Identity is linked to it.
func (r *Repository) FindByEmail(ctx context.Context, email string) (*identity.Account, error) {
	return findByEmail(r.db.WithContext(ctx), email, false)
}

// findByEmail reads the live Account of an email, the password one first. It locks the row when
// asked to.
func findByEmail(db *gorm.DB, email string, lock bool) (*identity.Account, error) {
	var row accountModel

	query := db.
		Select(
			"accounts.*, EXISTS (SELECT 1 FROM identities WHERE identities.account_id = accounts.id "+
				"AND identities.provider = ? AND identities.deleted_at IS NULL) AS signs_in_with_google",
			identity.ProviderGoogle,
		).
		Where("accounts.email = ? AND accounts.deleted_at IS NULL", email).
		Order("accounts.password_hash IS NULL, accounts.id")

	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	err := query.Take(&row).Error

	return toAccount(row, err)
}

// findByID reads the live Account with the given ID. It locks the row when asked to.
func findByID(db *gorm.DB, id int64, lock bool) (*identity.Account, error) {
	var row accountModel

	query := db.
		Where("id = ? AND deleted_at IS NULL", id)

	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	err := query.Take(&row).Error

	return toAccount(row, err)
}

// FindByIdentity locks the Account row, since the callers that find it go on to update it. It reads
// the name the Google Identity recorded with the Account, and locks nothing else.
func (r *Repository) FindByIdentity(ctx context.Context, provider, providerSubject string) (*identity.Account, error) {
	var row accountModel

	err := r.db.WithContext(ctx).
		Model(&accountModel{}).
		Select("accounts.*, identities.name AS google_name").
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

// FindByTokenHash locks the link row, since the callers that find it go on to use it.
func (r *Repository) FindByTokenHash(ctx context.Context, tokenHash []byte) (*identity.ConfirmationLink, error) {
	var row confirmationLinkModel

	err := r.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Take(&row).
		Error

	return toLink(row, err)
}

// Newest locks the Account's newest link, since a new link replaces it.
func (r *Repository) Newest(ctx context.Context, accountID int64) (*identity.ConfirmationLink, error) {
	var row confirmationLinkModel

	err := r.db.WithContext(ctx).
		Where("account_id = ?", accountID).
		Order("created_at DESC, id DESC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Take(&row).
		Error

	return toLink(row, err)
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

func (t *transaction) Links() identity.ConfirmationLinkReader {
	return &Repository{db: t.db}
}

func (t *transaction) Resets() identity.ResetLinkReader {
	return &ResetLinks{db: t.db}
}

// LockAccountByEmail locks the live Account of the email, so that the requests for it run one at a time.
func (t *transaction) LockAccountByEmail(ctx context.Context, email string) (*identity.Account, error) {
	return findByEmail(t.db.WithContext(ctx), email, true)
}

// LockAccountByID locks the live Account with the given ID.
func (t *transaction) LockAccountByID(ctx context.Context, id int64) (*identity.Account, error) {
	return findByID(t.db.WithContext(ctx), id, true)
}

// ChangePassword writes the password hash and the email confirmation of an Account. It names its
// columns, so that the update can never touch the rest of the row.
func (t *transaction) ChangePassword(ctx context.Context, account *identity.Account) error {
	err := t.db.WithContext(ctx).
		Model(&accountModel{}).
		Where("id = ? AND deleted_at IS NULL", account.ID).
		Updates(map[string]any{
			"password_hash":      account.PasswordHash,
			"email_confirmed_at": account.EmailConfirmedAt,
			"updated_at":         gorm.Expr("now()"),
		}).
		Error
	if err != nil {
		return fmt.Errorf("change account password: %w", err)
	}

	return nil
}

// ClearSignInFailures stamps cleared_at on the email's failures that are not cleared yet. The rows are
// kept, so the history of failures stays.
func (t *transaction) ClearSignInFailures(ctx context.Context, email string, at time.Time) error {
	err := t.db.WithContext(ctx).
		Model(&signInFailureModel{}).
		Where("email = ? AND cleared_at IS NULL", email).
		Updates(map[string]any{"cleared_at": at}).
		Error
	if err != nil {
		return fmt.Errorf("clear sign-in failures: %w", err)
	}

	return nil
}

// EndSessions ends the Account's live SSO Sessions in this transaction, with the logout notices they owe.
func (t *transaction) EndSessions(ctx context.Context, accountID int64, at time.Time) error {
	return infrasession.RevokeAccountSessions(t.db.WithContext(ctx), accountID, at)
}

// CreateResetLink inserts a reset link or a notice. The row gets its ID.
func (t *transaction) CreateResetLink(ctx context.Context, link *identity.ResetLink) error {
	row := resetLinkModel{
		TokenHash:     link.TokenHash,
		AccountID:     link.AccountID,
		ClientID:      link.ClientID,
		AuthRequestID: link.AuthRequestID,
		CreatedAt:     link.CreatedAt,
		ExpiresAt:     link.ExpiresAt,
	}

	if err := t.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("insert reset link: %w", err)
	}

	link.ID = row.ID

	return nil
}

// RevokeResetLinks stamps revoked_at on the Account's reset links that are neither used nor revoked.
func (t *transaction) RevokeResetLinks(ctx context.Context, accountID int64, at time.Time) error {
	err := t.db.WithContext(ctx).
		Model(&resetLinkModel{}).
		Where("account_id = ? AND used_at IS NULL AND revoked_at IS NULL", accountID).
		Updates(map[string]any{"revoked_at": at}).
		Error
	if err != nil {
		return fmt.Errorf("revoke reset links: %w", err)
	}

	return nil
}

// MarkResetLinkUsed stamps used_at with the time the domain set on the link.
func (t *transaction) MarkResetLinkUsed(ctx context.Context, link *identity.ResetLink) error {
	err := t.db.WithContext(ctx).
		Model(&resetLinkModel{}).
		Where("id = ?", link.ID).
		Updates(map[string]any{"used_at": link.UsedAt}).
		Error
	if err != nil {
		return fmt.Errorf("mark reset link used: %w", err)
	}

	return nil
}

// CreatePasswordAccount inserts an Account that signs in with a password. The Account gets its ID.
func (t *transaction) CreatePasswordAccount(ctx context.Context, account *identity.Account) error {
	row := accountModel{
		Subject:      string(account.Subject),
		Name:         account.Name,
		Email:        account.Email,
		PasswordHash: nullableString(account.PasswordHash),
	}

	if err := t.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("insert password account: %w", err)
	}

	account.ID = row.ID

	return nil
}

// ChangeName writes the name of an Account and its updated time. It names its columns, so that the
// update can never touch the email, the picture or the Google name.
func (t *transaction) ChangeName(ctx context.Context, account *identity.Account) error {
	err := t.db.WithContext(ctx).
		Model(&accountModel{}).
		Where("id = ? AND deleted_at IS NULL", account.ID).
		Updates(map[string]any{
			"name":       account.Name,
			"updated_at": gorm.Expr("now()"),
		}).
		Error
	if err != nil {
		return fmt.Errorf("change account name: %w", err)
	}

	return nil
}

// ConfirmAccount writes the email's confirmation time. It names its column, so that an update
// can never touch the rest of the row.
func (t *transaction) ConfirmAccount(ctx context.Context, account *identity.Account) error {
	err := t.db.WithContext(ctx).
		Model(&accountModel{}).
		Where("id = ? AND deleted_at IS NULL", account.ID).
		Updates(map[string]any{
			"email_confirmed_at": account.EmailConfirmedAt,
			"updated_at":         gorm.Expr("now()"),
		}).
		Error
	if err != nil {
		return fmt.Errorf("confirm account email: %w", err)
	}

	return nil
}

// CreateConfirmationLink inserts a link. The link gets its ID.
func (t *transaction) CreateConfirmationLink(ctx context.Context, link *identity.ConfirmationLink) error {
	row := confirmationLinkModel{
		TokenHash:     link.TokenHash,
		AccountID:     link.AccountID,
		ClientID:      link.ClientID,
		AuthRequestID: link.AuthRequestID,
		CreatedAt:     link.CreatedAt,
		ExpiresAt:     link.ExpiresAt,
	}

	if err := t.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("insert confirmation link: %w", err)
	}

	link.ID = row.ID

	return nil
}

// RevokeConfirmationLinks stamps revoked_at on the Account's links that are neither used nor revoked.
func (t *transaction) RevokeConfirmationLinks(ctx context.Context, accountID int64, at time.Time) error {
	err := t.db.WithContext(ctx).
		Model(&confirmationLinkModel{}).
		Where("account_id = ? AND used_at IS NULL AND revoked_at IS NULL", accountID).
		Updates(map[string]any{"revoked_at": at}).
		Error
	if err != nil {
		return fmt.Errorf("revoke confirmation links: %w", err)
	}

	return nil
}

// MarkConfirmationLinkUsed stamps used_at with the time the domain set on the link.
func (t *transaction) MarkConfirmationLinkUsed(ctx context.Context, link *identity.ConfirmationLink) error {
	err := t.db.WithContext(ctx).
		Model(&confirmationLinkModel{}).
		Where("id = ?", link.ID).
		Updates(map[string]any{"used_at": link.UsedAt}).
		Error
	if err != nil {
		return fmt.Errorf("mark confirmation link used: %w", err)
	}

	return nil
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
		Name:            nullableString(account.GoogleName),
	}

	if err := t.db.WithContext(ctx).Create(&link).Error; err != nil {
		return fmt.Errorf("insert identity: %w", err)
	}

	return nil
}

// UpdateProfile writes the name, email and picture of an Account, and the name Google sent on its live
// Google Identity. Updates name their columns, since a struct update would skip the empty picture that
// clears it.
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

	err = t.db.WithContext(ctx).
		Model(&identityModel{}).
		Where("account_id = ? AND provider = ? AND deleted_at IS NULL", account.ID, identity.ProviderGoogle).
		Updates(map[string]any{
			"name": nullableString(account.GoogleName),
		}).
		Error
	if err != nil {
		return fmt.Errorf("update google identity name: %w", err)
	}

	return nil
}

// OweAccountDeletedNotices owes the deletion notices of the Account in this transaction.
func (t *transaction) OweAccountDeletedNotices(ctx context.Context, accountID int64, at time.Time) error {
	return infrasession.OweAccountDeleted(t.db.WithContext(ctx), accountID, at)
}

// RevokeConnections ends the Account's live Connections in this transaction.
func (t *transaction) RevokeConnections(ctx context.Context, accountID int64, at time.Time) error {
	return infraclient.RevokeAccountConnections(t.db.WithContext(ctx), accountID, at)
}

// RevokeAuthRequests revokes the Account's Auth Requests in this transaction.
func (t *transaction) RevokeAuthRequests(ctx context.Context, accountID int64, at time.Time) error {
	return infragrant.RevokeAccountAuthRequests(t.db.WithContext(ctx), accountID, at)
}

// ForgetEmail blanks the email in the Account's Sign-in Failures and in the Auth Requests that keep it.
// The failures are kept, with cleared_at stamped on those that were not cleared yet.
func (t *transaction) ForgetEmail(ctx context.Context, accountID int64, email string, at time.Time) error {
	db := t.db.WithContext(ctx)

	err := db.
		Model(&signInFailureModel{}).
		Where("email = ?", email).
		Updates(map[string]any{
			"email":      "",
			"cleared_at": gorm.Expr("COALESCE(cleared_at, ?)", at),
		}).
		Error
	if err != nil {
		return fmt.Errorf("forget email in sign-in failures: %w", err)
	}

	return infragrant.ForgetEmail(db, accountID, email)
}

// DeleteIdentities ends the Account's live Identities. Their provider subject, email and name are blanked,
// so the same provider login can start a new Account, and the rows stay.
func (t *transaction) DeleteIdentities(ctx context.Context, accountID int64, at time.Time) error {
	err := t.db.WithContext(ctx).
		Model(&identityModel{}).
		Where("account_id = ? AND deleted_at IS NULL", accountID).
		Updates(map[string]any{
			"deleted_at":       at,
			"provider_subject": "",
			"email":            "",
			"name":             nil,
		}).
		Error
	if err != nil {
		return fmt.Errorf("delete identities: %w", err)
	}

	return nil
}

// DeleteAccount saves a deleted Account: its deleted_at and updated_at, and the blanked name, email,
// password and picture. It names its columns, so that the update can never touch the rest of the row.
func (t *transaction) DeleteAccount(ctx context.Context, account *identity.Account) error {
	err := t.db.WithContext(ctx).
		Model(&accountModel{}).
		Where("id = ? AND deleted_at IS NULL", account.ID).
		Updates(map[string]any{
			"deleted_at":    account.DeletedAt,
			"updated_at":    account.DeletedAt,
			"name":          account.Name,
			"email":         account.Email,
			"password_hash": nullableString(account.PasswordHash),
			"picture_url":   nullableString(account.PictureURL),
		}).
		Error
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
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
		ID:                row.ID,
		Subject:           identity.Subject(row.Subject),
		Name:              row.Name,
		Email:             row.Email,
		EmailConfirmedAt:  row.EmailConfirmedAt,
		PasswordHash:      derefString(row.PasswordHash),
		PictureURL:        derefString(row.PictureURL),
		SignsInWithGoogle: row.SignsInWithGoogle,
		GoogleName:        derefString(row.GoogleName),
	}, nil
}

// toLink maps a row to the domain, and a missing row to identity.ErrConfirmationLinkNotFound.
func toLink(row confirmationLinkModel, err error) (*identity.ConfirmationLink, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, identity.ErrConfirmationLinkNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find confirmation link: %w", err)
	}

	return &identity.ConfirmationLink{
		ID:            row.ID,
		TokenHash:     row.TokenHash,
		AccountID:     row.AccountID,
		ClientID:      row.ClientID,
		AuthRequestID: row.AuthRequestID,
		CreatedAt:     row.CreatedAt,
		ExpiresAt:     row.ExpiresAt,
		UsedAt:        row.UsedAt,
		RevokedAt:     row.RevokedAt,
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
