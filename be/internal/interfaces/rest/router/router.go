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

// The route test pins this table, so a route is never added or dropped by accident.
var routes = []route{
	{"GET /healthz", handler.Healthz},
}

// Patterns lists the route patterns in table order, for the route test.
func Patterns() []string {
	patterns := make([]string, 0, len(routes))
	for _, r := range routes {
		patterns = append(patterns, r.pattern)
	}

	return patterns
}

// New returns the server's handler.
func New(logger *zap.Logger) http.Handler {
	mux := http.NewServeMux()

	for _, r := range routes {
		mux.Handle(r.pattern, r.handler)
	}

	return middleware.Recover(logger)(mux)
}
