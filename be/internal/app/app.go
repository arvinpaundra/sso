// Package app is the composition root: it builds the repositories, use cases, provider and handlers,
// and wires them into the server's handler.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appgrant "github.com/arvinpaundra/sso/internal/application/grant"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	appsession "github.com/arvinpaundra/sso/internal/application/session"
	"github.com/arvinpaundra/sso/internal/config"
	"github.com/arvinpaundra/sso/internal/domain/clock"
	"github.com/arvinpaundra/sso/internal/domain/identity"
	infraclient "github.com/arvinpaundra/sso/internal/infrastructure/client"
	infragoogle "github.com/arvinpaundra/sso/internal/infrastructure/google"
	infragrant "github.com/arvinpaundra/sso/internal/infrastructure/grant"
	infraidentity "github.com/arvinpaundra/sso/internal/infrastructure/identity"
	"github.com/arvinpaundra/sso/internal/infrastructure/oidc"
	infrasession "github.com/arvinpaundra/sso/internal/infrastructure/session"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/account"
	accountlookup "github.com/arvinpaundra/sso/internal/interfaces/rest/handler/accounts"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/authorize"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/google"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/reset"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/signin"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/signout"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/signup"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/router"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// loginPath is the sign-in app's page; the provider sends a Person who is not signed in there.
const loginPath = "/login"

// logoutTimeout bounds one back-channel logout notice, so a slow Client can't hold up the others.
const logoutTimeout = 5 * time.Second

// logoutInterval is how often the server sends the back-channel logout notices that are due.
const logoutInterval = time.Second

// Deps are what the server is built from.
type Deps struct {
	// Context stops the server's background work when it is done.
	Context context.Context
	Config  config.Config
	DB      *gorm.DB
	Logger  *zap.Logger
	Clock   clock.Clock
	Mailer  identity.Mailer

	// GoogleEndpoints and GoogleHTTP locate Google; tests point them at a fake. Zero values mean
	// Google itself and http.DefaultClient.
	GoogleEndpoints infragoogle.Endpoints
	GoogleHTTP      *http.Client

	// LogoutHTTP sends back-channel logout notices to the Clients; tests point it at a fake. Nil means a
	// client with a short timeout.
	LogoutHTTP *http.Client

	// Background runs work that outlives its request; tests pass one they can wait for. Nil means a
	// goroutine of its own.
	Background func(work func())
}

