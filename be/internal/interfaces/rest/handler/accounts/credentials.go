package accounts

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	domainclient "github.com/arvinpaundra/sso/internal/domain/client"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
)

// refusedMessage is the answer to every refused credential. It is the same whatever was wrong, so it
// tells an attacker nothing about which Clients exist.
const refusedMessage = "The Client's credentials are missing or wrong."

// authenticate checks the Client's credentials. A refused one is answered with the 401 and reports false.
func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request) (appclient.ClientView, bool) {
	id, secret, ok := clientCredentials(r)
	if !ok {
		refuseClient(w)

		return appclient.ClientView{}, false
	}

	view, err := h.deps.AuthenticateClient.Execute(r.Context(), appclient.AuthenticateClientInput{
		ClientID: id,
		Secret:   secret,
	})
	if errors.Is(err, domainclient.ErrClientNotFound) || errors.Is(err, domainclient.ErrBadClientSecret) {
		refuseClient(w)

		return appclient.ClientView{}, false
	}
	if err != nil {
		h.unexpected(w, err)

		return appclient.ClientView{}, false
	}

	return view, true
}

// clientCredentials reads the Client's id and secret from the Basic header. Both are unescaped as the
// token endpoint unescapes them. It reports false when the header is missing or not Basic, or when the
// id holds bytes PostgreSQL refuses.
func clientCredentials(r *http.Request) (string, string, bool) {
	rawID, rawSecret, ok := r.BasicAuth()
	if !ok {
		return "", "", false
	}

	id, err := url.QueryUnescape(rawID)
	if err != nil {
		return "", "", false
	}

	secret, err := url.QueryUnescape(rawSecret)
	if err != nil {
		return "", "", false
	}

	if !utf8.ValidString(id) || strings.ContainsRune(id, 0) {
		return "", "", false
	}

	return id, secret, true
}

// refuseClient answers 401 with the same body every time and asks for Basic credentials.
func refuseClient(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Basic")

	web.JSON(w, http.StatusUnauthorized, apiError{
		Tag:     "InvalidClient",
		Message: refusedMessage,
	})
}
