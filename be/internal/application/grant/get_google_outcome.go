package grant

import (
	"context"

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
	req, err := u.requests.FindByID(ctx, authRequestID)
	if err != nil {
		return GoogleOutcomeView{}, err
	}

	if req.Expired(u.clock.Now()) {
		return GoogleOutcomeView{}, grant.ErrAuthRequestNotFound
	}

	if req.GoogleOutcome == "" {
		return GoogleOutcomeView{}, grant.ErrNoGoogleOutcome
	}

	return GoogleOutcomeView{
		Outcome: req.GoogleOutcome,
		Email:   req.GoogleOutcomeEmail,
	}, nil
}
