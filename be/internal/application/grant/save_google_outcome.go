package grant

import (
	"context"
	"errors"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

type SaveGoogleOutcomeInput struct {
	AuthRequestID string
	Outcome       grant.GoogleOutcome
	Email         string
}

// SaveGoogleOutcome records on a pending Auth Request how a Google sign-in ended without signing the Person in.
type SaveGoogleOutcome struct {
	requests grant.AuthRequestWriter
	clock    clock.Clock
}

func NewSaveGoogleOutcome(requests grant.AuthRequestWriter, clock clock.Clock) *SaveGoogleOutcome {
	return &SaveGoogleOutcome{
		requests: requests,
		clock:    clock,
	}
}

func (u *SaveGoogleOutcome) Execute(ctx context.Context, input SaveGoogleOutcomeInput) error {
	return errors.New("not implemented: google")
}
