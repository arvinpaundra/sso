// Package view renders the server-side pages (FR-1 Screens, docs/design/base.html).
// The copy lives in the templates; handlers pass only state.
package view

import (
	"errors"
	"io"
)

// Brand is the Client that sent the Person. A nil *Brand shows no brand: no logo, and "every app".
type Brand struct {
	Name    string
	LogoURL string
}

// Common is on every page.
type Common struct {
	Brand       *Brand
	ScriptNonce string // the CSP nonce of the page's one script (ADR 14)
	CSRFToken   string // posted back by every form as csrf_token
}

// EmailProblem is the error under the Email field.
type EmailProblem int

const (
	EmailOK EmailProblem = iota
	EmailMissing
	EmailInvalid
)

// SignInBanner is the red banner above the sign-in form.
type SignInBanner int

const (
	BannerNone SignInBanner = iota
	BannerBadCredentials
	BannerLocked
)

type SignInPage struct {
	Common
	ActionURL         string // the form posts email and password here
	GoogleURL         string
	ForgotPasswordURL string // also the "reset your password" link in the banners
	CreateAccountURL  string
	Email             string // kept after an error; the password never is
	EmailProblem      EmailProblem
	PasswordMissing   bool
	Banner            SignInBanner
}

type ConfirmEmailPage struct {
	Common
	Email       string
	SendLinkURL string // FR-3 builds what it does (ADR 19)
	BackURL     string
	Sent        bool // shows the "We sent a new link." notice and keeps the button inactive
}

type SignedInPage struct {
	Common
	Name       string
	Email      string
	PictureURL string // empty: the avatar shows the name's initials
	SignOutURL string
}

type EmailHasAccountPage struct {
	Common
	Email             string
	SignInURL         string // the sign-in page for the same Client, email filled in
	ForgotPasswordURL string
}

type CancelledPage struct {
	Common
	TryAgainURL string
}

type GoogleUnverifiedPage struct {
	Common
	Email   string
	BackURL string
}

// InvalidLinkPage is shown for an unregistered Client or return address; it never has a brand or a button.
type InvalidLinkPage struct {
	ScriptNonce string
	Reference   string
}

type ErrorPage struct {
	Common
	Reference   string
	TryAgainURL string
}

// Renderer renders every page from embedded templates.
type Renderer struct{}

func New() (*Renderer, error) {
	return nil, errors.New("not implemented: FR1-T5")
}

func (r *Renderer) SignIn(w io.Writer, page SignInPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) ConfirmEmail(w io.Writer, page ConfirmEmailPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) SignedIn(w io.Writer, page SignedInPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) EmailHasAccount(w io.Writer, page EmailHasAccountPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) Cancelled(w io.Writer, page CancelledPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) GoogleUnverified(w io.Writer, page GoogleUnverifiedPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) InvalidLink(w io.Writer, page InvalidLinkPage) error {
	return errors.New("not implemented: FR1-T5")
}

func (r *Renderer) Error(w io.Writer, page ErrorPage) error {
	return errors.New("not implemented: FR1-T5")
}
