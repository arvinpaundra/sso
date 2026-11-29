// Package router wires the routes of the HTTP server.
package router

import (
	"net/http"

	"github.com/arvinpaundra/sso/internal/interfaces/rest/handler"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/middleware"
	"go.uber.org/zap"
)

type route struct {
	pattern string
	handler http.HandlerFunc
}

// Every route here is a row in docs/07-api.md.
var routes = []route{
	{"GET /healthz", handler.Healthz},
}

// New returns the server's handler.
func New(logger *zap.Logger) http.Handler {
	mux := http.NewServeMux()

	for _, r := range routes {
		mux.Handle(r.pattern, r.handler)
	}

	return middleware.Recover(logger)(mux)
}
