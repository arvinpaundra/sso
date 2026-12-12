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

// AccountExistsEmail tells the owner of an email that someone tried to create an Account with it.
// Name is the existing Account's name.
type AccountExistsEmail struct {
	To                string
	Name              string
	SignsInWithGoogle bool
	SignInLink        string
	ResetLink         string
	Brand             Brand
}

// Mailer sends the emails of the identity context.
type Mailer interface {
	SendConfirmation(ctx context.Context, email ConfirmationEmail) error
	SendAccountExists(ctx context.Context, email AccountExistsEmail) error
}
