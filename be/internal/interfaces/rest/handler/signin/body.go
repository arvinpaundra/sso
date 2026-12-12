package signin

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxBodyBytes caps the sign-in body; the longest valid one is well under a kilobyte.
const maxBodyBytes = 4 << 10

// emailPattern is the contract's shape check for an email address.
var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// signInBody is the JSON the sign-in app sends. AuthRequestID is raw so that an explicit null is
// told apart from an absent field.
type signInBody struct {
	AuthRequestID json.RawMessage `json:"authRequestId"`
	Email         string          `json:"email"`
	Password      string          `json:"password"`
}

// signInRequest is a sign-in body that passed validation. The email is trimmed.
type signInRequest struct {
	AuthRequestID *string
	Email         string
	Password      string
}

// decodeSignIn reads and validates the body. A body that fails is answered with an empty 400 and
// reports false.
func decodeSignIn(w http.ResponseWriter, r *http.Request) (signInRequest, bool) {
	var body signInBody

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return signInRequest{}, false
	}

	request := signInRequest{
		Email:    strings.TrimSpace(body.Email),
		Password: body.Password,
	}

	if body.AuthRequestID != nil {
		var id string

		err := json.Unmarshal(body.AuthRequestID, &id)
		if err != nil || !validAuthRequestID(id) {
			w.WriteHeader(http.StatusBadRequest)

			return signInRequest{}, false
		}

		request.AuthRequestID = &id
	}

	if !validEmail(request.Email) || !validPassword(request.Password) {
		w.WriteHeader(http.StatusBadRequest)

		return signInRequest{}, false
	}

	return request, true
}

// validEmail checks the length and shape of a trimmed email. RFC 5321 caps an address at 254 characters.
func validEmail(email string) bool {
	return utf8.RuneCountInString(email) <= 254 && emailPattern.MatchString(email)
}

// validPassword requires a password. bcrypt reads only the first 72 bytes, so a longer one is refused
// instead of silently cut.
func validPassword(password string) bool {
	return password != "" && len(password) <= 72
}

// validAuthRequestID checks the length of an Auth Request ID before it is looked up.
func validAuthRequestID(id string) bool {
	n := utf8.RuneCountInString(id)

	return n >= 1 && n <= 64
}
