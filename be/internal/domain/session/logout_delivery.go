package session

import (
	"context"
	"time"
)

// LogoutDelivery is one back-channel logout notice owed to a Client after a Sign-out.
type LogoutDelivery struct {
	ID                   int64
	ClientID             string // the Client's client_id, the logout token's audience
	BackchannelLogoutURI string
	Subject              string
	SID                  string
	Attempts             int
}

// LogoutDeliveryQueue holds the notices not yet delivered or given up.
type LogoutDeliveryQueue interface {
	// Due returns at most limit notices whose next attempt is due at now.
	Due(ctx context.Context, now time.Time, limit int) ([]LogoutDelivery, error)
	Delivered(ctx context.Context, id int64, at time.Time) error
	Retry(ctx context.Context, id int64, attempts int, next time.Time) error
	Failed(ctx context.Context, id int64, attempts int, at time.Time) error
}

// LogoutNotifier sends one notice to its Client.
type LogoutNotifier interface {
	Notify(ctx context.Context, d LogoutDelivery) error
}
