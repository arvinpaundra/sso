package test

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

var linkStart = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

func newLink() *identity.ConfirmationLink {
	return identity.NewConfirmationLink(7, nil, nil, identity.TokenHash("token"), linkStart)
}

func TestNewConfirmationLinkExpiresAfter24Hours(t *testing.T) {
	link := newLink()

	if want := linkStart.Add(24 * time.Hour); !link.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", link.ExpiresAt, want)
	}
}

func TestLiveAt(t *testing.T) {
	used := linkStart.Add(time.Minute)

	tests := []struct {
		name string
		link func() *identity.ConfirmationLink
		at   time.Time
		want bool
	}{
		{"fresh link", newLink, linkStart, true},
		{"just before expiry", newLink, linkStart.Add(24*time.Hour - time.Second), true},
		{"at expiry", newLink, linkStart.Add(24 * time.Hour), false},
		{"used", func() *identity.ConfirmationLink {
			link := newLink()
			link.UsedAt = &used

			return link
		}, linkStart, false},
		{"revoked", func() *identity.ConfirmationLink {
			link := newLink()
			link.RevokedAt = &used

			return link
		}, linkStart, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.link().LiveAt(tt.at); got != tt.want {
				t.Fatalf("LiveAt = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUseMarksALiveLinkOnce(t *testing.T) {
	link := newLink()

	if err := link.Use(linkStart); err != nil {
		t.Fatalf("Use of a live link = %v, want nil", err)
	}
	if link.UsedAt == nil {
		t.Fatal("Use left the link unused")
	}

	if err := link.Use(linkStart); !errors.Is(err, identity.ErrConfirmationLinkExpired) {
		t.Fatalf("second Use = %v, want ErrConfirmationLinkExpired", err)
	}
}

func TestUseRefusesAnExpiredLink(t *testing.T) {
	link := newLink()

	err := link.Use(linkStart.Add(24 * time.Hour))
	if !errors.Is(err, identity.ErrConfirmationLinkExpired) {
		t.Fatalf("Use after 24 hours = %v, want ErrConfirmationLinkExpired", err)
	}
	if link.UsedAt != nil {
		t.Fatal("an expired link was marked used")
	}
}

func TestCanSendNewLinkAtMostOncePerMinute(t *testing.T) {
	newest := newLink()

	tests := []struct {
		name   string
		newest *identity.ConfirmationLink
		at     time.Time
		want   bool
	}{
		{"no link yet", nil, linkStart, true},
		{"59 seconds after the newest", newest, linkStart.Add(59 * time.Second), false},
		{"a minute after the newest", newest, linkStart.Add(time.Minute), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := identity.CanSendNewLink(tt.newest, tt.at); got != tt.want {
				t.Fatalf("CanSendNewLink = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewTokenIsRandomBase64URL(t *testing.T) {
	first, err := identity.NewToken()
	if err != nil {
		t.Fatal(err)
	}

	second, err := identity.NewToken()
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("two tokens are equal")
	}

	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil {
		t.Fatalf("token %q is not unpadded base64url: %v", first, err)
	}
	if len(raw) != 32 {
		t.Fatalf("token has %d random bytes, want 32", len(raw))
	}
}

func TestTokenHashIsSHA256OfTheToken(t *testing.T) {
	hash := identity.TokenHash("abc")

	if len(hash) != 32 {
		t.Fatalf("hash has %d bytes, want 32", len(hash))
	}
	if string(identity.TokenHash("abc")) != string(hash) {
		t.Fatal("the same token hashes differently")
	}
	if string(identity.TokenHash("abd")) == string(hash) {
		t.Fatal("different tokens hash the same")
	}
}

func TestConfirmEmailKeepsTheFirstTime(t *testing.T) {
	account := identity.NewPasswordAccount("acc_test", "Ada", "Ada@Example.com", "hash")

	if account.Email != "ada@example.com" {
		t.Fatalf("Email = %q, want it normalized", account.Email)
	}
	if account.HasConfirmedEmail() {
		t.Fatal("a new account is confirmed")
	}

	account.ConfirmEmail(linkStart)
	account.ConfirmEmail(linkStart.Add(time.Hour))

	if account.EmailConfirmedAt == nil || !account.EmailConfirmedAt.Equal(linkStart) {
		t.Fatalf("EmailConfirmedAt = %v, want %v", account.EmailConfirmedAt, linkStart)
	}
}
