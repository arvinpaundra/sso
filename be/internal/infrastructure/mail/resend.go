// Package mail sends the service's emails through Resend's HTTP API.
package mail

import (
	"context"
	"errors"
	"net/http"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

// Settings locate Resend and name the sender's address.
type Settings struct {
	APIKey  string
	From    string       // a bare address on a domain verified at Resend
	BaseURL string       // "" means Resend itself
	HTTP    *http.Client // nil means http.DefaultClient
}

// Resend is the identity context's Mailer.
type Resend struct {
	settings Settings
}

func NewResend(settings Settings) *Resend {
	return &Resend{settings: settings}
}

func (r *Resend) SendConfirmation(_ context.Context, _ identity.ConfirmationEmail) error {
	return errors.New("not implemented: FR3-T2")
}

func (r *Resend) SendAccountExists(_ context.Context, _ identity.AccountExistsEmail) error {
	return errors.New("not implemented: FR3-T2")
}
