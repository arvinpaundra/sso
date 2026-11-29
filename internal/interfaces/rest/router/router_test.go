package router

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"go.uber.org/zap"
)

func TestRouteInventory(t *testing.T) {
	want := []string{
		"GET /healthz",
	}

	got := make([]string, 0, len(routes))
	for _, r := range routes {
		got = append(got, r.pattern)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v (keep docs/07-api.md in step)", got, want)
	}
}

func TestHealthz(t *testing.T) {
	response := httptest.NewRecorder()
	New(zap.NewNop()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}
