package test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/app/apptest"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/router"
	"go.uber.org/zap"
)

func TestRouteInventory(t *testing.T) {
	want := []string{
		"GET /healthz",
		"POST /api/sign-in",
		"GET /api/me",
		"PATCH /api/me",
		"GET /api/google-outcome",
		"POST /api/sign-up",
		"POST /api/confirm-email",
		"POST /api/confirmation-links",
		"POST /api/sign-out",
		"POST /api/reset-links",
		"POST /api/reset-links/check",
		"POST /api/reset-password",
		"POST /api/accounts/lookup",
		"GET /login/google",
		"GET /callback/google",
		"GET /logout",
		"POST /logout",
		"POST /account/unlink",
		"DELETE /account",
		"GET /authorize",
		"GET /authorize/callback",
		"POST /oauth/token",
		"GET /userinfo",
		"POST /userinfo",
		"GET /keys",
		"GET /.well-known/openid-configuration",
	}

	got := router.Patterns()

	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v (keep docs/07-api.md in step)", got, want)
	}
}

// TestAPIRoutesMatchContract keeps the /api routes and the contract the app is built against in step.
func TestAPIRoutesMatchContract(t *testing.T) {
	var served []string
	for _, pattern := range router.Patterns() {
		_, path, _ := strings.Cut(pattern, " ")
		if strings.HasPrefix(path, "/api/") {
			served = append(served, pattern)
		}
	}
	slices.Sort(served)

	contract := apptest.APIRoutes(t)

	if !slices.Equal(served, contract) {
		t.Fatalf("/api routes = %v, contract = %v", served, contract)
	}
}

func TestHealthz(t *testing.T) {
	response := httptest.NewRecorder()

	server := router.New(
		zap.NewNop(),
		router.Settings{
			Issuer:       "https://sso.example.com",
			OriginSecret: apptest.OriginSecret,
		},
		router.Handlers{
			SignIn:         http.NotFound,
			Me:             http.NotFound,
			ChangeProfile:  http.NotFound,
			GoogleOutcome:  http.NotFound,
			SignUp:         http.NotFound,
			ConfirmEmail:   http.NotFound,
			SendLink:       http.NotFound,
			GoogleStart:    http.NotFound,
			GoogleCallback: http.NotFound,
			Logout:         http.NotFound,
			SignOut:        http.NotFound,
			SendResetLink:  http.NotFound,
			CheckResetLink: http.NotFound,
			ResetPassword:  http.NotFound,
			UnlinkAccount:  http.NotFound,
			DeleteAccount:  http.NotFound,
			LookUpAccounts: http.NotFound,
			Authorize:      http.NotFoundHandler(),
			Provider:       http.NotFoundHandler(),
		},
	)
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}
