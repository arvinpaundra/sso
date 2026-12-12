package test

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/arvinpaundra/sso/internal/domain/identity"
	infmail "github.com/arvinpaundra/sso/internal/infrastructure/mail"
)

var _ identity.Mailer = (*infmail.Resend)(nil)

const (
	apiKey      = "re_test_key"
	fromAddress = "no-reply@example.com"
	confirmLink = "https://sso.example.com/confirm-email#abc_DEF-123"
	signInLink  = "https://sso.example.com/login?auth_request_id=0f8e&client_id=voca"
	resetLink   = "https://sso.example.com/reset-password?auth_request_id=0f8e&client_id=voca"
	vocaLogo    = "https://voca.example.com/icon.svg"
)

var voca = identity.Brand{
	Name:    "Voca",
	LogoURL: vocaLogo,
}

// sent is one request the fake Resend received.
type sent struct {
	Method        string
	Path          string
	Authorization string
	ContentType   string

	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
}

// fakeResend answers every request with status and keeps what it received.
type fakeResend struct {
	mu       sync.Mutex
	requests []sent
	status   int
}

func newFakeResend(t *testing.T, status int) (*fakeResend, *infmail.Resend) {
	t.Helper()

	fake := &fakeResend{status: status}

	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)

	resend := infmail.NewResend(infmail.Settings{
		APIKey:  apiKey,
		From:    fromAddress,
		BaseURL: server.URL,
		HTTP:    server.Client(),
	})

	return fake, resend
}

func (f *fakeResend) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	request := sent{
		Method:        r.Method,
		Path:          r.URL.Path,
		Authorization: r.Header.Get("Authorization"),
		ContentType:   r.Header.Get("Content-Type"),
	}
	_ = json.Unmarshal(body, &request)

	f.mu.Lock()
	f.requests = append(f.requests, request)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(f.status)

	if f.status == http.StatusOK {
		_, _ = w.Write([]byte(`{"id":"49a3999c-0ce1-4ea6-ab68-afcd6dc2e794"}`))

		return
	}

	_, _ = w.Write([]byte(`{"statusCode":422,"name":"validation_error","message":"Invalid from field"}`))
}

// only returns the one request the fake received.
func (f *fakeResend) only(t *testing.T) sent {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.requests) != 1 {
		t.Fatalf("Resend received %d requests, want 1", len(f.requests))
	}

	got := f.requests[0]

	if got.Method != http.MethodPost || got.Path != "/emails" {
		t.Errorf("request = %s %s, want POST /emails", got.Method, got.Path)
	}
	if got.Authorization != "Bearer "+apiKey {
		t.Errorf("Authorization = %q, want the API key as a bearer token", got.Authorization)
	}
	if !strings.HasPrefix(got.ContentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got.ContentType)
	}

	return got
}

var tags = regexp.MustCompile(`<[^>]*>`)

var spaces = regexp.MustCompile(`\s+`)

// visible is the text a reader sees in an HTML body: tags removed, entities decoded, spaces collapsed.
func visible(body string) string {
	withoutTags := tags.ReplaceAllString(body, " ")
	decoded := html.UnescapeString(withoutTags)

	return spaces.ReplaceAllString(decoded, " ")
}

// flat collapses the spaces of a text body.
func flat(body string) string {
	return spaces.ReplaceAllString(body, " ")
}

func wantSender(t *testing.T, got sent, name string) {
	t.Helper()

	from, err := mail.ParseAddress(got.From)
	if err != nil {
		t.Fatalf("from = %q: %v", got.From, err)
	}

	if from.Name != name || from.Address != fromAddress {
		t.Errorf("from = %q, want %q <%s>", got.From, name, fromAddress)
	}
}

func wantTo(t *testing.T, got sent, to string) {
	t.Helper()

	if len(got.To) != 1 || got.To[0] != to {
		t.Errorf("to = %v, want [%s]", got.To, to)
	}
}

// wantSays checks that both the HTML and the text part say each phrase.
func wantSays(t *testing.T, got sent, phrases ...string) {
	t.Helper()

	for _, phrase := range phrases {
		if !strings.Contains(visible(got.HTML), phrase) {
			t.Errorf("HTML does not say %q:\n%s", phrase, visible(got.HTML))
		}
		if !strings.Contains(flat(got.Text), phrase) {
			t.Errorf("text does not say %q:\n%s", phrase, got.Text)
		}
	}
}

// wantLink checks that the HTML links to link and the text part spells it out.
func wantLink(t *testing.T, got sent, link string) {
	t.Helper()

	if !strings.Contains(html.UnescapeString(got.HTML), `href="`+link+`"`) {
		t.Errorf("HTML has no link to %s:\n%s", link, got.HTML)
	}
	if !strings.Contains(got.Text, link) {
		t.Errorf("text does not spell out %s:\n%s", link, got.Text)
	}
}

func wantLogo(t *testing.T, got sent, logo string) {
	t.Helper()

	if !strings.Contains(got.HTML, `src="`+logo+`"`) {
		t.Errorf("HTML has no logo %s:\n%s", logo, got.HTML)
	}
}

func wantNoLogo(t *testing.T, got sent) {
	t.Helper()

	if strings.Contains(got.HTML, "<img") {
		t.Errorf("HTML has an image, want no logo without a Client:\n%s", got.HTML)
	}
}

func TestConfirmationEmailForAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendConfirmation(context.Background(), identity.ConfirmationEmail{
		To:    "ada@example.com",
		Name:  "Ada Lovelace",
		Link:  confirmLink,
		Brand: voca,
	})
	if err != nil {
		t.Fatalf("SendConfirmation() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Voca")
	wantTo(t, got, "ada@example.com")

	if got.Subject != "Confirm your email for Voca" {
		t.Errorf("subject = %q, want %q", got.Subject, "Confirm your email for Voca")
	}

	wantLogo(t, got, vocaLogo)
	wantSays(t, got,
		"Hi Ada Lovelace, confirm this is your email to finish creating your account.",
		"Confirm email",
		"This link works once, for 24 hours. If you didn't create an account, ignore this email and nothing happens.",
	)
	wantLink(t, got, confirmLink)
}

func TestConfirmationEmailWithoutAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendConfirmation(context.Background(), identity.ConfirmationEmail{
		To:   "ada@example.com",
		Name: "Ada Lovelace",
		Link: confirmLink,
	})
	if err != nil {
		t.Fatalf("SendConfirmation() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Your account team")

	if got.Subject != "Confirm your email" {
		t.Errorf("subject = %q, want %q", got.Subject, "Confirm your email")
	}

	wantNoLogo(t, got)
	wantSays(t, got, "Hi Ada Lovelace, confirm this is your email to finish creating your account.")
	wantLink(t, got, confirmLink)
}

func TestAccountExistsEmail(t *testing.T) {
	tests := []struct {
		name   string
		google bool
	}{
		{"password account", false},
		{"google account", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, resend := newFakeResend(t, http.StatusOK)

			err := resend.SendAccountExists(context.Background(), identity.AccountExistsEmail{
				To:                "ada@example.com",
				Name:              "Ada King",
				SignsInWithGoogle: tt.google,
				SignInLink:        signInLink,
				ResetLink:         resetLink,
				Brand:             voca,
			})
			if err != nil {
				t.Fatalf("SendAccountExists() error = %v", err)
			}

			got := fake.only(t)

			wantSender(t, got, "Voca")
			wantTo(t, got, "ada@example.com")

			if got.Subject != "You already have an account" {
				t.Errorf("subject = %q, want %q", got.Subject, "You already have an account")
			}

			wantLogo(t, got, vocaLogo)
			wantSays(t, got,
				"Hi Ada King, someone tried to create an account with this email, but you already have one.",
				"Sign in",
				"Forgot your password? Reset it.",
				"If this wasn't you, ignore this email: your account hasn't changed.",
			)
			wantLink(t, got, signInLink)
			wantLink(t, got, resetLink)

			saysGoogle := strings.Contains(visible(got.HTML), "It signs in with Google.")
			if saysGoogle != tt.google {
				t.Errorf("HTML says \"It signs in with Google.\" = %v, want %v", saysGoogle, tt.google)
			}
			if strings.Contains(got.Text, "It signs in with Google.") != tt.google {
				t.Errorf("text says \"It signs in with Google.\" = %v, want %v", !tt.google, tt.google)
			}
		})
	}
}

func TestAccountExistsEmailWithoutAClient(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendAccountExists(context.Background(), identity.AccountExistsEmail{
		To:         "ada@example.com",
		Name:       "Ada King",
		SignInLink: "https://sso.example.com/login",
		ResetLink:  "https://sso.example.com/reset-password",
	})
	if err != nil {
		t.Fatalf("SendAccountExists() error = %v", err)
	}

	got := fake.only(t)

	wantSender(t, got, "Your account team")
	wantNoLogo(t, got)
}

func TestEmailsEscapeTheName(t *testing.T) {
	fake, resend := newFakeResend(t, http.StatusOK)

	err := resend.SendConfirmation(context.Background(), identity.ConfirmationEmail{
		To:    "ada@example.com",
		Name:  `<script>alert("hi")</script>`,
		Link:  confirmLink,
		Brand: voca,
	})
	if err != nil {
		t.Fatalf("SendConfirmation() error = %v", err)
	}

	got := fake.only(t)

	if strings.Contains(got.HTML, "<script>") {
		t.Errorf("HTML carries the name unescaped:\n%s", got.HTML)
	}
	if !strings.Contains(visible(got.HTML), `Hi <script>alert("hi")</script>,`) {
		t.Errorf("HTML does not show the name as written:\n%s", visible(got.HTML))
	}
}

func TestSendFailsWhenResendRefuses(t *testing.T) {
	_, resend := newFakeResend(t, http.StatusUnprocessableEntity)

	err := resend.SendConfirmation(context.Background(), identity.ConfirmationEmail{
		To:   "ada@example.com",
		Name: "Ada Lovelace",
		Link: confirmLink,
	})
	if err == nil {
		t.Fatal("SendConfirmation() error = nil, want an error when Resend answers 422")
	}
	if strings.Contains(err.Error(), apiKey) || strings.Contains(err.Error(), "abc_DEF-123") {
		t.Errorf("error = %q, want neither the API key nor the token in it", err)
	}

	err = resend.SendAccountExists(context.Background(), identity.AccountExistsEmail{
		To:         "ada@example.com",
		Name:       "Ada King",
		SignInLink: signInLink,
		ResetLink:  resetLink,
	})
	if err == nil {
		t.Fatal("SendAccountExists() error = nil, want an error when Resend answers 422")
	}
}

func TestSendFailsWhenResendIsUnreachable(t *testing.T) {
	resend := infmail.NewResend(infmail.Settings{
		APIKey:  apiKey,
		From:    fromAddress,
		BaseURL: "http://127.0.0.1:1",
	})

	err := resend.SendConfirmation(context.Background(), identity.ConfirmationEmail{
		To:   "ada@example.com",
		Name: "Ada Lovelace",
		Link: confirmLink,
	})
	if err == nil || strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("SendConfirmation() error = %v, want a network error", err)
	}
}
