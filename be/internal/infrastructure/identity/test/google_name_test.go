package test

import (
	"context"
	"testing"

	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
)

// googleSignIn signs the profile in and fails the test on an error.
func googleSignIn(t *testing.T, f fixture, profile appidentity.GoogleProfile) appidentity.AccountView {
	t.Helper()

	got, err := f.google.Execute(context.Background(), profile)
	if err != nil {
		t.Fatalf("SignInWithGoogle error = %v", err)
	}

	return got
}

func TestGoogleKeepsANameThePersonChanged(t *testing.T) {
	f := newFixture(t)
	first := googleSignIn(t, f, adaAtGoogle())

	if err := f.db.Exec(`UPDATE accounts SET name = 'Ada King' WHERE id = ?`, first.ID).Error; err != nil {
		t.Fatal(err)
	}

	// Twice with different names at Google: the first sign-in must not make the second one forget.
	for _, name := range []string{"Ada L.", "Countess Ada"} {
		profile := adaAtGoogle()
		profile.Name = name
		profile.Email = "ada.king@example.org"
		profile.PictureURL = "https://lh3.googleusercontent.com/ada-king"

		got := googleSignIn(t, f, profile)

		if got.ID != first.ID || got.Name != "Ada King" {
			t.Errorf("with %q at Google: Account %d, name %q; want %d, Ada King", name, got.ID, got.Name, first.ID)
		}
		if got.Email != "ada.king@example.org" || got.PictureURL != "https://lh3.googleusercontent.com/ada-king" {
			t.Errorf("with %q at Google: %+v, want the email and picture Google sent", name, got)
		}

		stored, err := f.get.Execute(context.Background(), first.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored != got {
			t.Errorf("stored = %+v, want %+v", stored, got)
		}
	}
}

func TestGoogleKeepsANameChangedAfterOnlyOneSignIn(t *testing.T) {
	f := newFixture(t)
	first := googleSignIn(t, f, adaAtGoogle())

	if err := f.db.Exec(`UPDATE accounts SET name = 'Ada King' WHERE id = ?`, first.ID).Error; err != nil {
		t.Fatal(err)
	}

	if got := googleSignIn(t, f, adaAtGoogle()); got.Name != "Ada King" {
		t.Errorf("name = %q, want Ada King, which the Person typed", got.Name)
	}
}

func TestGoogleNameFollowsWhileThePersonNeverChangedIt(t *testing.T) {
	f := newFixture(t)
	googleSignIn(t, f, adaAtGoogle())

	for _, name := range []string{"Ada L.", "Countess Ada", "Ada Lovelace"} {
		profile := adaAtGoogle()
		profile.Name = name

		if got := googleSignIn(t, f, profile); got.Name != name {
			t.Errorf("name = %q, want %q, as at Google", got.Name, name)
		}
	}
}

// A Google login with no recorded name can't tell a change, so its Account follows Google.
func TestGoogleNameFollowsWithNoRecordedName(t *testing.T) {
	f := newFixture(t)
	f.seedGoogleAccount(t, "acc_cccccccccccccccccccccccccc", "grace@gmail.com", "google-grace")

	for _, name := range []string{"Grace B. Hopper", "Admiral Hopper"} {
		profile := adaAtGoogle()
		profile.Subject = "google-grace"
		profile.Name = name

		if got := googleSignIn(t, f, profile); got.Name != name {
			t.Errorf("name = %q, want %q, as at Google", got.Name, name)
		}
	}
}
