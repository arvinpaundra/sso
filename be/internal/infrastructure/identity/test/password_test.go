package test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

func TestHasherIsBcrypt(t *testing.T) {
	f := newFixture(t)

	hash, err := f.hasher.Hash(rightPassword)
	if err != nil {
		t.Fatalf("Hash error = %v", err)
	}

	if !strings.HasPrefix(hash, "$2a$12$") {
		t.Errorf("hash %q is not bcrypt at cost 12", hash)
	}
	if strings.Contains(hash, rightPassword) {
		t.Errorf("hash contains the password")
	}

	again, err := f.hasher.Hash(rightPassword)
	if err != nil {
		t.Fatalf("Hash error = %v", err)
	}
	if again == hash {
		t.Errorf("two hashes of one password are equal: no random salt")
	}

	ok, err := f.hasher.Verify(hash, rightPassword)
	if err != nil || !ok {
		t.Errorf("Verify(right) = %v, %v; want true, nil", ok, err)
	}

	ok, err = f.hasher.Verify(hash, "wrong")
	if err != nil || ok {
		t.Errorf("Verify(wrong) = %v, %v; want false, nil", ok, err)
	}

	// bcrypt reads only 72 bytes: longer passwords are refused when hashed and never match.
	long := strings.Repeat("a", 72)

	longHash, err := f.hasher.Hash(long)
	if err != nil {
		t.Fatalf("Hash of 72 bytes error = %v", err)
	}

	if _, err := f.hasher.Hash(long + "a"); err == nil {
		t.Errorf("Hash of 73 bytes error = nil, want an error")
	}

	ok, err = f.hasher.Verify(longHash, long+"a")
	if err != nil || ok {
		t.Errorf("Verify(73 bytes sharing the first 72) = %v, %v; want false, nil", ok, err)
	}
}

func TestSignInWithPassword(t *testing.T) {
	f := newFixture(t)
	id := f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)

	got, err := f.password.Execute(context.Background(), appidentity.SignInWithPasswordInput{
		Email:    " Ada@Example.com ",
		Password: rightPassword,
	})
	if err != nil {
		t.Fatalf("SignInWithPassword error = %v", err)
	}

	if got.ID != id || got.Subject != "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa" || got.Email != "ada@example.com" || got.Name != "Ada Lovelace" {
		t.Errorf("SignInWithPassword = %+v", got)
	}
}

func TestBadCredentialsAreOne(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)
	f.seedPasswordAccount(t, "acc_bbbbbbbbbbbbbbbbbbbbbbbbbb", "unconfirmed@example.com", false)
	f.seedGoogleAccount(t, "acc_cccccccccccccccccccccccccc", "grace@example.com", "google-grace")

	tests := []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", "ada@example.com", "wrong password"},
		{"no account", "nobody@example.com", rightPassword},
		{"account without a password", "grace@example.com", rightPassword},
		{"unconfirmed, wrong password", "unconfirmed@example.com", "wrong password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.password.Execute(context.Background(), appidentity.SignInWithPasswordInput{
				Email:    tt.email,
				Password: tt.password,
			})

			if !errors.Is(err, identity.ErrBadCredentials) {
				t.Fatalf("error = %v, want ErrBadCredentials", err)
			}
		})
	}
}

func TestEmailNotConfirmed(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_bbbbbbbbbbbbbbbbbbbbbbbbbb", "unconfirmed@example.com", false)

	_, err := f.password.Execute(context.Background(), appidentity.SignInWithPasswordInput{
		Email:    "unconfirmed@example.com",
		Password: rightPassword,
	})

	if !errors.Is(err, identity.ErrEmailNotConfirmed) {
		t.Fatalf("error = %v, want ErrEmailNotConfirmed", err)
	}
}

func (f fixture) attempt(t *testing.T, email, password string) error {
	t.Helper()

	_, err := f.password.Execute(context.Background(), appidentity.SignInWithPasswordInput{
		Email:    email,
		Password: password,
	})

	return err
}

