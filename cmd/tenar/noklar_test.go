package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"aasen/internal/drill"
)

// fakeNoklar answers /noklar/check on a socket, as its docs/apps.md
// says it does.
type fakeNoklar struct {
	t      *testing.T
	socket string
	server *httptest.Server
	mu     sync.Mutex
	phones map[string]string // token: the 200 answer
	status int               // if set, the answer to everything
	body   string            // with that
	asked  int
}

func newFakeNoklar(t *testing.T) *fakeNoklar {
	t.Helper()
	// t.TempDir is too long a name for a socket
	dir, err := os.MkdirTemp("", "nk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	n := &fakeNoklar{t: t, socket: filepath.Join(dir, "s"),
		phones: map[string]string{}}
	n.start()
	t.Cleanup(n.stop)
	return n
}

func (n *fakeNoklar) start() {
	l, err := net.Listen("unix", n.socket)
	if err != nil {
		n.t.Fatal(err)
	}
	n.server = httptest.NewUnstartedServer(n)
	n.server.Listener.Close()
	n.server.Listener = l
	n.server.Start()
}

func (n *fakeNoklar) stop() { n.server.Close() }

func (n *fakeNoklar) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked++
	if r.Method+r.URL.String() != "GET/noklar/check?service=bibliotek" ||
		r.Header.Get("Cookie") != "" {
		n.t.Errorf("asked %s %s", r.Method, r.URL)
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	answer, ok := n.phones[token]
	switch {
	case n.status == http.StatusFound:
		http.Redirect(w, r, "/noklar/login", n.status)
	case n.status != 0:
		w.WriteHeader(n.status)
		w.Write([]byte(n.body))
	case !ok:
		http.Error(w, "signed out", http.StatusUnauthorized)
	default:
		w.Write([]byte(answer))
	}
}

// phone signs in a phone at Nøklar.
func (n *fakeNoklar) phone(account string, former ...string) string {
	n.t.Helper()
	answer, err := json.Marshal(map[string]any{"account": account,
		"name": "Kari", "owner": true, "passkey": true,
		"services": []string{"bibliotek"}, "former": former})
	if err != nil {
		n.t.Fatal(err)
	}
	token := newToken()
	n.mu.Lock()
	n.phones[token] = string(answer)
	n.mu.Unlock()
	return token
}

func (n *fakeNoklar) end(token string) {
	n.mu.Lock()
	delete(n.phones, token)
	n.mu.Unlock()
}

func (n *fakeNoklar) say(status int, body string) {
	n.mu.Lock()
	n.status, n.body = status, body
	n.mu.Unlock()
}

// times is how often Nøklar was asked since the last time.
func (n *fakeNoklar) times() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	asked := n.asked
	n.asked = 0
	return asked
}

// noklarRig is a library that asks a Nøklar, with a clock to turn.
type noklarRig struct {
	rig
	n   *fakeNoklar
	now *time.Time
}

func newNoklarRig(t *testing.T) noklarRig {
	t.Helper()
	x := noklarRig{newRig(t), newFakeNoklar(t), new(time.Time)}
	*x.now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	x.g.noklar = newNoklar(x.n.socket)
	x.g.noklar.now = func() time.Time { return *x.now }
	return x
}

func (x noklarRig) later(d time.Duration) { *x.now = x.now.Add(d) }

func (x noklarRig) with(token, method, path,
	body string) *httptest.ResponseRecorder {
	x.t.Helper()
	return x.do(method, path, "", body, "Authorization",
		"Bearer "+token)
}

func (x noklarRig) library(token string, status int) string {
	x.t.Helper()
	w := x.with(token, "GET", "/api/v1/library", "")
	x.want(w, status)
	return w.Body.String()
}

func TestNoklarPhone(t *testing.T) {
	x := newNoklarRig(t)
	x.in(ownerID, "Eigar", true)
	cookie := x.in(friendID, "Kari", false)
	owner, friend := x.n.phone(ownerID), x.n.phone(friendID)

	if !strings.Contains(x.library(owner, 200), "Oppdikta") {
		t.Error("the owner's phone misses the books")
	}
	// Nøklar calls everyone the owner here, and it does not count
	if strings.Contains(x.library(friend, 200), "Oppdikta") {
		t.Error("the friend's phone sees the owner's books")
	}
	x.want(x.with(friend, "GET", "/api/v1/books/eiga.zip", ""), 404)

	// the API and nothing else, and Nøklar is not even asked
	x.n.times()
	for _, p := range []string{"/", "/del/0", "/readers", "/kort"} {
		x.want(x.with(owner, "GET", p, ""), 401)
	}
	x.want(x.do("GET", "/api/v1/library", owner, ""), 401) // a cookie
	// a cookie beside a bad token does not save it
	x.want(x.do("GET", "/del/0", cookie, "", "Authorization",
		"Bearer "+friend), 401)
	if n := x.n.times(); n != 0 {
		t.Errorf("asked %d times", n)
	}
	x.want(x.do("GET", "/api/v1/library", cookie, "", "Authorization",
		"Bearer "+newToken()), 401)
}

