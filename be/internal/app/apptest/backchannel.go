package apptest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// noticeTimeout bounds one notice, as the server's own client does.
const noticeTimeout = 5 * time.Second

// Notice is one request a Client's server received: a back-channel logout or a deletion notice.
type Notice struct {
	Path        string // the Client's back-channel address, which names it: /<client_id>/backchannel
	ContentType string
	LogoutToken string // the logout_token form field; empty for a deletion notice
	Body        string
}

// Backchannel is the Clients' servers: it takes back-channel logout notices at /<client_id>/backchannel
// and deletion notices at /<client_id>/account-deleted. It answers each with the status set by Answer, 200
// by default, and leaves the Clients named to Hang without an answer.
type Backchannel struct {
	server *httptest.Server

	mu       sync.Mutex
	status   int
	hanging  map[string]bool
	received []Notice
}

func newBackchannel(t *testing.T) *Backchannel {
	t.Helper()

	b := &Backchannel{
		status:  http.StatusOK,
		hanging: map[string]bool{},
	}

	b.server = httptest.NewTLSServer(http.HandlerFunc(b.serve))
	t.Cleanup(b.server.Close)

	return b
}

func (b *Backchannel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))

	b.mu.Lock()
	status := b.status
	hangs := b.hanging[strings.Split(r.URL.Path, "/")[1]]

	b.received = append(b.received, Notice{
		Path:        r.URL.Path,
		ContentType: r.Header.Get("Content-Type"),
		LogoutToken: form.Get("logout_token"),
		Body:        string(body),
	})
	b.mu.Unlock()

	if hangs {
		<-r.Context().Done()

		return
	}

	w.WriteHeader(status)
}

// URL is the back-channel logout address of the Client clientID.
func (b *Backchannel) URL(clientID string) string {
	return b.server.URL + "/" + clientID + "/backchannel"
}

// DeletionURL is where the Client clientID takes the notice that an Account was deleted.
func (b *Backchannel) DeletionURL(clientID string) string {
	return b.server.URL + "/" + clientID + "/account-deleted"
}

// Hang makes the Client clientID take every later notice without ever answering it.
func (b *Backchannel) Hang(clientID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.hanging[clientID] = true
}

// client sends notices to these servers, with the server's own time limit.
func (b *Backchannel) client() *http.Client {
	client := *b.server.Client()
	client.Timeout = noticeTimeout

	return &client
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
