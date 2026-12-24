package main

// The gate in front of the reader. Everything is locked except the few
// routes in open(), so a route added later is locked by itself.
//
// The passkeys are Gehør's: the login page talks to Gehør's account
// service (~/gehoer/cmd/server) on the same host and gets a session
// there. The reader asks that service whose session it is, ends it,
// and gives out a session of its own if the account is a reader here.
// From Gehør it needs utfordring, logg-inn, registrer, kode, konto and
// logg-ut, with the JSON keys they have now.
//
// A phone has a token instead, made here or by Nøklar (noklar.go).
//
// What a friend sees is a Bibliotek of their own (friendView): Aasen
// and Ibsen, no EPUBs, and their own cards.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aasen/internal/tei"
)

const (
	cookieName = "tenar-session"
	apiPrefix  = "/api/v1/"
	// stillInHeader tells login.js that logging out of Gehør failed
	stillInHeader = "X-Gehoer-Still-In"
)

// loginOptions are the login's flags; main.go calls start and lock.
type loginOptions struct {
	accounts, inviteOwner, noklar *string
	open                          *bool
}

func loginFlags() loginOptions {
	return loginOptions{
		accounts: flag.String("accounts", "",
			"Gehør's account service, e.g. "+
				"http://127.0.0.1:8735/gehoer-lagring; "+
				"empty: no login"),
		inviteOwner: flag.String("invite-owner", "",
			"print a login link for the owner with this name, "+
				"and stop"),
		noklar: flag.String("noklar", "",
			"Nøklar's check socket, e.g. "+
				"~/noklar/data/check.sock; empty: only the "+
				"phone tokens made here"),
		open: flag.Bool("open", false,
			"allow -grunn without a login: anyone can read"),
	}
}

func openAccessOrDie(cards string) *access {
	a, err := openAccess(filepath.Join(cards, "access"))
	if err != nil {
		log.Fatalf("access: %v", err)
	}
	return a
}

// start makes the owner's link, if asked, and refuses to run behind
// the front door (-grunn) with everything open.
func (o loginOptions) start(cards string) {
	if *o.inviteOwner != "" {
		a := openAccessOrDie(cards)
		code, err := a.newInvite(*o.inviteOwner, true)
		if err != nil {
			log.Fatalf("access: %v", err)
		}
		fmt.Println(inviteLink("", code))
		os.Exit(0)
	}
	if *o.noklar != "" && *o.accounts == "" {
		log.Fatal("-noklar is for phones, and needs a login: " +
			"give -accounts too")
	}
	if grunnSti != "" && *o.accounts == "" && !*o.open {
		log.Fatal("-grunn puts the reader on the internet: give " +
			"-accounts for a login, or -open for none")
	}
}

// lock puts the gate in front of the owner's mux.
func (o loginOptions) lock(b *Bibliotek, mux http.Handler,
	mal *template.Template, cards string) http.Handler {
	if *o.accounts == "" {
		return mux
	}
	b.account = accountOwner
	g, err := newGate(openAccessOrDie(cards), *o.accounts, mal, mux,
		b.friendRoutes(mal, mux, cards))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("login: accounts at %s", *o.accounts)
	if *o.noklar != "" {
		g.noklar = newNoklar(*o.noklar)
		log.Printf("login: phones also from Nøklar, at %s", *o.noklar)
	}
	return g
}

type gate struct {
	access   *access
	accounts string // Gehør's account service, seen from here
	client   *http.Client
	noklar   *noklar // nil: only the phone tokens made here
	mal      *template.Template
	owner    http.Handler    // all the books
	pauses   []time.Duration // before asking Gehør again
	openMux  *http.ServeMux
	ownMux   *http.ServeMux // the readers page, for the owner

	// friend builds the reader's own library, the first time they come
	friend  func(account string) http.Handler
	mu      sync.Mutex
	friends map[string]http.Handler
}

// newGate locks the owner's handler. accounts is the address of
// Gehør's account service; the browser reaches it by the same path on
// the page's own host.
func newGate(a *access, accounts string, mal *template.Template,
	owner http.Handler, friend func(string) http.Handler) (*gate,
	error) {
	accounts = strings.TrimSuffix(accounts, "/")
	u, err := url.Parse(accounts)
	if err != nil || u.Host == "" || u.Path == "" {
		return nil, fmt.Errorf("-accounts %q: want e.g. "+
			"http://127.0.0.1:8735/gehoer-lagring", accounts)
	}
	g := &gate{access: a, accounts: accounts, mal: mal, owner: owner,
		friend: friend, friends: map[string]http.Handler{},
		client: &http.Client{Timeout: 5 * time.Second},
		pauses: []time.Duration{500 * time.Millisecond,
			1500 * time.Millisecond}}
	g.openRoutes(u.Path)
	g.ownerRoutes()
	a.tidy()
	return g, nil
}