// New returns the server's handler.
func New(deps Deps) (http.Handler, error) {
	if deps.Context == nil {
		return nil, errors.New("new server: context is required")
	}

	cfg := deps.Config

	clients := infraclient.NewRepository(deps.DB)
	accounts := infraidentity.NewRepository(deps.DB)
	sessions := infrasession.NewRepository(deps.DB)
	requests := infragrant.NewRepository(deps.DB)

	getAccount := appidentity.NewGetAccount(accounts)
	startSession := appsession.NewStartSession(sessions, deps.Clock)
	resolveSession := appsession.NewResolveSession(sessions, deps.Clock)
	completeAuthRequest := appgrant.NewCompleteAuthRequest(requests, requests, deps.Clock)

	provider, err := oidc.NewProvider(
		oidc.ProviderConfig{
			Issuer:        cfg.Issuer,
			SigningKey:    cfg.SigningKey,
			LoginPath:     loginPath,
			AllowInsecure: strings.HasPrefix(cfg.Issuer, "http://"),
			Clock:         deps.Clock,
		},
		requests,
		clientsPort{
			clients:      clients,
			authenticate: appclient.NewAuthenticateClient(clients),
		},
		accountsPort{getAccount: getAccount},
		signInsPort{
			recordClientSignIn:  appsession.NewRecordClientSignIn(sessions, sessions, deps.Clock),
			recordSessionClient: appsession.NewRecordSessionClient(sessions, deps.Clock),
			recordConnection:    appclient.NewRecordConnection(clients, deps.Clock),
		},
		sessionsPort{sessions: sessions},
	)
	if err != nil {
		return nil, fmt.Errorf("new server: %w", err)
	}

	hasher := infraidentity.NewBcryptHasher()
	unitOfWork := infraidentity.NewUnitOfWork(deps.DB)
	identityClients := identityClientsPort{
		getAuthRequest: appgrant.NewGetAuthRequest(requests, deps.Clock),
		getClient:      appclient.NewGetClient(clients),
	}

	signIn := signin.New(signin.Deps{
		SignInWithPassword: appidentity.NewSignInWithPassword(
			accounts,
			accounts,
			hasher,
			deps.Clock,
		),
		GetAccount:          getAccount,
		ChangeName:          appidentity.NewChangeName(unitOfWork),
		StartSession:        startSession,
		ResolveSession:      resolveSession,
		CompleteAuthRequest: completeAuthRequest,
		CallbackURL:         provider.CallbackURL,
		Logger:              deps.Logger,
	})

	googleSignIn := google.New(google.Deps{
		Issuer:              cfg.Issuer,
		Google:              googleAdapter{client: newGoogleClient(deps)},
		SignInWithGoogle:    appidentity.NewSignInWithGoogle(unitOfWork, deps.Clock),
		StartSession:        startSession,
		GetAuthRequest:      appgrant.NewGetAuthRequest(requests, deps.Clock),
		CompleteAuthRequest: completeAuthRequest,
		SaveGoogleOutcome:   appgrant.NewSaveGoogleOutcome(requests, deps.Clock),
		GetGoogleOutcome:    appgrant.NewGetGoogleOutcome(requests, deps.Clock),
		GetClient:           appclient.NewGetClient(clients),
		CallbackURL:         provider.CallbackURL,
		Logger:              deps.Logger,
	})

	redirectAfterSignIn := appgrant.NewRedirectAfterSignIn(
		completeAuthRequest,
		appclient.NewGetClient(clients),
		provider.CallbackURL,
		cfg.Issuer,
	)

	signUp := signup.New(signup.Deps{
		SignUp: appidentity.NewSignUp(
			unitOfWork,
			hasher,
			deps.Clock,
			deps.Mailer,
			identityClients,
			cfg.Issuer,
		),
		ConfirmEmail: appidentity.NewConfirmEmail(unitOfWork, deps.Clock),
		SendConfirmationLink: appidentity.NewSendConfirmationLink(
			unitOfWork,
			deps.Clock,
			deps.Mailer,
			identityClients,
			cfg.Issuer,
		),
		StartSession:        startSession,
		RedirectAfterSignIn: redirectAfterSignIn,
		Logger:              deps.Logger,
	})

	authorizeGate := authorize.New(authorize.Deps{
		Provider:       provider,
		ResolveClient:  appclient.NewResolveClient(clients),
		ResolveSession: resolveSession,
		Clock:          deps.Clock,
		Logger:         deps.Logger,
	})

	signOut := signout.New(signout.Deps{
		ResolveSession:      resolveSession,
		GetAccount:          getAccount,
		SignOut:             appsession.NewSignOut(sessions, sessions, clients, deps.Clock),
		StartSignOutRequest: appsession.NewStartSignOutRequest(sessions, clients, deps.Clock),
		ConfirmSignOut:      appsession.NewConfirmSignOut(sessions, sessions, sessions, sessions, clients, deps.Clock),
		IDTokenHint:         provider.IDTokenHint,
		Logger:              deps.Logger,
	})

	resetPassword := reset.New(reset.Deps{
		SendResetLink: appidentity.NewSendResetLink(
			unitOfWork,
			deps.Clock,
			deps.Mailer,
			identityClients,
			cfg.Issuer,
		),
		CheckResetLink:      appidentity.NewCheckResetLink(unitOfWork, deps.Clock),
		ResetPassword:       appidentity.NewResetPassword(unitOfWork, hasher, deps.Clock),
		StartSession:        startSession,
		RedirectAfterSignIn: redirectAfterSignIn,
		Background:          newBackground(deps),
		Logger:              deps.Logger,
	})

	clientAccount := account.New(account.Deps{
		AuthenticateClient: appclient.NewAuthenticateClient(clients),
		CheckProofOfSignIn: appgrant.NewCheckProofOfSignIn(requests, sessions, deps.Clock),
		UnlinkClient: appclient.NewUnlinkClient(
			infraclient.NewUnlinkUnitOfWork(deps.DB),
			deps.Clock,
		),
		DeleteAccount: appidentity.NewDeleteAccount(unitOfWork, deps.Clock),
		IDTokenHint:   provider.IDTokenHint,
		Logger:        deps.Logger,
	})

	accountLookup := accountlookup.New(accountlookup.Deps{
		AuthenticateClient: appclient.NewAuthenticateClient(clients),
		LookUpAccounts:     appidentity.NewLookUpAccounts(accounts),
		Logger:             deps.Logger,
	})

	deliverLogouts := appsession.NewDeliverLogouts(
		infrasession.NewLogoutDeliveries(deps.DB),
		oidc.NewLogoutNotifier(cfg.Issuer, cfg.SigningKey, newLogoutHTTP(deps), deps.Clock),
		deps.Clock,
	)

	go runEvery(deps.Context, logoutInterval, deliverLogouts.Execute, deps.Logger)

	return router.New(
		deps.Logger,
		router.Settings{
			Issuer:       cfg.Issuer,
			OriginSecret: cfg.OriginSecret,
		},
		router.Handlers{
			SignIn:         signIn.SignIn,
			Me:             signIn.Me,
			ChangeProfile:  signIn.ChangeProfile,
			GoogleOutcome:  googleSignIn.Outcome,
			SignUp:         signUp.SignUp,
			ConfirmEmail:   signUp.ConfirmEmail,
			SendLink:       signUp.SendLink,
			GoogleStart:    googleSignIn.Start,
			GoogleCallback: googleSignIn.Callback,
			Logout:         signOut.Logout,
			SignOut:        signOut.SignOut,
			SendResetLink:  resetPassword.SendLink,
			CheckResetLink: resetPassword.CheckLink,
			ResetPassword:  resetPassword.ResetPassword,
			UnlinkAccount:  clientAccount.Unlink,
			DeleteAccount:  clientAccount.Delete,
			LookUpAccounts: accountLookup.LookUp,
			Authorize:      authorizeGate,
			Provider:       provider,
		},
	), nil
}

