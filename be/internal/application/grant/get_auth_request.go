// Package grant holds the grant use cases.
package grant

import (
	"context"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
)

// AuthRequestView is what the sign-in pages need of a pending Auth Request.
type AuthRequestView struct {
	ID        string
	ClientID  int64
	Prompt    []string
	LoginHint string
	Done      bool
}

// GetAuthRequest returns a pending Auth Request; an expired one is not found.
type GetAuthRequest struct {
	requests grant.AuthRequestReader
	clock    clock.Clock
}

func NewGetAuthRequest(requests grant.AuthRequestReader, clock clock.Clock) *GetAuthRequest {
	return &GetAuthRequest{
		requests: requests,
		clock:    clock,
	}
}

func (u *GetAuthRequest) Execute(ctx context.Context, id string) (AuthRequestView, error) {
	req, err := u.requests.FindByID(ctx, id)
	if err != nil {
		return AuthRequestView{}, err
	}

	if req.Expired(u.clock.Now()) {
		return AuthRequestView{}, grant.ErrAuthRequestNotFound
	}

	return AuthRequestView{
		ID:        req.ID,
		ClientID:  req.ClientID,
		Prompt:    req.Prompt,
		LoginHint: req.LoginHint,
		Done:      req.Done,
	}, nil
}
