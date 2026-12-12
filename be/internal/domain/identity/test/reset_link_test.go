package test

import (
	"errors"
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

var resetStart = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

func newResetLink() *identity.ResetLink {
	return identity.NewResetLink(7, nil, nil, identity.TokenHash("token"), resetStart)
}

func TestNewResetLinkExpiresAfterAnHour(t *testing.T) {
	link := newResetLink()

	if want := resetStart.Add(time.Hour); !link.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", link.ExpiresAt, want)
	}
}

func TestResetLinkLiveAt(t *testing.T) {
	used := resetStart.Add(time.Minute)
	revoked := resetStart.Add(time.Minute)

	tests := []struct {
		name string
		link func() *identity.ResetLink
		at   time.Time
		want bool
	}{
		{"fresh link", newResetLink, resetStart, true},
		{"just before expiry", newResetLink, resetStart.Add(time.Hour - time.Second), true},
		{"at expiry", newResetLink, resetStart.Add(time.Hour), false},
		{"used", func() *identity.ResetLink {
			link := newResetLink()
			link.UsedAt = &used

			return link
		}, resetStart, false},
		{"revoked", func() *identity.ResetLink {
			link := newResetLink()
			link.RevokedAt = &revoked

			return link
		}, resetStart, false},
		{"notice", func() *identity.ResetLink {
			return identity.NewGoogleNotice(7, resetStart)
		}, resetStart, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.link().LiveAt(tt.at); got != tt.want {
				t.Fatalf("LiveAt = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUseResetLink(t *testing.T) {
	link := newResetLink()

	if err := link.Use(resetStart); err != nil {
		t.Fatalf("Use on a live link = %v, want nil", err)
	}
	if link.UsedAt == nil {
		t.Fatal("Use left the link unused")
	}

	if err := link.Use(resetStart); !errors.Is(err, identity.ErrResetLinkExpired) {
		t.Fatalf("second Use = %v, want ErrResetLinkExpired", err)
	}
}

func TestUseExpiredResetLinkLeavesItUnused(t *testing.T) {
	link := newResetLink()

	if err := link.Use(resetStart.Add(time.Hour)); !errors.Is(err, identity.ErrResetLinkExpired) {
		t.Fatalf("Use after expiry = %v, want ErrResetLinkExpired", err)
	}
	if link.UsedAt != nil {
		t.Fatal("an expired link was marked used")
	}
}

func TestNewGoogleNoticeHasNoToken(t *testing.T) {
	notice := identity.NewGoogleNotice(7, resetStart)

	if !notice.IsNotice() {
		t.Fatal("a notice has a token")
	}
	if err := notice.Use(resetStart); !errors.Is(err, identity.ErrResetLinkExpired) {
		t.Fatalf("Use on a notice = %v, want ErrResetLinkExpired", err)
	}
}

func TestCanSendResetLink(t *testing.T) {
	tests := []struct {
		name  string
		after time.Duration
		newer bool
		want  bool
	}{
		{"no earlier row", 0, false, true},
		{"just after the last row", 59 * time.Second, true, false},
		{"exactly one minute after", time.Minute, true, true},
		{"well after", time.Hour, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var newest *identity.ResetLink
			if tt.newer {
				newest = identity.NewGoogleNotice(7, resetStart)
			}

			if got := identity.CanSendResetLink(newest, resetStart.Add(tt.after)); got != tt.want {
				t.Fatalf("CanSendResetLink = %v, want %v", got, tt.want)
			}
		})
	}
}