func (g *gate) openRoutes(accountsPath string) {
	m := http.NewServeMux()
	m.Handle("GET /statisk/", g.owner) // fonts, CSS, JS: no book text
	m.Handle("GET /favicon.ico", g.owner)
	m.HandleFunc("GET /login", func(w http.ResponseWriter,
		r *http.Request) {
		g.show(w, "login.html", map[string]string{
			"Accounts": accountsPath,
			"To":       veg(localPath(r.URL.Query().Get("to"))),
		})
	})
	m.HandleFunc("POST /login", g.login)
	m.HandleFunc("POST /login/invite", g.checkInvite)
	m.HandleFunc("POST /logout", g.logout)
	g.openMux = m
}

// logout clears the cookie whatever else happens, also for a session
// that is gone already; so it is open to all.
func (g *gate) logout(w http.ResponseWriter, r *http.Request) {
	setCookie(w, "", -1)
	if c, err := r.Cookie(cookieName); err == nil {
		err = g.access.endSession(hashOf(c.Value))
		if err != nil {
			log.Printf("logout: %v", err)
			http.Error(w, "Utlogginga svikta på tenaren.",
				http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, veg("/login"), http.StatusSeeOther)
}

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	token, bearer := strings.CutPrefix(
		r.Header.Get("Authorization"), "Bearer ")
	if !bearer && !sameOrigin(r) {
		http.Error(w, "wrong origin", http.StatusForbidden)
		return
	}
	if h, pattern := g.openMux.Handler(r); pattern != "" {
		r.Pattern = pattern // for logRequests
		h.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	var who reader
	var ok bool
	if bearer && strings.HasPrefix(r.URL.Path, apiPrefix) {
		// a phone's token opens the API and nothing else
		var err error
		who, err = g.readerOfPhone(r.Context(), token)
		if err != nil {
			refusePhone(w, r, err)
			return
		}
		ok = true
	} else if c, err := r.Cookie(cookieName); err == nil && !bearer {
		who, ok = g.access.readerOf(c.Value)
	}
	if !ok {
		turnAway(w, r)
		return
	}
	if !who.Owner {
		g.friendHandler(who.Account).ServeHTTP(w, r)
		return
	}
	if h, pattern := g.ownMux.Handler(r); pattern != "" {
		r.Pattern = pattern
		h.ServeHTTP(w, r)
		return
	}
	g.owner.ServeHTTP(w, r)
}

func (g *gate) friendHandler(account string) http.Handler {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.friends[account]
	if h == nil {
		h = g.friend(account)
		g.friends[account] = h
	}
	return h
}

// sameOrigin says whether a request that may change something was sent
// from the reader's own pages. Browsers put Origin on every POST.
func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && u.Host == r.Host
}

// turnAway sends a page to the login and back again; anything else
// gets a plain 401.
func turnAway(w http.ResponseWriter, r *http.Request) {
	to := veg("/login") + "?to=" + url.QueryEscape(r.URL.RequestURI())
	page := r.Method == http.MethodGet &&
		!strings.HasPrefix(r.URL.Path, apiPrefix) &&
		strings.Contains(r.Header.Get("Accept"), "text/html")
	switch {
	case r.Header.Get("HX-Request") == "true":
		w.Header().Set("HX-Redirect", veg("/login"))
		w.WriteHeader(http.StatusUnauthorized)
	case page:
		http.Redirect(w, r, to, http.StatusSeeOther)
	default:
		http.Error(w, "log in", http.StatusUnauthorized)
	}
}

// localPath is p when it is a path in the reader, else the front page.
func localPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" ||
		!strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.Contains(p, `\`) {
		return "/"
	}
	return p
}

func setCookie(w http.ResponseWriter, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token,
		Path: veg("/"), MaxAge: age, HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode})
}

// --- logging in ---

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(v)
	if err != nil {
		http.Error(w, "invalid", http.StatusBadRequest)
	}
	return err == nil
}

// checkInvite tells whether a link still works, before the friend makes
// a passkey for nothing.
func (g *gate) checkInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Invite string `json:"invite"`
	}
	if !readBody(w, r, &in) {
		return
	}
	inv, ok := g.access.inviteByID(hashOf(in.Invite))
	if !ok {
		http.Error(w, "no such invite", http.StatusNotFound)
		return
	}
	svarJSON(w, map[string]string{"name": inv.Name})
}

// login trades a session from Gehør for one here.
func (g *gate) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Session string `json:"session"`
		Invite  string `json:"invite"`
	}
	if !readBody(w, r, &in) {
		return
	}
	account, err := g.accountOf(r.Context(), in.Session)
	if !errors.Is(err, errSignedOut) {
		// sessions at Gehør never expire: one that could not be
		// ended is something the person must be told
		if e := g.endAtGehoer(r.Context(), in.Session); e != nil {
			log.Printf("login: %v", e)
			w.Header().Set(stillInHeader, "1")
		}
	}
	if errors.Is(err, errSignedOut) {
		http.Error(w, "log in", http.StatusUnauthorized)
		return
	}
	if err != nil {
		log.Printf("login: %v", err)
		http.Error(w, "accounts do not answer", http.StatusBadGateway)
		return
	}
	who, ok := g.access.reader(account)
	if in.Invite != "" {
		who, err = g.access.redeem(in.Invite, account)
		ok = err == nil
		if err != nil && !errors.Is(err, errNoInvite) {
			log.Printf("login: %v", err)
		}
	}
	if !ok {
		http.Error(w, "not a reader", http.StatusForbidden)
		return
	}
	token, err := g.access.newSession(session{Account: who.Account})
	if err != nil {
		log.Printf("login: %v", err)
		http.Error(w, "could not save",
			http.StatusInternalServerError)
		return
	}
	setCookie(w, token, int(sessionLife/time.Second))
	w.WriteHeader(http.StatusNoContent)
}

var errSignedOut = errors.New("signed out")

// endAtGehoer ends the session at Gehør, which the login page got for
// this login and nothing else. It tries twice. A browser that goes
// away does not stop it.
func (g *gate) endAtGehoer(ctx context.Context, gs string) error {
	ctx = context.WithoutCancel(ctx)
	var err error
	for range 2 {
		var res *http.Response
		res, err = g.ask(ctx, http.MethodPost, "/logg-ut", gs)
		if err != nil {
			continue
		}
		res.Body.Close()
		if res.StatusCode == http.StatusNoContent {
			return nil
		}
		err = fmt.Errorf("logg-ut answered %s", res.Status)
	}
	return err
}

// accountOf asks Gehør whose session it is. Only a 401 means signed
// out. Anything else that goes wrong is Gehør's trouble (a file it
// could not read, a restart), so it is asked again after each pause.
// Sessions here are not touched by any of it: Gehør is asked at login
// only.
func (g *gate) accountOf(ctx context.Context, gs string) (string,
	error) {
	if !accountRE.MatchString(gs) { // a token has the same letters
		return "", errSignedOut
	}
	account, err := g.askAccount(ctx, gs)
	for _, pause := range g.pauses {
		if err == nil || errors.Is(err, errSignedOut) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(pause):
		}
		account, err = g.askAccount(ctx, gs)
	}
	return account, err
}

func (g *gate) askAccount(ctx context.Context, gs string) (string,
	error) {
	res, err := g.ask(ctx, http.MethodGet, "/konto", gs)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return "", errSignedOut
	}
	var info struct {
		Account string `json:"konto"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 8<<10)).Decode(&info)
	if res.StatusCode != http.StatusOK || err != nil ||
		!accountRE.MatchString(info.Account) {
		return "", fmt.Errorf("konto answered %s", res.Status)
	}
	return info.Account, nil
}

