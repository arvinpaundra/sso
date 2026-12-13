package account

import "net/http"

// Unlink answers POST /account/unlink.
func (h *Handler) Unlink(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w, "FR6-T1")
}
