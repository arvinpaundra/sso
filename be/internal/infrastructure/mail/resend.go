// Package mail sends the service's emails through Resend's HTTP API.
package mail

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"io"
	"net/http"
	netmail "net/mail"
	texttemplate "text/template"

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

const (
	resendBaseURL = "https://api.resend.com"

	fallbackSenderName = "Your account team"

	accountExistsSubject = "You already have an account"
	passwordResetSubject = "Reset your password"
	googleAccountSubject = "Your account signs in with Google"
)

//go:embed templates
var templates embed.FS

var (
	confirmationHTML  = htmltemplate.Must(htmltemplate.ParseFS(templates, "templates/confirmation.html"))
	confirmationText  = texttemplate.Must(texttemplate.ParseFS(templates, "templates/confirmation.txt"))
	accountExistsHTML = htmltemplate.Must(htmltemplate.ParseFS(templates, "templates/account_exists.html"))
	accountExistsText = texttemplate.Must(texttemplate.ParseFS(templates, "templates/account_exists.txt"))
	passwordResetHTML = htmltemplate.Must(htmltemplate.ParseFS(templates, "templates/password_reset.html"))
	passwordResetText = texttemplate.Must(texttemplate.ParseFS(templates, "templates/password_reset.txt"))
	googleAccountHTML = htmltemplate.Must(htmltemplate.ParseFS(templates, "templates/google_account.html"))
	googleAccountText = texttemplate.Must(texttemplate.ParseFS(templates, "templates/google_account.txt"))
)

// message is the body Resend's POST /emails takes.
type message struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
}

func (r *Resend) SendConfirmation(ctx context.Context, email identity.ConfirmationEmail) error {
	subject := "Confirm your email"
	if email.Brand.Name != "" {
		subject += " for " + email.Brand.Name
	}

	htmlBody, textBody, err := render(confirmationHTML, confirmationText, email)
	if err != nil {
		return err
	}

	return r.send(ctx, message{
		From:    r.sender(email.Brand),
		To:      []string{email.To},
		Subject: subject,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func (r *Resend) SendAccountExists(ctx context.Context, email identity.AccountExistsEmail) error {
	htmlBody, textBody, err := render(accountExistsHTML, accountExistsText, email)
	if err != nil {
		return err
	}

	return r.send(ctx, message{
		From:    r.sender(email.Brand),
		To:      []string{email.To},
		Subject: accountExistsSubject,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func (r *Resend) SendPasswordReset(ctx context.Context, email identity.PasswordResetEmail) error {
	subject := passwordResetSubject
	if email.Brand.Name != "" {
		subject += " for " + email.Brand.Name
	}

	htmlBody, textBody, err := render(passwordResetHTML, passwordResetText, email)
	if err != nil {
		return err
	}

	return r.send(ctx, message{
		From:    r.sender(email.Brand),
		To:      []string{email.To},
		Subject: subject,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func (r *Resend) SendGoogleAccount(ctx context.Context, email identity.GoogleAccountEmail) error {
	htmlBody, textBody, err := render(googleAccountHTML, googleAccountText, email)
	if err != nil {
		return err
	}

	return r.send(ctx, message{
		From:    r.sender(email.Brand),
		To:      []string{email.To},
		Subject: googleAccountSubject,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

// render fills the HTML and the text part of one email from the same data.
func render(htmlPart *htmltemplate.Template, textPart *texttemplate.Template, data any) (string, string, error) {
	var htmlBody, textBody bytes.Buffer

	if err := htmlPart.Execute(&htmlBody, data); err != nil {
		return "", "", fmt.Errorf("render html email: %w", err)
	}

	if err := textPart.Execute(&textBody, data); err != nil {
		return "", "", fmt.Errorf("render text email: %w", err)
	}

	return htmlBody.String(), textBody.String(), nil
}

// sender is the From header: the Client's name when there is one, the fallback otherwise.
func (r *Resend) sender(brand identity.Brand) string {
	name := brand.Name
	if name == "" {
		name = fallbackSenderName
	}

	address := netmail.Address{Name: name, Address: r.settings.From}

	return address.String()
}

// send posts one email to Resend. Errors name neither the API key nor the email's links.
func (r *Resend) send(ctx context.Context, msg message) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("encode email: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL()+"/emails", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("new resend request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+r.settings.APIKey)
	request.Header.Set("Content-Type", "application/json")

	response, err := r.client().Do(request)
	if err != nil {
		return fmt.Errorf("resend request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("resend request: status %d", response.StatusCode)
	}

	_, _ = io.Copy(io.Discard, response.Body)

	return nil
}

func (r *Resend) baseURL() string {
	if r.settings.BaseURL == "" {
		return resendBaseURL
	}

	return r.settings.BaseURL
}

func (r *Resend) client() *http.Client {
	if r.settings.HTTP == nil {
		return http.DefaultClient
	}

	return r.settings.HTTP
}
