// Package oidc adapts the grant context to zitadel/oidc's OpenID provider.
package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/grant"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	"github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// errNotOffered answers the library's calls for features this provider does not offer.
var errNotOffered = errors.New("not offered by this provider")

// ProviderConfig holds the provider's settings.
type ProviderConfig struct {
	Issuer        string
	SigningKey    *ecdsa.PrivateKey
	LoginPath     string // the sign-in page; the provider sends the Person to LoginPath?auth_request_id=<id>&client_id=<client_id>
	AllowInsecure bool   // http issuers, for tests and local runs only
	Clock         clock.Clock
}

// callbackPath is the library's default route that resumes an Auth Request once the Person signed in.
const callbackPath = "/authorize/callback"

// Provider serves the OpenID Connect endpoints at the issuer's root.
type Provider struct {
	issuer  string
	op      op.OpenIDProvider
	handler http.Handler
}

func NewProvider(
	config ProviderConfig,
	requests *infragrant.Repository,
	clients grant.Clients,
	accounts grant.Accounts,
	signIns grant.SignIns,
	sessions grant.Sessions,
) (*Provider, error) {
	if config.SigningKey == nil {
		return nil, errors.New("new provider: signing key is required")
	}

	if config.Clock == nil {
		return nil, errors.New("new provider: clock is required")
	}

	kid, err := keyID(&config.SigningKey.PublicKey)
	if err != nil {
		return nil, err
	}

	store := &storage{
		config:   config,
		requests: requests,
		clients:  clients,
		accounts: accounts,
		signIns:  signIns,
		sessions: sessions,
		key:      signingKey{id: kid, key: config.SigningKey},
	}

	opConfig := &op.Config{
		CodeMethodS256:                    true,
		BackChannelLogoutSupported:        true,
		BackChannelLogoutSessionSupported: true,
	}

	opts := []op.Option{
		op.WithCustomEndSessionEndpoint(op.NewEndpoint("logout")),
	}
	if config.AllowInsecure {
		opts = append(opts, op.WithAllowInsecure())
	}

	provider, err := op.NewProvider(opConfig, store, op.StaticIssuer(config.Issuer), opts...)
	if err != nil {
		return nil, fmt.Errorf("new provider: %w", err)
	}

	return &Provider{
		issuer:  config.Issuer,
		op:      provider,
		handler: provider,
	}, nil
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.handler.ServeHTTP(w, r)
}

// CallbackURL is where the sign-in page sends the browser once the Auth Request is complete.
func (p *Provider) CallbackURL(authRequestID string) string {
	return callbackURL(p.issuer, authRequestID)
}

// callbackURL is the library's resume route for an Auth Request, at the issuer.
func callbackURL(issuer, authRequestID string) string {
	query := url.Values{
		"id": {authRequestID},
	}

	return issuer + callbackPath + "?" + query.Encode()
}

// storage implements op.Storage over the grant repositories and the Client and Account ports.
type storage struct {
	config   ProviderConfig
	requests *infragrant.Repository
	clients  grant.Clients
	accounts grant.Accounts
	signIns  grant.SignIns
	sessions grant.Sessions
	key      signingKey
}

func (s *storage) AuthRequestByID(ctx context.Context, id string) (op.AuthRequest, error) {
	req, err := s.requests.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.Expired(s.config.Clock.Now()) {
		return nil, grant.ErrAuthRequestNotFound
	}

	authReq, err := s.authRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	return authReq, nil
}

// AuthRequestByCode consumes the code: it is single-use and expires after its lifetime.
func (s *storage) AuthRequestByCode(ctx context.Context, code string) (op.AuthRequest, error) {
	req, err := s.requests.ConsumeCode(ctx, codeHash(code), s.config.Clock.Now())
	if err != nil {
		return nil, err
	}

	authReq, err := s.authRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	return authReq, nil
}

// SaveAuthCode records the Client sign-in once its code is issued, however the Auth Request was completed: on the
// sign-in page or silently from a live SSO Session.
func (s *storage) SaveAuthCode(ctx context.Context, id, code string) error {
	req, err := s.requests.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if req.AccountID == nil || req.SessionID == nil {
		return errors.New("save authorization code: auth request is not signed in")
	}

	err = s.signIns.RecordClientSignIn(ctx, *req.SessionID, *req.AccountID, req.ClientID)
	if err != nil {
		return fmt.Errorf("save authorization code: %w", err)
	}

	expiresAt := s.config.Clock.Now().Add(grant.CodeLifetime)

	return s.requests.SaveCode(ctx, id, codeHash(code), expiresAt)
}

