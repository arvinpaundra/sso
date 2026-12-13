package oidc

import (
	"context"
	"fmt"

	"github.com/arvinpaundra/sso/internal/domain/session"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// accountPurgedEvent is the event a deletion notice names, as the SET account-purged event defines it.
const accountPurgedEvent = "https://schemas.openid.net/secevent/risc/event-type/account-purged"

// securityEventType is the typ header a security event token carries.
const securityEventType jose.ContentType = "secevent+jwt"

// securityEventMediaType is the Content-Type a security event token is POSTed with.
const securityEventMediaType = "application/secevent+jwt"

// subjectIdentifier is the sub_id claim: it names the deleted Account by its issuer and subject, so the
// notice needs no SSO Session.
type subjectIdentifier struct {
	Format  string `json:"format"`
	Issuer  string `json:"iss"`
	Subject string `json:"sub"`
}

// deletionClaims are the deletion notice's claims beyond the registered ones in jwt.Claims.
type deletionClaims struct {
	SubjectID subjectIdentifier `json:"sub_id"`
	Events    eventsClaim       `json:"events"`
}

// notifyAccountDeleted signs a security event token for the deleted Account and POSTs it as the body.
func (n *LogoutNotifier) notifyAccountDeleted(ctx context.Context, d session.LogoutDelivery) error {
	token, err := n.deletionToken(d)
	if err != nil {
		return fmt.Errorf("sign deletion notice: %w", err)
	}

	if err := n.post(ctx, d.Address, securityEventMediaType, token); err != nil {
		return fmt.Errorf("send deletion notice: %w", err)
	}

	return nil
}

// deletionToken signs the security event token for the notice. Its jti is derived from the notice's ID, so a
// retry carries the same jti and the Client can recognise a repeat. It names no subject outside sub_id, and
// no exp, sid or nonce.
func (n *LogoutNotifier) deletionToken(d session.LogoutDelivery) (string, error) {
	registered := jwt.Claims{
		Issuer:   n.issuer,
		Audience: jwt.Audience{d.ClientID},
		IssuedAt: jwt.NewNumericDate(d.CreatedAt),
		ID:       fmt.Sprintf("account-deleted-%d", d.ID),
	}

	private := deletionClaims{
		SubjectID: subjectIdentifier{
			Format:  "iss_sub",
			Issuer:  n.issuer,
			Subject: d.Subject,
		},
		Events: eventsClaim{
			accountPurgedEvent: struct{}{},
		},
	}

	return n.sign(securityEventType, registered, private)
}
