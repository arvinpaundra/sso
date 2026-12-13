package identity

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/identity"
)

type LookUpAccountsInput struct {
	ClientID int64 // the Client's database ID
	Subjects []string
}

// ConnectedAccountView is what a Client may see of an Account linked to it. It has no email on purpose.
type ConnectedAccountView struct {
	Subject    string
	Name       string
	PictureURL string
}

// LookUpAccounts returns the current details of the Accounts linked to a Client, among the Subjects it asks
// for. Any other Subject, malformed ones included, is left out without a reason.
type LookUpAccounts struct {
	accounts identity.ConnectedAccountReader
}

func NewLookUpAccounts(accounts identity.ConnectedAccountReader) *LookUpAccounts {
	return &LookUpAccounts{accounts: accounts}
}

func (u *LookUpAccounts) Execute(ctx context.Context, input LookUpAccountsInput) ([]ConnectedAccountView, error) {
	subjects := parseSubjects(input.Subjects)
	if len(subjects) == 0 {
		return []ConnectedAccountView{}, nil
	}

	accounts, err := u.accounts.ListConnected(ctx, input.ClientID, subjects)
	if err != nil {
		return nil, fmt.Errorf("list connected accounts: %w", err)
	}

	views := make([]ConnectedAccountView, 0, len(accounts))
	for _, account := range accounts {
		views = append(views, ConnectedAccountView{
			Subject:    string(account.Subject),
			Name:       account.Name,
			PictureURL: account.PictureURL,
		})
	}

	return views, nil
}

// parseSubjects keeps the well-formed Subjects, each once, in the order they were asked for.
func parseSubjects(texts []string) []identity.Subject {
	seen := make(map[identity.Subject]struct{}, len(texts))
	subjects := make([]identity.Subject, 0, len(texts))

	for _, text := range texts {
		subject, err := identity.ParseSubject(text)
		if err != nil {
			continue
		}

		if _, dup := seen[subject]; dup {
			continue
		}

		seen[subject] = struct{}{}
		subjects = append(subjects, subject)
	}

	return subjects
}
