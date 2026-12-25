package main

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// A page at the old address sends people on. Everything else there works
// as before, for the phones and for pages left open.
func TestMoved(t *testing.T) {
	x := newOwnRig(t)
	c := x.in(friendID, "Kari", false)
	x.want(x.do("GET", "/del/3", c, "", asPage...), 200)
	x.g.own.Moved = true

	for _, cookie := range []string{c, ""} {
		w := x.do("GET", "/del/3?a=1&b=%22%3E", cookie, "", asPage...)
		x.want(w, http.StatusGone) // so that sw.js does not keep it
		s := w.Body.String()
		for _, part := range []string{
			`data-to="https://` + ownSite +
				`/del/3?a=1&amp;b=%22%3E"`,
			`<meta name="grunn" content="/bibliotek">`,
			`data-login="/bibliotek/login?to=%2Fdel%2F3%3F`,
			"/bibliotek/statisk/moving.js"} {
			if !strings.Contains(s, part) {
				t.Errorf("%s is not in %.900s", part, s)
			}
		}
		if strings.Contains(s, "secret") {
			t.Error("the page itself is in it")
		}
	}
	// Signed out, the browser can't fetch a new sw.js and keeps the old
	// one. That one asks the net first, so it lets this page through,
	// and the page takes it away. All the page loads must then be open.
	x.want(x.do("GET", "/sw.js", "", ""), 401)
	moving := x.do("GET", "/del/3", "", "", asPage...).Body.String()
	loads := regexp.MustCompile(`(?:src|href)="/bibliotek(/[^"]+)"`).
		FindAllStringSubmatch(moving, -1)
	for _, l := range loads {
		x.want(x.do("GET", l[1], "", ""), 200)
	}
	if !strings.Contains(moving, "/statisk/offline.js") || len(loads) < 4 {
		t.Errorf("the page loads %v", loads)
	}
	// what moving.js and an open page need
	x.want(x.do("GET", "/login", "", "", asPage...), 200)
	x.want(x.do("GET", "/statisk/moving.js", "", ""), 200)
	x.want(x.do("GET", "/cards/deck", c, ""), 200)
	x.want(x.do("GET", "/cards/deck", "", ""), 401)
	x.want(x.do("GET", "/del/3", c, ""), 200)
	x.want(x.do("POST", "/api/v1/log", c, `{"events":[{
		"dev":"w-1","seq":1,"t":"2026-01-02T08:14:03+01:00",
		"type":"place","book":"grammatik","part":"a1",
		"block":"a1.b1"}]}`), 200)
	phone, err := x.g.access.newSession(session{Phone: true,
		Account: friendID})
	if err != nil {
		t.Fatal(err)
	}
	x.want(x.do("GET", "/api/v1/library", "", "", "Authorization",
		"Bearer "+phone, "Accept", "text/html"), 200)

	// the new address has the pages, and what was sent to the old one
	x.f.account = friendID
	page := x.signIn("/", "/")
	x.want(x.at("GET", "/", page), 200)
	if w := x.at("GET", "/api/v1/log", page); !strings.Contains(
		w.Body.String(), "a1.b1") {
		t.Errorf("not in the log: %.200s", w.Body)
	}
}

// Phones may sign in through Nøklar while browsers at the old address
// still use Gehør.
func TestPhoneFromNoklarBesideGehoer(t *testing.T) {
	x := newOwnRig(t)
	n := newFakeNoklar(t)
	x.g.own.noklar = newNoklar(n.socket)
	x.want(x.do("GET", "/api/v1/library", "", "", "Authorization",
		"Bearer "+n.phone(ownerID)), 200)
	x.want(x.do("GET", "/api/v1/library", "", "", "Authorization",
		"Bearer "+newToken()), 401)
	// but a browser's cookie from there is not looked at
	n.times()
	x.want(x.do("GET", "/del/0", "", "", "Cookie",
		noklarCookie+"="+n.page(ownerID)), 401)
	if n.times() != 0 {
		t.Error("asked")
	}
}
