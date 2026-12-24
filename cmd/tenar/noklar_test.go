package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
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
	pages  map[string]string // the same for a browser's cookie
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
		phones: map[string]string{}, pages: map[string]string{}}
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
	if r.Method+r.URL.String() != "GET/noklar/check?service=bibliotek" {
		n.t.Errorf("asked %s %s", r.Method, r.URL)
	}
	auth, cookie := r.Header.Get("Authorization"), r.Header["Cookie"]
	token, phone := strings.CutPrefix(auth, "Bearer ")
	answer, ok := n.phones[token]
	if !phone {
		// Nøklar's own cookie, and no other
		token, ok = strings.CutPrefix(strings.Join(cookie, "|"),
			"__Host-noklar=")
		if !ok || strings.ContainsAny(token, ";|") {
			n.t.Errorf("cookies: %d", len(cookie))
		}
		answer, ok = n.pages[token]
	} else if cookie != nil {
		n.t.Error("a cookie beside a token")
	}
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
	return n.signIn(n.phones, account, former)
}

// page signs in a browser at Nøklar.
func (n *fakeNoklar) page(account string, former ...string) string {
	n.t.Helper()
	return n.signIn(n.pages, account, former)
}

func (n *fakeNoklar) signIn(kind map[string]string, account string,
	former []string) string {
	n.t.Helper()
	answer, err := json.Marshal(map[string]any{"account": account,
		"name": "Kari", "owner": true, "passkey": true,
		"services": []string{"bibliotek"}, "former": former})
	if err != nil {
		n.t.Fatal(err)
	}
	token := newToken()
	n.mu.Lock()
	kind[token] = string(answer)
	n.mu.Unlock()
	return token
}

func (n *fakeNoklar) end(token string) {
	n.mu.Lock()
	delete(n.phones, token)
	delete(n.pages, token)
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
	x.g.useNoklar(newNoklar(x.n.socket))
	x.g.noklar.now = func() time.Time { return *x.now }
	x.name = noklarCookie
	return x
}

// in is a reader known here from before, signed in at Nøklar.
func (x noklarRig) in(account, name string, owner bool) string {
	x.t.Helper()
	err := writePrivate(x.g.access.file("readers", account), reader{
		Account: account, Name: name, Owner: owner, Made: *x.now})
	if err != nil {
		x.t.Fatal(err)
	}
	return x.n.page(account)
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
	// a cookie beside a bad token does not save it
	x.want(x.do("GET", "/del/0", cookie, "", "Authorization",
		"Bearer "+friend), 401)
	if n := x.n.times(); n != 0 {
		t.Errorf("asked %d times", n)
	}
	x.want(x.do("GET", "/api/v1/library", owner, ""), 401) // a cookie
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
	x.in(friendID, "Kari", false)
	own, err := x.g.access.newSession(session{Account: friendID,
		Phone: true})
	if err != nil {
		t.Fatal(err)
	}
	x.library(own, 200)
	old, err := x.g.access.newSession(session{Account: friendID})
	if err != nil {
		t.Fatal(err)
	}
	x.library(old, 401) // a browser's, as a token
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
	phone := x.n.phone(friendID)
	x.n.say(403, "no access")
	x.library(phone, 403)
	// a no is not remembered
	x.n.say(0, "")
	x.library(phone, 200)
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
	x := newRig(t)
	n := newFakeNoklar(t)
	x.in(friendID, "Kari", false)
	x.want(x.do("GET", "/api/v1/library", "", "", "Authorization",
		"Bearer "+n.phone(friendID)), 401)
	x.want(x.do("GET", "/", "", "", "Cookie",
		noklarCookie+"="+n.page(friendID)), 401)
}

var asPage = []string{"Accept", "text/html"}

func TestNoklarBrowser(t *testing.T) {
	x := newNoklarRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.want(x.do("GET", "/del/0", owner, ""), 200)
	x.want(x.do("GET", "/api/v1/library", owner, ""), 200)
	x.want(x.do("GET", "/api/v1/books/eiga.zip", owner, ""), 200)
	x.want(x.do("GET", "/api/v1/books/eiga.zip", friend, ""), 404)
	// Nøklar's owner is not the library's
	x.want(x.do("GET", "/readers", friend, ""), 404)
	// other cookies stay here, the fake sees to that
	x.want(x.do("GET", "/del/0", "", "", "Cookie",
		"a=b; "+noklarCookie+"="+owner+"; c=d"), 200)
	// a token is no cookie, and a cookie no token
	x.want(x.do("GET", "/del/0", x.n.phone(ownerID), ""), 401)
	x.library(owner, 401)
	x.want(x.do("GET", "/del/0", "odd;value", ""), 401)
}

