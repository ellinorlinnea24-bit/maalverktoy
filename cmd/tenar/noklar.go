package main

// Signing in through Nøklar, the house's own sign-in. A browser comes
// with Nøklar's cookie and a phone with a token, and the reader asks
// Nøklar whose it is. Phone tokens made here look the same, so
// readerOfPhone looks for a file in access/sessions first.
//
// Whether they may read is for Nøklar's owner to say, on its page
// «Tilgang». Who owns the library is still for access/readers to say.
// The account ids are the same in both, so the cards and the log stay
// where they are.
//
// Nøklar's half is docs/apps.md in its repository.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sync"
	"time"
)

const (
	// the host is never looked up: the client knows only the socket
	noklarCheck = "http://noklar/noklar/check?service=bibliotek"
	// where Nøklar is for a browser, on the reader's own host
	noklarPath   = "/noklar"
	noklarCookie = "__Host-noklar"
	noklarWait   = 3 * time.Second
	// noklarRemember is how long someone signed out at Nøklar may still
	// read. It is there for a page with many pictures.
	noklarRemember = 10 * time.Second
)

// tokenRE is what a token looks like, Nøklar's and the library's own.
var tokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

var (
	errNotReader = errors.New("not a reader")
	errNoklar    = errors.New("no answer from Nøklar")
)

type noklar struct {
	client *http.Client
	now    func() time.Time
	mu     sync.Mutex
	known  map[string]noklarAccount // by the hash of what was asked
}

// noklarAccount is who Nøklar says it is.
type noklarAccount struct {
	Account string    `json:"account"`
	Name    string    `json:"name"`
	Former  []string  `json:"former"` // accounts joined to this one
	until   time.Time // when to ask again
}

// newNoklar asks on Nøklar's socket, which only our own user can open:
// a port could be taken by anyone on the machine while Nøklar is down.
func newNoklar(socket string) *noklar {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}
	return &noklar{now: time.Now, known: map[string]noklarAccount{},
		client: &http.Client{
			Timeout:   noklarWait,
			Transport: &http.Transport{DialContext: dial},
			CheckRedirect: func(*http.Request,
				[]*http.Request) error {
				return http.ErrUseLastResponse
			}}}
}

// check gives the account that a header, a browser's Cookie or a phone's
// Authorization, belongs to: errSignedOut or
// errNotReader when Nøklar says no, errNoklar when it says nothing of
// use. Only a yes is remembered, and counted from before it was asked.
func (n *noklar) check(ctx context.Context,
	header, value string) (noklarAccount, error) {
	// with the header's name, so a token is never taken for a cookie
	id, asked := hashOf(header+": "+value), n.now()
	n.mu.Lock()
	who, ok := n.known[id]
	n.mu.Unlock()
	if ok && asked.Before(who.until) {
		return who, nil
	}
	who, err := n.ask(ctx, header, value)
	if err != nil {
		return who, err
	}
	who.until = asked.Add(noklarRemember)
	n.mu.Lock()
	defer n.mu.Unlock()
	for k, old := range n.known {
		if !asked.Before(old.until) {
			delete(n.known, k)
		}
	}
	n.known[id] = who
	return who, nil
}

func (n *noklar) ask(ctx context.Context,
	header, value string) (noklarAccount, error) {
	var who noklarAccount
	r, err := http.NewRequestWithContext(ctx, http.MethodGet,
		noklarCheck, nil)
	if err != nil {
		return who, err
	}
	r.Header.Set(header, value)
	res, err := n.client.Do(r)
	if err != nil {
		return who, fmt.Errorf("%w: %w", errNoklar, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return who, errSignedOut
	case http.StatusForbidden:
		return who, errNotReader
	default:
		return who, fmt.Errorf("%w: %s", errNoklar, res.Status)
	}
	err = who.read(io.LimitReader(res.Body, 64<<10))
	return who, err
}

// read takes in an answer from Nøklar that said yes.
func (a *noklarAccount) read(from io.Reader) error {
	err := json.NewDecoder(from).Decode(a)
	if err == nil && !accountRE.MatchString(a.Account) {
		err = errors.New("no account in it")
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errNoklar, err)
	}
	return nil
}

// readerOfPhone is the reader a phone's token belongs to.
func (g *gate) readerOfPhone(ctx context.Context,
	token string) (reader, error) {
	if !tokenRE.MatchString(token) {
		return reader{}, errSignedOut
	}
	s, err := g.access.loadSession(hashOf(token))
	if err == nil {
		if !s.Phone { // a browser's
			return reader{}, errSignedOut
		}
		who, err := g.access.loadReader(s.Account)
		if errors.Is(err, os.ErrNotExist) {
			err = errSignedOut
		}
		return who, err
	}
	if !errors.Is(err, os.ErrNotExist) {
		return reader{}, err
	}
	if g.noklar == nil && g.own == nil {
		return reader{}, errSignedOut
	}
	return g.readerAtNoklar(ctx, "Authorization", "Bearer "+token)
}

// readerOfBrowser is the reader whom Nøklar's cookie belongs to. Only
// that one cookie is passed on.
func (g *gate) readerOfBrowser(r *http.Request) (reader, error) {
	c, err := r.Cookie(noklarCookie)
	if err != nil || !tokenRE.MatchString(c.Value) {
		return reader{}, errSignedOut
	}
	return g.readerAtNoklar(r.Context(), "Cookie",
		noklarCookie+"="+c.Value)
}

// readerAtNoklar is the reader Nøklar knows. One it lets in for the
// first time becomes a reader here, but never the owner.
func (g *gate) readerAtNoklar(ctx context.Context,
	header, value string) (reader, error) {
	n := g.noklar
	if n == nil { // browsers use Gehør, but a phone may come from Nøklar
		n = g.own.noklar
	}
	a, err := n.check(ctx, header, value)
	if err != nil {
		return reader{}, err
	}
	return g.readerFrom(a)
}

// readerFrom is the reader an account from Nøklar is.
func (g *gate) readerFrom(a noklarAccount) (reader, error) {
	// someone who joined two accounts may be known by the old one
	for _, id := range append([]string{a.Account}, a.Former...) {
		who, err := g.access.loadReader(id)
		if !errors.Is(err, os.ErrNotExist) {
			return who, err
		}
	}
	return g.access.admit(a.Account, a.Name)
}

// useNoklar signs people in through Nøklar. The reader's own /login and
// /logout stay, so its pages need not know who does the work.
func (g *gate) useNoklar(n *noklar) {
	g.noklar = n
	m := g.openRoutes()
	m.HandleFunc("GET /login", func(w http.ResponseWriter,
		r *http.Request) {
		to := g.base(r).veg(localPath(r.URL.Query().Get("to")))
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, noklarPath+"/login?to="+
			url.QueryEscape(to), http.StatusSeeOther)
	})
	m.HandleFunc("POST /logout", g.logoutAtNoklar)
	g.ownerRoutes()
}

// logoutAtNoklar has the browser send the same form on to Nøklar, which
// ends the session. A session from before Nøklar ends here.
func (g *gate) logoutAtNoklar(w http.ResponseWriter, r *http.Request) {
	setCookie(w, g.base(r), "", -1)
	if c, err := r.Cookie(cookieName); err == nil {
		err = g.access.endSession(hashOf(c.Value))
		if err != nil { // it opens nothing now: no reason to stop
			log.Printf("logout: %v", err)
		}
	}
	http.Redirect(w, r, noklarPath+"/logout",
		http.StatusTemporaryRedirect)
}