// The cards made in the browser are there on the phone, and the phone's
// answers land in the same log.
func TestNoklarKeepsTheLog(t *testing.T) {
	x := newNoklarRig(t)
	cookie := x.in(friendID, "Kari", false)
	x.want(x.do("POST", "/kort", cookie,
		"slag=ord&bok=grammatik&ord=hest&tekst=ein+hest"), 200)
	phone := x.n.phone(friendID)

	var before, after struct {
		Dev    string
		Events []json.RawMessage
	}
	read := func(v any) {
		t.Helper()
		w := x.with(phone, "GET", "/api/v1/log", "")
		x.want(w, 200)
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
	}
	read(&before)
	if len(before.Events) != 1 ||
		!strings.Contains(string(before.Events[0]), "hest") {
		t.Fatalf("the phone has %s", before.Events)
	}
	x.want(x.with(phone, "POST", "/api/v1/log", `{"events":[{
		"dev":"phone","seq":1,"t":"2026-01-02T08:14:03+01:00",
		"type":"place","book":"grammatik","part":"a1",
		"block":"a1.b1"}]}`), 200)
	read(&after)
	if after.Dev != before.Dev || len(after.Events) != 2 {
		t.Errorf("dev %q, then %q with %d events", before.Dev,
			after.Dev, len(after.Events))
	}
	data, err := os.ReadFile(filepath.Join(x.cards, "decks", friendID,
		drill.LogFile))
	if err != nil || !strings.Contains(string(data), `"phone"`) {
		t.Errorf("not in the reader's own folder: %v", err)
	}
}

// Tokens made here work as before, and Nøklar never sees them.
func TestOwnPhoneIsNotAskedAbout(t *testing.T) {
	x := newNoklarRig(t)
	cookie := x.in(friendID, "Kari", false)
	own, err := x.g.access.newSession(session{Account: friendID,
		Phone: true})
	if err != nil {
		t.Fatal(err)
	}
	x.library(own, 200)
	x.library(cookie, 401) // a browser's, as a token
	for _, bad := range []string{"", "x", own + "x", own[1:] + " "} {
		x.library(bad, 401)
	}
	// a file that can't be read just now signs nobody out
	file := x.g.access.file("sessions", hashOf(own))
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte(`{"acc`), 0o600)
	x.library(own, 500)
	os.WriteFile(file, good, 0o600)
	x.n.stop()
	x.library(own, 200)
	if n := x.n.times(); n != 0 {
		t.Errorf("asked %d times", n)
	}
}

func TestNoklarSaysNo(t *testing.T) {
	x := newNoklarRig(t)
	x.in(friendID, "Kari", false)
	x.library(newToken(), 401)
	x.library(x.n.phone(otherID), 403) // known there, no reader here
	phone := x.n.phone(friendID)
	x.n.say(403, "no access")
	x.library(phone, 403)
	// a no is not remembered
	x.n.say(0, "")
	x.library(phone, 200)
	// and one who is removed here is out at once
	if err := x.g.access.removeReader(friendID); err != nil {
		t.Fatal(err)
	}
	x.library(phone, 403)
}

func TestNoklarInTrouble(t *testing.T) {
	x := newNoklarRig(t)
	x.in(friendID, "Kari", false)
	phone := x.n.phone(friendID)
	for _, c := range []struct {
		status int
		body   string
	}{{500, ""}, {503, ""}, {400, "no such service"}, {404, ""},
		{429, ""}, {302, ""}, {204, ""}, {200, ""}, {200, "ok\n"},
		{200, `{}`}, {200, `{"account":"../../x"}`}} {
		x.n.say(c.status, c.body)
		x.library(phone, 502)
	}
	x.n.say(0, "")
	x.library(phone, 200)

	x.n.stop()
	x.library(phone, 200) // for as long as the answer is remembered
	x.later(noklarRemember)
	x.library(phone, 502)
	x.library(newToken(), 502) // nobody can tell
	x.n.start()
	x.library(phone, 200)
}

func TestNoklarTooSlow(t *testing.T) {
	x := newNoklarRig(t)
	x.in(friendID, "Kari", false)
	phone := x.n.phone(friendID)
	x.g.noklar.client.Timeout = 50 * time.Millisecond
	x.n.mu.Lock() // the fake waits
	x.library(phone, 502)
	x.n.mu.Unlock()
}

// Many requests at once ask only once, and a phone that is ended is out
// ten seconds later, however busy it is.
func TestNoklarEndsPhone(t *testing.T) {
	x := newNoklarRig(t)
	x.in(friendID, "Kari", false)
	phone, other := x.n.phone(friendID), x.n.phone(friendID)
	for range 9 {
		x.library(phone, 200)
		x.later(time.Second)
	}
	if n := x.n.times(); n != 1 {
		t.Errorf("asked %d times", n)
	}
	x.n.end(phone)
	x.later(time.Second)
	x.library(phone, 401)
	x.library(phone, 401)
	x.library(other, 200)
	x.later(time.Hour)
	x.library(other, 200)
	if n := len(x.g.noklar.known); n != 1 {
		t.Errorf("%d answers kept", n)
	}
}

// Someone who joined two accounts at Nøklar keeps the cards they have
// under the old one.
func TestNoklarFormerAccount(t *testing.T) {
	x := newNoklarRig(t)
	cookie := x.in(friendID, "Kari", false)
	x.want(x.do("POST", "/kort", cookie,
		"slag=ord&bok=grammatik&ord=hest&tekst=ein+hest"), 200)
	phone := x.n.phone(otherID, "gone-account-00001", friendID)
	w := x.with(phone, "GET", "/api/v1/log", "")
	x.want(w, 200)
	if !strings.Contains(w.Body.String(), "hest") {
		t.Errorf("the cards are lost: %s", w.Body)
	}
}

func TestWithoutNoklar(t *testing.T) {
	x := newNoklarRig(t)
	x.in(friendID, "Kari", false)
	x.g.noklar = nil
	x.library(x.n.phone(friendID), 401)
}
