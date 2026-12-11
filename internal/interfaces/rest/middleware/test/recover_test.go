package test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/middleware"
	"go.uber.org/zap"
)

func TestRecoverHidesThePanic(t *testing.T) {
	handler := middleware.Recover(zap.NewNop())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret detail")
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}

	if strings.Contains(response.Body.String(), "secret detail") {
		t.Fatal("the response leaks the panic value")
	}
}