// CreateAuthRequest stores the Auth Request. The library does not require PKCE for confidential Clients, so an
// Auth Request without an S256 challenge is refused here.
func (s *storage) CreateAuthRequest(ctx context.Context, authReq *oidc.AuthRequest, _ string) (op.AuthRequest, error) {
	if authReq.CodeChallenge == "" || authReq.CodeChallengeMethod != oidc.CodeChallengeMethodS256 {
		return nil, oidc.ErrInvalidRequest()
	}

	client, err := s.clients.FindClient(ctx, authReq.ClientID)
	if err != nil {
		return nil, err
	}

	now := s.config.Clock.Now()

	req := &grant.AuthRequest{
		ID:                  grant.NewID(),
		ClientID:            client.ID,
		RedirectURI:         authReq.RedirectURI,
		State:               authReq.State,
		Nonce:               authReq.Nonce,
		Scopes:              []string(authReq.Scopes),
		ResponseType:        string(authReq.ResponseType),
		CodeChallenge:       authReq.CodeChallenge,
		CodeChallengeMethod: string(authReq.CodeChallengeMethod),
		Prompt:              []string(authReq.Prompt),
		LoginHint:           authReq.LoginHint,
		MaxAgeSeconds:       maxAgeSeconds(authReq.MaxAge),
		CreatedAt:           now,
		ExpiresAt:           now.Add(grant.AuthRequestLifetime),
	}

	// A Person with a live SSO Session is signed in at once: the request is done before the sign-in page.
	if signedIn, ok := signedInFrom(ctx); ok {
		authTime := signedIn.AuthTime

		req.AccountID = &signedIn.AccountID
		req.SessionID = &signedIn.SessionID
		req.AuthTime = &authTime
		req.Done = true
	}

	if err := s.requests.Create(ctx, req); err != nil {
		return nil, err
	}

	return &authRequest{req: req, clientID: client.ClientID}, nil
}

// DeleteAuthRequest keeps the row: a used Authorization Code records its exchange in used_at.
func (s *storage) DeleteAuthRequest(_ context.Context, _ string) error {
	return nil
}

// CreateAccessToken returns the ID of a JWT access token, which the library signs. The ID is the Auth Request's,
// so revoking the Auth Request refuses the access token too.
func (s *storage) CreateAccessToken(_ context.Context, request op.TokenRequest) (string, time.Time, error) {
	authReq, ok := request.(*authRequest)
	if !ok {
		return "", time.Time{}, errNotOffered
	}

	return authReq.req.ID, s.config.Clock.Now().Add(grant.TokenLifetime), nil
}

func (s *storage) CreateAccessAndRefreshTokens(_ context.Context, _ op.TokenRequest, _ string) (string, string, time.Time, error) {
	return "", "", time.Time{}, errNotOffered
}

func (s *storage) TokenRequestByRefreshToken(_ context.Context, _ string) (op.RefreshTokenRequest, error) {
	return nil, errNotOffered
}

func (s *storage) TerminateSession(_ context.Context, _, _ string) error {
	return errNotOffered
}

func (s *storage) RevokeToken(_ context.Context, _, _, _ string) *oidc.Error {
	return oidc.ErrServerError()
}

func (s *storage) GetRefreshTokenInfo(_ context.Context, _, _ string) (string, string, error) {
	return "", "", errNotOffered
}

func (s *storage) SigningKey(_ context.Context) (op.SigningKey, error) {
	return s.key, nil
}

func (s *storage) SignatureAlgorithms(_ context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.ES256}, nil
}

func (s *storage) KeySet(_ context.Context) ([]op.Key, error) {
	return []op.Key{
		publicKey{id: s.key.id, key: &s.key.key.PublicKey},
	}, nil
}

func (s *storage) Health(_ context.Context) error {
	return nil
}

func (s *storage) GetClientByClientID(ctx context.Context, clientID string) (op.Client, error) {
	info, err := s.clients.FindClient(ctx, clientID)
	if err != nil {
		return nil, err
	}

	// The library asks for the Client while it handles the browser's own /authorize request, so this context
	// tells whether that request was signed in from a live SSO Session.
	_, signedIn := signedInFrom(ctx)

	return &client{
		clientID:     info.ClientID,
		redirectURIs: info.RedirectURIs,
		issuer:       s.config.Issuer,
		loginPath:    s.config.LoginPath,
		signedIn:     signedIn,
	}, nil
}

