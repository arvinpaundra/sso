package grant

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

// GoogleOutcomeView is how a Google sign-in ended, and the email Google gave when it gave one.
type GoogleOutcomeView struct {
	Outcome grant.GoogleOutcome
	Email   string
}

// GetGoogleOutcome returns the Google outcome saved on an unexpired Auth Request; none is ErrNoGoogleOutcome.
type GetGoogleOutcome struct {
	requests grant.AuthRequestReader
	clock    clock.Clock
}

func NewGetGoogleOutcome(requests grant.AuthRequestReader, clock clock.Clock) *GetGoogleOutcome {
	return &GetGoogleOutcome{
		requests: requests,
		clock:    clock,
	}
}

func (u *GetGoogleOutcome) Execute(ctx context.Context, authRequestID string) (GoogleOutcomeView, error) {
	return GoogleOutcomeView{}, errors.New("not implemented: google")
}
