package test

import (
	"testing"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/session"
)

func TestLiveAt(t *testing.T) {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	revoked := start.Add(time.Hour)

	tests := []struct {
		name       string
		lastUsedAt time.Time
		revokedAt  *time.Time
		now        time.Time
		want       bool
	}{
		{
			name:       "fresh session is live",
			lastUsedAt: start,
			now:        start,
			want:       true,
		},
		{
			name:       "one second before the idle limit is live",
			lastUsedAt: start,
			now:        start.Add(session.IdleLimit - time.Second),
			want:       true,
		},
		{
			name:       "exactly at the idle limit has ended",
			lastUsedAt: start,
			now:        start.Add(session.IdleLimit),
			want:       false,
		},
		{
			name:       "a later use moves the idle limit",
			lastUsedAt: start.Add(6 * 24 * time.Hour),
			now:        start.Add(session.IdleLimit),
			want:       true,
		},
		{
			name:       "one second before the absolute limit is live",
			lastUsedAt: start.Add(25 * 24 * time.Hour),
			now:        start.Add(session.AbsoluteLimit - time.Second),
			want:       true,
		},
		{
			name:       "exactly at the absolute limit has ended, even if recently used",
			lastUsedAt: start.Add(29 * 24 * time.Hour),
			now:        start.Add(session.AbsoluteLimit),
			want:       false,
		},
		{
			name:       "a revoked session has ended",
			lastUsedAt: start,
			revokedAt:  &revoked,
			now:        start,
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := session.NewSession(nil, 1, start)
			s.LastUsedAt = tt.lastUsedAt
			s.RevokedAt = tt.revokedAt

			got := s.LiveAt(tt.now)
			if got != tt.want {
				t.Errorf("LiveAt(%v) = %t, want %t", tt.now, got, tt.want)
			}
		})
	}
}
