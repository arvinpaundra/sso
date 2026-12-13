package accounts

import (
	"encoding/json"
	"net/http"
)

// maxBodyBytes caps a look-up body, so a huge one is refused before it is read in full.
const maxBodyBytes = 64 << 10

// maxSubjects is the most Subjects one look-up may ask for, counted as sent.
const maxSubjects = 200

// lookUpBody is the look-up request. Fields other than subjects are ignored.
type lookUpBody struct {
	Subjects []string `json:"subjects"`
}

// decodeSubjects reads the Subjects. A body that is not JSON, is over the cap, or asks for no Subject or
// more than maxSubjects is answered with an empty 400.
func decodeSubjects(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var body lookUpBody

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return nil, false
	}

	n := len(body.Subjects)
	if n < 1 || n > maxSubjects {
		w.WriteHeader(http.StatusBadRequest)

		return nil, false
	}

	return body.Subjects, true
}
