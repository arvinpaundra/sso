package middleware

import "net/http"

// OriginSecretHeader carries the secret the origin proxy proves itself with.
const OriginSecretHeader = "X-Origin-Secret"

// OriginSecret answers 403 to a request without the proxy's secret, compared in constant time, except
// the readiness probe, which does not pass through the proxy. With the secret, X-Real-IP is the
// Person's address, so it replaces the request's RemoteAddr.
func OriginSecret(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		// not implemented: edge
		return next
	}
}

// NoStore forbids caching every answer, except the signing keys and the discovery document, which
// are public and change rarely.
func NoStore(next http.Handler) http.Handler {
	// not implemented: edge
	return next
}

// SameOrigin answers 403 to a request that is not JSON or whose Origin is not the issuer's. A
// cross-site form cannot send JSON and a cross-site script fails the Origin check, so together with
// the SameSite=Lax session cookie this replaces a CSRF token.
func SameOrigin(issuer string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		// not implemented: edge
		return next
	}
}