// TestLockout: 5 wrong passwords within 15 minutes lock the email
// until 15 minutes after the 5th, even for the right password.
func TestLockout(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)
	start := f.clock.now

	for _, minute := range []int{0, 1, 2, 3, 10} {
		f.clock.now = start.Add(time.Duration(minute) * time.Minute)

		if err := f.attempt(t, "ada@example.com", "wrong"); !errors.Is(err, identity.ErrBadCredentials) {
			t.Fatalf("wrong password at +%dm error = %v, want ErrBadCredentials", minute, err)
		}
	}

	f.clock.now = start.Add(16 * time.Minute)
	if err := f.attempt(t, "ADA@example.com", rightPassword); !errors.Is(err, identity.ErrLocked) {
		t.Fatalf("right password 6 minutes after the 5th failure error = %v, want ErrLocked", err)
	}

	f.clock.now = start.Add(25*time.Minute - time.Second)
	if err := f.attempt(t, "ada@example.com", rightPassword); !errors.Is(err, identity.ErrLocked) {
		t.Fatalf("right password just before 15 minutes after the 5th failure error = %v, want ErrLocked", err)
	}

	f.clock.now = start.Add(25 * time.Minute)
	if err := f.attempt(t, "ada@example.com", rightPassword); err != nil {
		t.Fatalf("right password 15 minutes after the 5th failure error = %v, want nil", err)
	}
}

func TestFourFailuresDoNotLock(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)

	for range 4 {
		_ = f.attempt(t, "ada@example.com", "wrong")
	}

	if err := f.attempt(t, "ada@example.com", rightPassword); err != nil {
		t.Fatalf("right password after 4 failures error = %v, want nil", err)
	}
}

func TestFailuresOutsideTheWindowDoNotLock(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)
	start := f.clock.now

	for _, minute := range []int{0, 5, 10, 16, 20} {
		f.clock.now = start.Add(time.Duration(minute) * time.Minute)
		_ = f.attempt(t, "ada@example.com", "wrong")
	}

	f.clock.now = start.Add(21 * time.Minute)
	if err := f.attempt(t, "ada@example.com", rightPassword); err != nil {
		t.Fatalf("5 failures spread over 20 minutes locked the email: error = %v", err)
	}
}

func TestLockoutCountsEmailsWithoutAccount(t *testing.T) {
	f := newFixture(t)

	for range 5 {
		if err := f.attempt(t, "nobody@example.com", "wrong"); !errors.Is(err, identity.ErrBadCredentials) {
			t.Fatalf("error = %v, want ErrBadCredentials", err)
		}
	}

	if err := f.attempt(t, "nobody@example.com", "wrong"); !errors.Is(err, identity.ErrLocked) {
		t.Fatalf("6th attempt for an email with no account error = %v, want ErrLocked", err)
	}

	if f.count(t, "sign_in_failures") != 5 {
		t.Errorf("sign_in_failures = %d rows, want 5: a refused attempt is not a failure", f.count(t, "sign_in_failures"))
	}
}

func TestLockoutIsPerEmail(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)

	for range 5 {
		_ = f.attempt(t, "someone@example.com", "wrong")
	}

	if err := f.attempt(t, "ada@example.com", rightPassword); err != nil {
		t.Fatalf("another email's failures locked ada@example.com: error = %v", err)
	}
}

func TestClearedFailuresDoNotLock(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)

	for range 5 {
		_ = f.attempt(t, "ada@example.com", "wrong")
	}

	if err := f.db.Exec(`UPDATE sign_in_failures SET cleared_at = ? WHERE email = 'ada@example.com'`, f.clock.now).Error; err != nil {
		t.Fatal(err)
	}

	if err := f.attempt(t, "ada@example.com", rightPassword); err != nil {
		t.Fatalf("cleared failures still lock the email: error = %v", err)
	}
}
