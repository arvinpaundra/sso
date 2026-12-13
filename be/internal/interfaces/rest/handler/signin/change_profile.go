package signin

import (
	"net/http"
)

// ChangeProfile answers PATCH /api/me.
func (h *Handler) ChangeProfile(w http.ResponseWriter, _ *http.Request) {
	fail(w, http.StatusInternalServerError, apiError{
		Tag:       "Unexpected",
		Message:   "not implemented: FR5-T1",
		Reference: "STUB-0000",
	})
}
