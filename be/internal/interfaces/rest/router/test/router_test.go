package test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/router"
	"go.uber.org/zap"
)

func TestRouteInventory(t *testing.T) {
	want := []string{
		"GET /healthz",
	}

	got := router.Patterns()

	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v (keep docs/07-api.md in step)", got, want)
	}
}

func TestHealthz(t *testing.T) {
	response := httptest.NewRecorder()
	router.New(zap.NewNop()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}