func (g *gate) ask(ctx context.Context, method, path,
	gs string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method,
		g.accounts+path, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+gs)
	return g.client.Do(r)
}

func (g *gate) show(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := g.mal.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("mal %s: %v", name, err)
	}
}

// --- what a friend sees ---

// loadOwn reads what each reader has for themself from their folder:
// the owner's is the card folder, a friend's is decks/<account> in it.
// Anything new that belongs to one reader is loaded here, and is then
// per reader with no more ado.
func (b *Bibliotek) loadOwn(dir string) {
	b.kort = b.lesKortstokk(dir)
	b.vising = lesVisingar(dir)
	b.plass = lesLeseplassar(dir)
}

// friendView is the library without the owner's EPUBs, and with the
// friend's own things. Only what is named here is shared: a field added
// to Bibliotek stays the owner's until it is added here too.
func (b *Bibliotek) friendView(dir string) *Bibliotek {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("reader's folder: %v", err)
	}
	f := &Bibliotek{verk: b.verk, modell: b.friendModels(),
		stykke: append([]*tei.Stykke(nil), b.stykke...),
		etter:  b.etter, ordbok: b.ordbok, upphav: b.upphav,
		klient: b.klient, minne: b.minne, pakkar: b.pakkar,
		account: accountFriend}
	f.loadOwn(dir)
	return f
}

// friendModels are the books a friend may fetch from the API: the same
// ones they can read here.
func (b *Bibliotek) friendModels() modellar {
	m := modellar{grammatikkId: b.modell[grammatikkId]}
	for _, s := range b.stykke {
		m[s.Id] = b.modell[s.Id]
	}
	return m
}

// friendRoutes are the pages a friend has: the library's own, and the
// grammar and the static files from the owner's mux.
func (b *Bibliotek) friendRoutes(mal *template.Template,
	owner http.Handler, cards string) func(string) http.Handler {
	return func(account string) http.Handler {
		m := http.NewServeMux()
		b.friendView(filepath.Join(cards, "decks", account)).
			ruter(m, mal)
		m.Handle("GET /del/{id}", owner)
		m.Handle("GET /paragraf/{nr}", owner)
		return m
	}
}
