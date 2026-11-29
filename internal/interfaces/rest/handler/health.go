// Package handler holds the HTTP handlers.
package handler

import "net/http"

// Healthz answers the readiness probe.
func Healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