func newGoogleClient(deps Deps) *infragoogle.Client {
	endpoints := deps.GoogleEndpoints
	if endpoints == (infragoogle.Endpoints{}) {
		endpoints = infragoogle.Endpoints{
			AuthURL:  infragoogle.AuthURL,
			TokenURL: infragoogle.TokenURL,
			Issuer:   infragoogle.Issuer,
		}
	}

	httpClient := deps.GoogleHTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return infragoogle.NewClient(
		deps.Config.GoogleClientID,
		deps.Config.GoogleClientSecret,
		endpoints,
		httpClient,
	)
}

func newLogoutHTTP(deps Deps) *http.Client {
	if deps.LogoutHTTP != nil {
		return deps.LogoutHTTP
	}

	return &http.Client{
		Timeout: logoutTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// newBackground returns deps.Background, or one that starts a goroutine. A panic there is logged: no
// request's recovery covers it, and it would stop the whole server.
func newBackground(deps Deps) func(work func()) {
	if deps.Background != nil {
		return deps.Background
	}

	return func(work func()) {
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					deps.Logger.Error("background work panicked", zap.Any("panic", recovered), zap.Stack("stack"))
				}
			}()

			work()
		}()
	}
}

// runEvery calls work every interval until ctx is done, logging what fails.
func runEvery(ctx context.Context, interval time.Duration, work func(context.Context) error, logger *zap.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		if err := work(ctx); err != nil && ctx.Err() == nil {
			logger.Error("background work failed", zap.Error(err))
		}
	}
}
