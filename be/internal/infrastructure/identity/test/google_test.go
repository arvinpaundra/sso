package test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/domain/identity"
)

var subjectPattern = regexp.MustCompile(`^acc_[a-z2-7]{26}$`)

func adaAtGoogle() appidentity.GoogleProfile {
	return appidentity.GoogleProfile{
		Subject:       "google-ada",
		Email:         "Ada@Gmail.com",
		EmailVerified: true,
		Name:          "Ada Lovelace",
		PictureURL:    "https://lh3.googleusercontent.com/ada",
	}
}

func TestGoogleCreatesAccount(t *testing.T) {
	f := newFixture(t)

	got, err := f.google.Execute(context.Background(), adaAtGoogle())
	if err != nil {
		t.Fatalf("SignInWithGoogle error = %v", err)
	}

	if !subjectPattern.MatchString(got.Subject) {
		t.Errorf("Subject = %q, want acc_ and 26 lower-case base32 characters", got.Subject)
	}
	if got.Email != "ada@gmail.com" || got.Name != "Ada Lovelace" || got.PictureURL != "https://lh3.googleusercontent.com/ada" {
		t.Errorf("SignInWithGoogle = %+v", got)
	}
	if f.count(t, "accounts") != 1 || f.count(t, "identities") != 1 {
		t.Fatalf("accounts = %d, identities = %d; want 1 and 1", f.count(t, "accounts"), f.count(t, "identities"))
	}

	var row struct {
		Confirmed    bool
		HasPassword  bool
		Provider     string
		ProviderSubj string
	}
	err = f.db.
		Raw(`SELECT a.email_confirmed_at IS NOT NULL AS confirmed,
		            a.password_hash IS NOT NULL AS has_password,
		            i.provider,
		            i.provider_subject AS provider_subj
		     FROM accounts a JOIN identities i ON i.account_id = a.id`).
		Scan(&row).
		Error
	if err != nil {
		t.Fatal(err)
	}

	if !row.Confirmed || row.HasPassword || row.Provider != "google" || row.ProviderSubj != "google-ada" {
		t.Errorf("stored = %+v, want a confirmed email, no password, identity google/google-ada", row)
	}
}

func TestGoogleSameSubjectAfterEmailChange(t *testing.T) {
	f := newFixture(t)

	first, err := f.google.Execute(context.Background(), adaAtGoogle())
	if err != nil {
		t.Fatalf("first SignInWithGoogle error = %v", err)
	}

	changed := adaAtGoogle()
	changed.Email = "ada.lovelace@example.org"
	changed.Name = "Ada King"

	again, err := f.google.Execute(context.Background(), changed)
	if err != nil {
		t.Fatalf("second SignInWithGoogle error = %v", err)
	}

	if again.Subject != first.Subject || again.ID != first.ID {
		t.Fatalf("Subject = %q, want %q: the same Google login must reach the same Account", again.Subject, first.Subject)
	}
	if again.Email != "ada.lovelace@example.org" || again.Name != "Ada King" {
		t.Errorf("profile = %+v, want the email and name Google sent last", again)
	}
	if f.count(t, "accounts") != 1 || f.count(t, "identities") != 1 {
		t.Errorf("accounts = %d, identities = %d; want 1 and 1", f.count(t, "accounts"), f.count(t, "identities"))
	}
}

func TestGoogleRefusesPasswordEmail(t *testing.T) {
	f := newFixture(t)
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@gmail.com", true)
	f.seedPasswordAccount(t, "acc_bbbbbbbbbbbbbbbbbbbbbbbbbb", "unconfirmed@gmail.com", false)

	for _, email := range []string{"ADA@gmail.com", "unconfirmed@gmail.com"} {
		profile := adaAtGoogle()
		profile.Email = email

		_, err := f.google.Execute(context.Background(), profile)

		if !errors.Is(err, identity.ErrEmailHasPasswordAccount) {
			t.Fatalf("Google login with %s error = %v, want ErrEmailHasPasswordAccount", email, err)
		}
	}

	if f.count(t, "accounts") != 2 || f.count(t, "identities") != 0 {
		t.Errorf("accounts = %d, identities = %d; want 2 and 0: nothing created, nothing linked", f.count(t, "accounts"), f.count(t, "identities"))
	}
}

