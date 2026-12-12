// Package web holds what several handlers share: the SSO Session cookie, Reference codes and JSON answers.
package web

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// SessionCookie holds the SSO Session's random ID. The __Host- prefix makes the browser refuse it
// unless it is Secure, host-only and on path /, so no other subdomain can set or read it.
const SessionCookie = "__Host-sid"

// sessionMaxAge matches the SSO Session's absolute limit; the server decides when it really ends.
const sessionMaxAge = 30 * 24 * time.Hour

// SetSession sets the SSO Session cookie.
func SetSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionMaxAge / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSession expires the SSO Session cookie. Its attributes match SetSession, so the browser replaces it.
func ClearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// SessionToken returns the SSO Session cookie's value, or "" without one.
func SessionToken(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}

	return cookie.Value
}

// referenceAlphabet leaves out 0, 1, I and O, so a Person can read a code out without confusion.
const referenceAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewReference returns a Reference code: 8 characters a Person can read out to support, which the
// logs carry with the error behind it.
func NewReference() string {
	var b strings.Builder

	for _, c := range rand.Text()[:8] {
		b.WriteByte(referenceAlphabet[strings.IndexRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", c)])
	}

	return b.String()
}

// JSON writes body as JSON with status.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body)
}
