// Package app is the composition root: it builds the repositories, use cases, provider and handlers,
// and wires them into the server's handler.
package app

import (
	"fmt"
	"net/http"
	"strings"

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
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/authorize"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/google"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/signin"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler/signup"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/router"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// loginPath is the sign-in app's page; the provider sends a Person who is not signed in there.
const loginPath = "/login"

// Deps are what the server is built from.
type Deps struct {
	Config config.Config
	DB     *gorm.DB
	Logger *zap.Logger
	Clock  clock.Clock
	Mailer identity.Mailer

	// GoogleEndpoints and GoogleHTTP locate Google; tests point them at a fake. Zero values mean
	// Google itself and http.DefaultClient.
	GoogleEndpoints infragoogle.Endpoints
	GoogleHTTP      *http.Client
}

// New returns the server's handler.
func New(deps Deps) (http.Handler, error) {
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
			recordClientSignIn: appsession.NewRecordClientSignIn(sessions, sessions, deps.Clock),
			recordConnection:   appclient.NewRecordConnection(clients, deps.Clock),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("new server: %w", err)
	}

	signIn := signin.New(signin.Deps{
		SignInWithPassword: appidentity.NewSignInWithPassword(
			accounts,
			accounts,
			infraidentity.NewBcryptHasher(),
			deps.Clock,
		),
		GetAccount:          getAccount,
		StartSession:        startSession,
		ResolveSession:      resolveSession,
		CompleteAuthRequest: completeAuthRequest,
		CallbackURL:         provider.CallbackURL,
		Logger:              deps.Logger,
	})

	googleSignIn := google.New(google.Deps{
		Issuer:              cfg.Issuer,
		Google:              googleAdapter{client: newGoogleClient(deps)},
		SignInWithGoogle:    appidentity.NewSignInWithGoogle(infraidentity.NewUnitOfWork(deps.DB), deps.Clock),
		StartSession:        startSession,
		GetAuthRequest:      appgrant.NewGetAuthRequest(requests, deps.Clock),
		CompleteAuthRequest: completeAuthRequest,
		SaveGoogleOutcome:   appgrant.NewSaveGoogleOutcome(requests, deps.Clock),
		GetGoogleOutcome:    appgrant.NewGetGoogleOutcome(requests, deps.Clock),
		GetClient:           appclient.NewGetClient(clients),
		CallbackURL:         provider.CallbackURL,
		Logger:              deps.Logger,
	})

	signUp := signup.New(signup.Deps{})

	authorizeGate := authorize.New(authorize.Deps{
		Provider:       provider,
		ResolveClient:  appclient.NewResolveClient(clients),
		ResolveSession: resolveSession,
		Clock:          deps.Clock,
		Logger:         deps.Logger,
	})

	return router.New(
		deps.Logger,
		router.Settings{
			Issuer:       cfg.Issuer,
			OriginSecret: cfg.OriginSecret,
		},
		router.Handlers{
			SignIn:         signIn.SignIn,
			Me:             signIn.Me,
			GoogleOutcome:  googleSignIn.Outcome,
			SignUp:         signUp.SignUp,
			ConfirmEmail:   signUp.ConfirmEmail,
			SendLink:       signUp.SendLink,
			GoogleStart:    googleSignIn.Start,
			GoogleCallback: googleSignIn.Callback,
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