// AuthorizeClientIDSecret answers an unknown Client and a wrong secret the same way, so neither is revealed.
func (s *storage) AuthorizeClientIDSecret(ctx context.Context, clientID, clientSecret string) error {
	err := s.clients.AuthenticateClient(ctx, clientID, clientSecret)

	switch {
	case errors.Is(err, grant.ErrBadClientSecret), errors.Is(err, grant.ErrClientNotFound):
		return oidc.ErrInvalidClient()
	case err != nil:
		return err
	}

	return nil
}

func (s *storage) SetUserinfoFromScopes(ctx context.Context, userinfo *oidc.UserInfo, userID, _ string, scopes []string) error {
	profile, err := s.profileOf(ctx, userID)
	if err != nil {
		return err
	}

	userinfo.Subject = profile.Subject

	for _, scope := range scopes {
		switch scope {
		case oidc.ScopeProfile:
			userinfo.Name = profile.Name
			userinfo.Picture = profile.PictureURL
		case oidc.ScopeEmail:
			userinfo.Email = profile.Email
		}
	}

	return nil
}

// SetUserinfoFromRequest adds the Auth Request's ID as the ID token's jti, so a Client can name the sign-in
// it holds as a proof. It also adds the SSO Session's sid, so a Client can match a logout token to the session
// it started. An Auth Request without a session has no sid to add.
func (s *storage) SetUserinfoFromRequest(ctx context.Context, userinfo *oidc.UserInfo, request op.IDTokenRequest, _ []string) error {
	authReq, ok := request.(*authRequest)
	if !ok {
		return nil
	}

	userinfo.AppendClaims("jti", authReq.req.ID)

	if authReq.req.SessionID == nil {
		return nil
	}

	sid, err := s.sessions.SID(ctx, *authReq.req.SessionID)
	if err != nil {
		return err
	}

	userinfo.AppendClaims("sid", sid)

	return nil
}

// SetUserinfoFromToken serves the profile claims for an access token. The token names its Auth Request, which
// must not be revoked: a Client unlinked from the Account is refused at once. The Auth Request's own expiry does
// not count here, since an access token may outlive it.
func (s *storage) SetUserinfoFromToken(ctx context.Context, userinfo *oidc.UserInfo, tokenID, subject, _ string) error {
	if _, err := s.requests.FindByID(ctx, tokenID); err != nil {
		return err
	}

	return s.SetUserinfoFromScopes(ctx, userinfo, subject, "", []string{oidc.ScopeProfile, oidc.ScopeEmail})
}

func (s *storage) SetIntrospectionFromToken(_ context.Context, _ *oidc.IntrospectionResponse, _, _, _ string) error {
	return errNotOffered
}

func (s *storage) GetPrivateClaimsFromScopes(_ context.Context, _, _ string, _ []string) (map[string]any, error) {
	return nil, nil
}

func (s *storage) GetKeyByIDAndClientID(_ context.Context, _, _ string) (*jose.JSONWebKey, error) {
	return nil, errNotOffered
}

func (s *storage) ValidateJWTProfileScopes(_ context.Context, _ string, _ []string) ([]string, error) {
	return nil, errNotOffered
}

// profileOf returns what the identity context knows of the Account with the given subject.
func (s *storage) profileOf(ctx context.Context, subject string) (grant.AccountProfile, error) {
	accountID, err := s.requests.AccountIDBySubject(ctx, subject)
	if err != nil {
		return grant.AccountProfile{}, err
	}

	return s.accounts.Profile(ctx, accountID)
}

// authRequest wraps an Auth Request for the library, with the Client's public ID and, once the Person signed in, the
// Account's subject.
func (s *storage) authRequest(ctx context.Context, req *grant.AuthRequest) (*authRequest, error) {
	clientID, err := s.requests.ClientIdentifier(ctx, req.ClientID)
	if err != nil {
		return nil, err
	}

	authReq := &authRequest{req: req, clientID: clientID}

	if req.AccountID != nil {
		profile, err := s.accounts.Profile(ctx, *req.AccountID)
		if err != nil {
			return nil, err
		}

		authReq.subject = profile.Subject
	}

	return authReq, nil
}

// authRequest is an Auth Request as the library reads it.
type authRequest struct {
	req      *grant.AuthRequest
	clientID string
	subject  string
}

func (a *authRequest) GetID() string {
	return a.req.ID
}

func (a *authRequest) GetACR() string {
	return ""
}

func (a *authRequest) GetAMR() []string {
	return nil
}

func (a *authRequest) GetAudience() []string {
	return []string{a.clientID}
}

func (a *authRequest) GetAuthTime() time.Time {
	if a.req.AuthTime == nil {
		return time.Time{}
	}

	return *a.req.AuthTime
}

