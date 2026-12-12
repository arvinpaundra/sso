package reset

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxBodyBytes caps a reset body; the longest valid one is well under a kilobyte.
const maxBodyBytes = 4 << 10

// emailPattern is the contract's shape check for an email address.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// sendLinkBody is the email a Reset Link goes to. AuthRequestID is raw so that an explicit null is
// told apart from an absent field.
type sendLinkBody struct {
	AuthRequestID json.RawMessage `json:"authRequestId"`
	Email         string          `json:"email"`
}

// sendLinkRequest is a send body that passed validation.
type sendLinkRequest struct {
	AuthRequestID string
	Email         string
}

// decodeSendLink reads and validates the body. A body that fails is answered with an empty 400.
func decodeSendLink(w http.ResponseWriter, r *http.Request) (sendLinkRequest, bool) {
	var body sendLinkBody

	if !decodeBody(w, r, &body) {
		return sendLinkRequest{}, false
	}

	authRequestID, ok := authRequestIDOf(body.AuthRequestID)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)

		return sendLinkRequest{}, false
	}

	email := strings.TrimSpace(body.Email)
	if !validEmail(email) {
		w.WriteHeader(http.StatusBadRequest)

		return sendLinkRequest{}, false
	}

	return sendLinkRequest{AuthRequestID: authRequestID, Email: email}, true
}

// tokenBody is the token from a Reset Link's fragment.
type tokenBody struct {
	Token string `json:"token"`
}

// decodeCheckLink reads and validates the token. A body that fails is an empty 400.
func decodeCheckLink(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body tokenBody

	if !decodeBody(w, r, &body) {
		return "", false
	}

	if !validToken(body.Token) {
		w.WriteHeader(http.StatusBadRequest)

		return "", false
	}

	return body.Token, true
}

// resetPasswordBody is the token and the new password.
type resetPasswordBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// resetPasswordRequest is a reset body that passed validation.
type resetPasswordRequest struct {
	Token    string
	Password string
}

// decodeResetPassword reads and validates the body. A body that fails is an empty 400.
func decodeResetPassword(w http.ResponseWriter, r *http.Request) (resetPasswordRequest, bool) {
	var body resetPasswordBody

	if !decodeBody(w, r, &body) {
		return resetPasswordRequest{}, false
	}

	if !validToken(body.Token) || !validNewPassword(body.Password) {
		w.WriteHeader(http.StatusBadRequest)

		return resetPasswordRequest{}, false
	}

	return resetPasswordRequest(body), true
}

// decodeBody reads a JSON body of at most maxBodyBytes. A body that does not decode is answered
// with an empty 400 and reports false.
func decodeBody(w http.ResponseWriter, r *http.Request, body any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if err := json.NewDecoder(r.Body).Decode(body); err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return false
	}

	return true
}

// authRequestIDOf reads the optional authRequestId. An absent one is "" and valid; a present one
// must be a string of 1 to 64 characters, so an explicit null is refused.
func authRequestIDOf(raw json.RawMessage) (string, bool) {
	if raw == nil {
		return "", true
	}

	var id string

	if err := json.Unmarshal(raw, &id); err != nil {
		return "", false
	}

	n := utf8.RuneCountInString(id)

	return id, n >= 1 && n <= 64
}

// validToken checks the token's length: 1 to 128 characters.
func validToken(token string) bool {
	n := utf8.RuneCountInString(token)

	return n >= 1 && n <= 128
}

// validEmail checks the length and shape of a trimmed email. RFC 5321 caps an address at 254 characters.
func validEmail(email string) bool {
	return utf8.RuneCountInString(email) <= 254 && emailPattern.MatchString(email)
}

// validNewPassword requires at least 8 characters, counted as code points, and at most 72 bytes:
// bcrypt reads no further, so a longer password would be silently cut.
func validNewPassword(password string) bool {
	return utf8.RuneCountInString(password) >= 8 && len(password) <= 72
}
