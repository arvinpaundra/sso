package apptest

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Notice is one back-channel logout request a Client's server received.
type Notice struct {
	Path        string // the Client's back-channel address, which names it: /<client_id>/backchannel
	ContentType string
	LogoutToken string
}

// Backchannel is the Clients' servers: it takes back-channel logout notices at /<client_id>/backchannel
// and answers each with the status set by Answer, 200 by default.
type Backchannel struct {
	server *httptest.Server

	mu       sync.Mutex
	status   int
	received []Notice
}

func newBackchannel(t *testing.T) *Backchannel {
	t.Helper()

	b := &Backchannel{status: http.StatusOK}

	b.server = httptest.NewTLSServer(http.HandlerFunc(b.serve))
	t.Cleanup(b.server.Close)

	return b
}

func (b *Backchannel) serve(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()

	b.mu.Lock()
	defer b.mu.Unlock()

	b.received = append(b.received, Notice{
		Path:        r.URL.Path,
		ContentType: r.Header.Get("Content-Type"),
		LogoutToken: r.PostForm.Get("logout_token"),
	})

	w.WriteHeader(b.status)
}

// URL is the back-channel logout address of the Client clientID.
func (b *Backchannel) URL(clientID string) string {
	return b.server.URL + "/" + clientID + "/backchannel"
}

// Answer sets the status every later notice gets.
func (b *Backchannel) Answer(status int) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.status = status
}

// Received returns the notices so far.
func (b *Backchannel) Received() []Notice {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]Notice(nil), b.received...)
}

// WaitFor waits until at least n notices arrived, failing the test after within, and returns them.
func (b *Backchannel) WaitFor(t *testing.T, n int, within time.Duration) []Notice {
	t.Helper()

	deadline := time.Now().Add(within)

	for {
		received := b.Received()
		if len(received) >= n {
			return received
		}

		if time.Now().After(deadline) {
			t.Fatalf("got %d back-channel notices within %s, want %d: %+v", len(received), within, n, received)
		}

		time.Sleep(50 * time.Millisecond)
	}
}
