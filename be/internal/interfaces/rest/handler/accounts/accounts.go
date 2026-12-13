// Package accounts answers the Clients' servers that look up the people who use them.
package accounts

import (
	"net/http"

	appclient "github.com/arvinpaundra/sso/internal/application/client"
	appidentity "github.com/arvinpaundra/sso/internal/application/identity"
	"github.com/arvinpaundra/sso/internal/interfaces/rest/web"
	"go.uber.org/zap"
)

// Deps are what the handler needs.
type Deps struct {
	AuthenticateClient *appclient.AuthenticateClient
	LookUpAccounts     *appidentity.LookUpAccounts
	Logger             *zap.Logger
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// apiError is the tagged error body of /api.
type apiError struct {
	Tag       string `json:"_tag"`
	Message   string `json:"message"`
	Reference string `json:"reference,omitempty"`
}

// connectedAccount is one Account in the answer. It never carries an email address.
type connectedAccount struct {
	Subject    string  `json:"subject"`
	Name       string  `json:"name"`
	PictureURL *string `json:"pictureUrl"`
}

// lookUpAnswer is the 200 body.
type lookUpAnswer struct {
	Accounts []connectedAccount `json:"accounts"`
}

// LookUp answers POST /api/accounts/lookup. The Client's credentials are checked before the body is read.
func (h *Handler) LookUp(w http.ResponseWriter, r *http.Request) {
	client, ok := h.authenticate(w, r)
	if !ok {
		return
	}

	subjects, ok := decodeSubjects(w, r)
	if !ok {
		return
	}

	views, err := h.deps.LookUpAccounts.Execute(r.Context(), appidentity.LookUpAccountsInput{
		ClientID: client.ID,
		Subjects: subjects,
	})
	if err != nil {
		h.unexpected(w, err)

		return
	}

	web.JSON(w, http.StatusOK, answerOf(views))
}

// answerOf maps the views to the answer. An empty list is [], never null.
func answerOf(views []appidentity.ConnectedAccountView) lookUpAnswer {
	accounts := make([]connectedAccount, 0, len(views))

	for _, view := range views {
		accounts = append(accounts, connectedAccount{
			Subject:    view.Subject,
			Name:       view.Name,
			PictureURL: pictureOf(view.PictureURL),
		})
	}

	return lookUpAnswer{Accounts: accounts}
}

// pictureOf maps an empty picture to null.
func pictureOf(pictureURL string) *string {
	if pictureURL == "" {
		return nil
	}

	return &pictureURL
}

// unexpected logs the error under a Reference code and answers without the error's text.
func (h *Handler) unexpected(w http.ResponseWriter, err error) {
	reference := web.NewReference()

	h.deps.Logger.Error(
		"accounts lookup failed",
		zap.String("reference", reference),
		zap.Error(err),
	)

	web.JSON(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "Something went wrong. Try again; if it happens again, quote the reference.",
		Reference: reference,
	})
}
