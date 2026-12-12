package signup

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxBodyBytes caps a sign-up body; the longest valid one is well under a kilobyte.
const maxBodyBytes = 4 << 10

// emailPattern is the contract's shape check for an email address.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// signUpBody is the JSON the sign-in app sends. AuthRequestID is raw so that an explicit null is
// told apart from an absent field.
type signUpBody struct {
	AuthRequestID json.RawMessage `json:"authRequestId"`
	Name          string          `json:"name"`
	Email         string          `json:"email"`
	Password      string          `json:"password"`
}

// signUpRequest is a sign-up body that passed validation. The name and email are trimmed.
type signUpRequest struct {
	AuthRequestID string
	Name          string
	Email         string
	Password      string
}

// decodeSignUp reads and validates the body. A body that fails is answered with an empty 400 and
// reports false.
func decodeSignUp(w http.ResponseWriter, r *http.Request) (signUpRequest, bool) {
	var body signUpBody

	if !decodeBody(w, r, &body) {
		return signUpRequest{}, false
	}

	authRequestID, ok := authRequestIDOf(body.AuthRequestID)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)

		return signUpRequest{}, false
	}

	request := signUpRequest{
		AuthRequestID: authRequestID,
		Name:          strings.TrimSpace(body.Name),
		Email:         strings.TrimSpace(body.Email),
		Password:      body.Password,
	}

	if !validName(body.Name, request.Name) || !validEmail(request.Email) || !validNewPassword(request.Password) {
		w.WriteHeader(http.StatusBadRequest)

		return signUpRequest{}, false
	}

	return request, true
}

// confirmEmailBody is the token from the Confirmation Link's fragment.
type confirmEmailBody struct {
	Token string `json:"token"`
}

// decodeConfirmEmail reads and validates the token. A body that fails is an empty 400.
func decodeConfirmEmail(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body confirmEmailBody

	if !decodeBody(w, r, &body) {
		return "", false
	}

	n := utf8.RuneCountInString(body.Token)
	if n < 1 || n > 128 {
		w.WriteHeader(http.StatusBadRequest)

		return "", false
	}

	return body.Token, true
}

// sendLinkBody is the email a new Confirmation Link goes to.
type sendLinkBody struct {
	AuthRequestID json.RawMessage `json:"authRequestId"`
	Email         string          `json:"email"`
}

// sendLinkRequest is a resend body that passed validation.
type sendLinkRequest struct {
	AuthRequestID string
	Email         string
}

// decodeSendLink reads and validates the body. A body that fails is an empty 400.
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

// validName checks the name as typed (at most 100 characters) and once trimmed (not blank).
func validName(typed, trimmed string) bool {
	return utf8.RuneCountInString(typed) <= 100 && trimmed != ""
}

// validEmail checks the length and shape of a trimmed email. RFC 5321 caps an address at 254 characters.
func validEmail(email string) bool {
	return utf8.RuneCountInString(email) <= 254 && emailPattern.MatchString(email)
}

// validNewPassword requires at least 10 characters, counted as code points, and at most 72 bytes:
// bcrypt reads no further, so a longer password would be silently cut.
func validNewPassword(password string) bool {
	return utf8.RuneCountInString(password) >= 10 && len(password) <= 72
}
