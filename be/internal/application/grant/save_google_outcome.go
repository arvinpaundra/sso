package grant

import (
	"context"
	"fmt"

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

// Execute refuses any outcome but the three the domain names: the database does not constrain the column,
// so a value outside them would be saved and read back as a sign-in that never happened.
func (u *SaveGoogleOutcome) Execute(ctx context.Context, input SaveGoogleOutcomeInput) error {
	switch input.Outcome {
	case grant.GoogleCancelled, grant.GoogleEmailHasPassword, grant.GoogleEmailNotVerified:
	default:
		return fmt.Errorf("save google outcome: unknown outcome %q", input.Outcome)
	}

	return u.requests.SaveGoogleOutcome(ctx, input.AuthRequestID, input.Outcome, input.Email)
}
