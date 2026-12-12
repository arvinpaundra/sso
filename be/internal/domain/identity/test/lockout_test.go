package test

import (
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

func TestLockedUntil(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(minutes ...int) []time.Time {
		times := make([]time.Time, 0, len(minutes))
		for _, m := range minutes {
			times = append(times, start.Add(time.Duration(m)*time.Minute))
		}

		return times
	}

	tests := []struct {
		name     string
		failures []time.Time
		want     time.Time
	}{
		{"no failures", nil, time.Time{}},
		{"four failures", at(0, 1, 2, 3), time.Time{}},
		{"five within the window", at(0, 1, 2, 3, 10), start.Add(25 * time.Minute)},
		{"five spread over more than the window", at(0, 5, 10, 16, 20), time.Time{}},
		{"fifth exactly one window after the first", at(0, 3, 6, 9, 15), start.Add(30 * time.Minute)},
		{"unsorted input", at(10, 0, 3, 1, 2), start.Add(25 * time.Minute)},
		{
			"a later window sets the lock",
			at(0, 1, 2, 3, 4, 14, 15, 16, 17),
			start.Add(32 * time.Minute),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := identity.LockedUntil(tt.failures)

			if !got.Equal(tt.want) {
				t.Errorf("LockedUntil() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{" Ada@Example.COM ", "ada@example.com"},
		{"ada@example.com", "ada@example.com"},
	}

	for _, tt := range tests {
		if got := identity.NormalizeEmail(tt.in); got != tt.want {
			t.Errorf("NormalizeEmail(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