func TestGoogleKnownLoginIsNotJoinedByEmail(t *testing.T) {
	f := newFixture(t)
	googleID := f.seedGoogleAccount(t, "acc_cccccccccccccccccccccccccc", "grace@gmail.com", "google-grace")
	f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "grace@example.org", true)

	profile := adaAtGoogle()
	profile.Subject = "google-grace"
	profile.Email = "grace@example.org"

	got, err := f.google.Execute(context.Background(), profile)
	if err != nil {
		t.Fatalf("a known Google login whose new email has a password Account error = %v, want nil", err)
	}

	if got.ID != googleID {
		t.Errorf("ID = %d, want %d: a known Google login keeps its Account", got.ID, googleID)
	}
}

func TestGoogleSharesEmailWithGoogleAccount(t *testing.T) {
	f := newFixture(t)
	f.seedGoogleAccount(t, "acc_cccccccccccccccccccccccccc", "ada@gmail.com", "google-other")

	got, err := f.google.Execute(context.Background(), adaAtGoogle())
	if err != nil {
		t.Fatalf("SignInWithGoogle error = %v", err)
	}

	if got.Subject == "acc_cccccccccccccccccccccccccc" {
		t.Errorf("a new Google login joined another Google Account by email")
	}
	if f.count(t, "accounts") != 2 {
		t.Errorf("accounts = %d, want 2", f.count(t, "accounts"))
	}
}

func TestGoogleEmailNotVerified(t *testing.T) {
	f := newFixture(t)
	f.seedGoogleAccount(t, "acc_cccccccccccccccccccccccccc", "grace@gmail.com", "google-grace")

	unverified := adaAtGoogle()
	unverified.EmailVerified = false

	_, err := f.google.Execute(context.Background(), unverified)
	if !errors.Is(err, identity.ErrEmailNotVerified) {
		t.Fatalf("new login error = %v, want ErrEmailNotVerified", err)
	}

	known := adaAtGoogle()
	known.Subject = "google-grace"
	known.EmailVerified = false

	_, err = f.google.Execute(context.Background(), known)
	if !errors.Is(err, identity.ErrEmailNotVerified) {
		t.Fatalf("known login error = %v, want ErrEmailNotVerified", err)
	}

	if f.count(t, "accounts") != 1 || f.count(t, "identities") != 1 {
		t.Errorf("accounts = %d, identities = %d; want 1 and 1: nothing created", f.count(t, "accounts"), f.count(t, "identities"))
	}
}

// A deleted Account is masked: its Google login gets a fresh Account.
func TestGoogleAfterAccountDeleted(t *testing.T) {
	f := newFixture(t)

	first, err := f.google.Execute(context.Background(), adaAtGoogle())
	if err != nil {
		t.Fatalf("SignInWithGoogle error = %v", err)
	}

	err = f.db.Exec(`UPDATE accounts SET deleted_at = now(), email = '', name = '', picture_url = NULL WHERE id = ?`, first.ID).Error
	if err != nil {
		t.Fatal(err)
	}
	err = f.db.Exec(`UPDATE identities SET deleted_at = now(), provider_subject = '', email = '' WHERE account_id = ?`, first.ID).Error
	if err != nil {
		t.Fatal(err)
	}

	again, err := f.google.Execute(context.Background(), adaAtGoogle())
	if err != nil {
		t.Fatalf("SignInWithGoogle after deletion error = %v", err)
	}

	if again.ID == first.ID || again.Subject == first.Subject {
		t.Errorf("a deleted Account came back")
	}
}

func TestGetAccount(t *testing.T) {
	f := newFixture(t)
	id := f.seedPasswordAccount(t, "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ada@example.com", true)

	got, err := f.get.Execute(context.Background(), id)
	if err != nil {
		t.Fatalf("GetAccount error = %v", err)
	}
	if got.Subject != "acc_aaaaaaaaaaaaaaaaaaaaaaaaaa" || got.Name != "Ada Lovelace" || got.Email != "ada@example.com" {
		t.Errorf("GetAccount = %+v", got)
	}

	if err := f.db.Exec(`UPDATE accounts SET deleted_at = now() WHERE id = ?`, id).Error; err != nil {
		t.Fatal(err)
	}

	_, err = f.get.Execute(context.Background(), id)
	if !errors.Is(err, identity.ErrAccountNotFound) {
		t.Errorf("GetAccount of a deleted Account error = %v, want ErrAccountNotFound", err)
	}

	_, err = f.get.Execute(context.Background(), id+1000)
	if !errors.Is(err, identity.ErrAccountNotFound) {
		t.Errorf("GetAccount of an unknown id error = %v, want ErrAccountNotFound", err)
	}
}
