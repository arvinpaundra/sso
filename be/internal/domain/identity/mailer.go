package identity

import "context"

// Brand is the Client an email speaks for: its name as the sender and its logo at the top.
// The zero Brand means the Person came from no Client.
type Brand struct {
	Name    string
	LogoURL string
}

// ConfirmationEmail asks the Person to confirm their email by opening Link.
type ConfirmationEmail struct {
	To    string
	Name  string
	Link  string
	Brand Brand
}

// PasswordResetEmail lets the Person choose a new password by opening Link.
type PasswordResetEmail struct {
	To    string
	Name  string
	Link  string
	Brand Brand
}

// GoogleAccountEmail tells a Person who asked for a Reset Link that their Account signs in with
// Google and has no password.
type GoogleAccountEmail struct {
	To         string
	Name       string
	SignInLink string
	Brand      Brand
}

// Mailer sends the emails of the identity context.
type Mailer interface {
	SendConfirmation(ctx context.Context, email ConfirmationEmail) error
	SendPasswordReset(ctx context.Context, email PasswordResetEmail) error
	SendGoogleAccount(ctx context.Context, email GoogleAccountEmail) error
}
