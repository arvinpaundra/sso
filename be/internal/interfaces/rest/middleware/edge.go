package middleware

import (
	"crypto/subtle"
	"mime"
	"net/http"
)

// OriginSecretHeader carries the secret the origin proxy proves itself with.
const OriginSecretHeader = "X-Origin-Secret"

// readinessPath is answered without the secret: the readiness probe does not pass through the proxy.
const readinessPath = "/healthz"

// realIPHeader carries the Person's address as the origin proxy saw it.
const realIPHeader = "X-Real-IP"

// OriginSecret answers 403 to a request without the proxy's secret, compared in constant time, except
// the readiness probe, which does not pass through the proxy. With the secret, X-Real-IP is the
// Person's address, so it replaces the request's RemoteAddr.
func OriginSecret(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == readinessPath {
				next.ServeHTTP(w, r)

				return
			}

			// An empty secret matches nothing, so a missing configuration fails closed.
			provided := r.Header.Get(OriginSecretHeader)
			if secret == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)

				return
			}

			if realIP := r.Header.Get(realIPHeader); realIP != "" {
				r.RemoteAddr = realIP
			}

			next.ServeHTTP(w, r)
		})
	}
}

// NoStore forbids caching every answer, except the signing keys and the discovery document, which
// are public and change rarely.
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isPublic := r.URL.Path == "/keys" || r.URL.Path == "/.well-known/openid-configuration"
		if !isPublic {
			w.Header().Set("Cache-Control", "no-store")
		}

		next.ServeHTTP(w, r)
	})
}

// SameOrigin answers 403 to a request that is not JSON or whose Origin is not the issuer's. A
// cross-site form cannot send JSON and a cross-site script fails the Origin check, so together with
// the SameSite=Lax session cookie this replaces a CSRF token.
func SameOrigin(issuer string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)

				return
			}

			// A missing Origin or the literal "null" never equals a non-empty issuer.
			origin := r.Header.Get("Origin")
			if origin == "" || origin != issuer {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
