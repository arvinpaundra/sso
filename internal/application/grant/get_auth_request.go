// Package grant holds the grant use cases.
package grant

import (
	"context"
	"errors"
	"time"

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
	now      func() time.Time
}

func NewGetAuthRequest(requests grant.AuthRequestReader, now func() time.Time) *GetAuthRequest {
	return &GetAuthRequest{
		requests: requests,
		now:      now,
	}
}

func (u *GetAuthRequest) Execute(ctx context.Context, id string) (AuthRequestView, error) {
	return AuthRequestView{}, errors.New("not implemented: FR1-T4")
}
