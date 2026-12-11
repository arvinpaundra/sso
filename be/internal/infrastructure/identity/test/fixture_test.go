package test

import (
	"testing"
	"time"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/database/databasetest"
	infraidentity "github.com/arvinpaundra/sso/internal/infrastructure/identity"
	"gorm.io/gorm"
)

const rightPassword = "correct horse battery"

type clock struct {
	now time.Time
}

func (c *clock) Now() time.Time {
	return c.now
}

type fixture struct {
	db       *gorm.DB
	clock    *clock
	hasher   *infraidentity.Argon2idHasher
	password *appidentity.SignInWithPassword
	google   *appidentity.SignInWithGoogle
	get      *appidentity.GetAccount
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	if testing.Short() {
		t.Skip("needs PostgreSQL")
	}

	db := databasetest.New(t)
	c := &clock{now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	repo := infraidentity.NewRepository(db)
	hasher := infraidentity.NewArgon2idHasher()

	return fixture{
		db:       db,
		clock:    c,
		hasher:   hasher,
		password: appidentity.NewSignInWithPassword(repo, repo, hasher, c),
		google:   appidentity.NewSignInWithGoogle(infraidentity.NewUnitOfWork(db), c),
		get:      appidentity.NewGetAccount(repo),
	}
}

// seedPasswordAccount inserts an Account that signs in with rightPassword and returns its id.
func (f fixture) seedPasswordAccount(t *testing.T, subject, email string, confirmed bool) int64 {
	t.Helper()

	hash, err := f.hasher.Hash(rightPassword)
	if err != nil {
		t.Fatalf("Hash error = %v", err)
	}

	var confirmedAt *time.Time
	if confirmed {
		confirmedAt = &f.clock.now
	}

	var id int64
	err = f.db.
		Raw(`INSERT INTO accounts (subject, name, email, email_confirmed_at, password_hash)
		     VALUES (?, 'Ada Lovelace', ?, ?, ?)
		     RETURNING id`,
			subject,
			email,
			confirmedAt,
			hash,
		).
		Scan(&id).
		Error
	if err != nil {
		t.Fatal(err)
	}

	return id
}

// seedGoogleAccount inserts an Account with a Google Identity and no password, and returns its id.
func (f fixture) seedGoogleAccount(t *testing.T, subject, email, googleSub string) int64 {
	t.Helper()

	var id int64
	err := f.db.
		Raw(`INSERT INTO accounts (subject, name, email, email_confirmed_at)
		     VALUES (?, 'Grace Hopper', ?, now())
		     RETURNING id`,
			subject,
			email,
		).
		Scan(&id).
		Error
	if err != nil {
		t.Fatal(err)
	}

	err = f.db.
		Exec(`INSERT INTO identities (account_id, provider, provider_subject, email) VALUES (?, 'google', ?, ?)`,
			id,
			googleSub,
			email,
		).
		Error
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func (f fixture) count(t *testing.T, table string) int64 {
	t.Helper()

	var n int64
	if err := f.db.Raw(`SELECT count(*) FROM ` + table).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}

	return n
}