func (a *authRequest) GetClientID() string {
	return a.clientID
}

func (a *authRequest) GetCodeChallenge() *oidc.CodeChallenge {
	return &oidc.CodeChallenge{
		Challenge: a.req.CodeChallenge,
		Method:    oidc.CodeChallengeMethodS256,
	}
}

func (a *authRequest) GetNonce() string {
	return a.req.Nonce
}

func (a *authRequest) GetRedirectURI() string {
	return a.req.RedirectURI
}

func (a *authRequest) GetResponseType() oidc.ResponseType {
	return oidc.ResponseType(a.req.ResponseType)
}

func (a *authRequest) GetResponseMode() oidc.ResponseMode {
	return ""
}

func (a *authRequest) GetScopes() []string {
	return a.req.Scopes
}

func (a *authRequest) GetState() string {
	return a.req.State
}

func (a *authRequest) GetSubject() string {
	return a.subject
}

func (a *authRequest) Done() bool {
	return a.req.Done
}

// client is a confidential Client: client_secret_basic, the code grant and nothing else.
type client struct {
	clientID     string
	redirectURIs []string
	issuer       string
	loginPath    string
	signedIn     bool // the Auth Request is already signed in, so the library goes straight to the callback
}

func (c *client) GetID() string {
	return c.clientID
}

func (c *client) RedirectURIs() []string {
	return c.redirectURIs
}

func (c *client) PostLogoutRedirectURIs() []string {
	return nil
}

func (c *client) ApplicationType() op.ApplicationType {
	return op.ApplicationTypeWeb
}

func (c *client) AuthMethod() oidc.AuthMethod {
	return oidc.AuthMethodBasic
}

func (c *client) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}

func (c *client) GrantTypes() []oidc.GrantType {
	return []oidc.GrantType{oidc.GrantTypeCode}
}

// LoginURL sends the Person to the sign-in page with the Auth Request and the Client's brand. An Auth Request that
// is already signed in goes to the callback instead, so the Person never sees the page.
func (c *client) LoginURL(id string) string {
	if c.signedIn {
		return callbackURL(c.issuer, id)
	}

	query := url.Values{
		"auth_request_id": {id},
		"client_id":       {c.clientID},
	}

	return c.loginPath + "?" + query.Encode()
}

func (c *client) AccessTokenType() op.AccessTokenType {
	return op.AccessTokenTypeJWT
}

func (c *client) IDTokenLifetime() time.Duration {
	return grant.TokenLifetime
}

func (c *client) IsScopeAllowed(scope string) bool {
	switch scope {
	case oidc.ScopeOpenID, oidc.ScopeEmail, oidc.ScopeProfile, oidc.ScopeOfflineAccess:
		return true
	}

	return false
}

func (c *client) IDTokenUserinfoClaimsAssertion() bool {
	return true
}

func (c *client) ClockSkew() time.Duration {
	return 0
}

func (c *client) DevMode() bool {
	return false
}

func (c *client) RestrictAdditionalIdTokenScopes() func([]string) []string {
	return keepScopes
}

func (c *client) RestrictAdditionalAccessTokenScopes() func([]string) []string {
	return keepScopes
}

func keepScopes(scopes []string) []string {
	return scopes
}

// signingKey signs ID and access tokens with the configured ES256 key.
type signingKey struct {
	id  string
	key *ecdsa.PrivateKey
}

func (k signingKey) ID() string {
	return k.id
}

func (k signingKey) SignatureAlgorithm() jose.SignatureAlgorithm {
	return jose.ES256
}

func (k signingKey) Key() any {
	return k.key
}

// publicKey publishes the verification key on /keys.
type publicKey struct {
	id  string
	key *ecdsa.PublicKey
}

func (k publicKey) ID() string {
	return k.id
}

func (k publicKey) Algorithm() jose.SignatureAlgorithm {
	return jose.ES256
}

func (k publicKey) Use() string {
	return "sig"
}

func (k publicKey) Key() any {
	return k.key
}

// keyID derives the kid from the public key, so it is the same on every start with the same key.
func keyID(key *ecdsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return "", fmt.Errorf("key id: %w", err)
	}

	sum := sha256.Sum256(der)

	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// codeHash is what authorization_codes stores: the code itself is never kept.
func codeHash(code string) []byte {
	sum := sha256.Sum256([]byte(code))

	return sum[:]
}

func maxAgeSeconds(maxAge *uint) *int {
	if maxAge == nil {
		return nil
	}

	seconds := int(*maxAge)

	return &seconds
}