func TestNoklarSignInAndOut(t *testing.T) {
	x := newNoklarRig(t)
	goes := func(w *httptest.ResponseRecorder, code int, to string) {
		t.Helper()
		x.want(w, code)
		if got := w.Header().Get("Location"); got != to {
			t.Errorf("goes to %q, want %q", got, to)
		}
	}
	w := x.do("GET", "/del/3?a=1", "", "", asPage...)
	goes(w, 303, "/bibliotek/login?to=%2Fdel%2F3%3Fa%3D1")
	goes(x.do("GET", "/login?to=%2Fdel%2F3%3Fa%3D1", "", ""), 303,
		"/noklar/login?to=%2Fbibliotek%2Fdel%2F3%3Fa%3D1")
	for _, to := range []string{"", "https://evil.example",
		"//evil.example", "/%5Cevil"} {
		goes(x.do("GET", "/login?to="+to, "", ""), 303,
			"/noklar/login?to=%2Fbibliotek%2F")
	}
	w = x.do("GET", "/del/3", "", "", "HX-Request", "true")
	x.want(w, 401)
	if w.Header().Get("HX-Redirect") !=
		"/bibliotek/login?to=%2Fdel%2F3" {
		t.Error("htmx is not sent to the login")
	}

	// a session from before Nøklar opens nothing, and logging out
	// ends it
	x.in(ownerID, "Eigar", true)
	old, err := x.g.access.newSession(session{Account: ownerID})
	if err != nil {
		t.Fatal(err)
	}
	was := []string{"Cookie", cookieName + "=" + old}
	x.want(x.do("GET", "/", "", "", was...), 401)
	w = x.do("POST", "/logout", "", "", was...)
	goes(w, 307, "/noklar/logout")
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("the old cookie stays: %d", len(c))
	}
	if _, ok := x.g.access.readerOf(old); ok {
		t.Error("the old session stays")
	}
	x.want(x.do("POST", "/logout", "", "", "Origin",
		"https://evil.example"), 403)
	// Gehør's way in is shut
	x.want(x.do("POST", "/login", "", "{}"), 401)
	x.want(x.do("POST", "/login/invite", "", "{}"), 401)
}

// One whom Nøklar lets in for the first time gets a place of their own,
// as a friend, and is the same reader from the phone.
func TestNoklarNewReader(t *testing.T) {
	x := newNoklarRig(t)
	x.in(ownerID, "Eigar", true)
	page, phone := x.n.page(otherID), x.n.phone(otherID)
	x.want(x.do("POST", "/kort", page,
		"slag=ord&bok=grammatik&ord=hest&tekst=ein+hest"), 200)
	r, ok := x.g.access.reader(otherID)
	if !ok || r.Owner || r.Name != "Kari" {
		t.Errorf("reader %v: %+v", ok, r)
	}
	x.want(x.do("GET", "/api/v1/books/eiga.zip", page, ""), 404)
	w := x.with(phone, "GET", "/api/v1/log", "")
	x.want(w, 200)
	if !strings.Contains(w.Body.String(), "hest") {
		t.Error("the phone misses the card")
	}
	x.library(x.n.phone(friendID), 200) // a phone may come first
	if n := len(x.g.access.readers()); n != 3 {
		t.Errorf("%d readers", n)
	}

	// joined with an account known here: no new reader is made
	x.want(x.do("GET", "/", x.n.page("joined-account-001", ownerID),
		""), 200)
	if n := len(x.g.access.readers()); n != 3 {
		t.Errorf("%d readers after joining", n)
	}
}

// A no is told on a page, never by a new trip to the login: that would
// go in a ring. Trouble signs nobody out.
func TestNoklarPageSaysWhy(t *testing.T) {
	x := newNoklarRig(t)
	page := x.in(friendID, "Kari", false)
	x.n.say(403, "no access")
	w := x.do("GET", "/", page, "", asPage...)
	x.want(w, 403)
	if s := w.Body.String(); !strings.Contains(s, "tilgang") ||
		!strings.Contains(s, "/bibliotek/logout") {
		t.Errorf("403 page: %.300s", s)
	}
	x.want(x.do("GET", "/cards/deck", page, ""), 403)
	x.n.say(500, "")
	w = x.do("GET", "/del/3?a=1", page, "", asPage...)
	x.want(w, 502)
	if s := w.Body.String(); !strings.Contains(s, "svarar ikkje") ||
		!strings.Contains(s, "/bibliotek/del/3?a=1") ||
		strings.Contains(s, "/logout") {
		t.Errorf("502 page: %.300s", s)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("trouble touches the cookies")
	}
	x.n.say(0, "")
	x.want(x.do("GET", "/", page, "", asPage...), 200)
	x.n.end(page)
	x.later(noklarRemember)
	x.want(x.do("GET", "/", page, "", asPage...), 303)
}

func TestNoklarReadersPage(t *testing.T) {
	x := newNoklarRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.in(friendID, "Kari", false)
	w := x.do("GET", "/readers", owner, "")
	x.want(w, 200)
	s := w.Body.String()
	for _, p := range []string{"/readers/invite", "/readers/remove"} {
		if strings.Contains(s, p) {
			t.Errorf("%s is on the page", p)
		}
		if c := x.do("POST", p, owner, "name=x&account="+
			friendID).Code; c != 404 && c != 405 {
			t.Errorf("%s: %d", p, c)
		}
	}
	if !strings.Contains(s, "/noklar/access") {
		t.Error("no way to Nøklar's page")
	}
	// a phone can still get a token here
	w = x.do("POST", "/readers/phone", owner, "")
	x.want(w, 200)
	token := regexp.MustCompile(`value="([\w-]{43})"`).
		FindStringSubmatch(w.Body.String())
	if token == nil {
		t.Fatal("no token")
	}
	x.n.stop()
	x.library(token[1], 200)
}
