package main

// The readers page, for the owner only: who may read, the links not
// used yet, and the phones. A new link or token is shown once, right
// after it is made; only its hash is kept.

import (
	"log"
	"net/http"
	"strings"
	"unicode/utf8"
)

// What the front page shows of the account, left in its top line.
const (
	accountOwner  = "owner"
	accountFriend = "friend"
)

type readersPage struct {
	Readers []reader
	Invites []invite
	Phones  []session
	Link    string // just made
	Token   string // just made
}

// inviteLink keeps the code behind the #, which browsers never send:
// it stays out of logs and link previews.
func inviteLink(site, code string) string {
	return site + veg("/login") + "#" + code
}

func siteOf(r *http.Request) string {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func (g *gate) ownerRoutes() {
	m := http.NewServeMux()
	page := func(w http.ResponseWriter, link, token string) {
		p := readersPage{Readers: g.access.readers(),
			Invites: g.access.invites(), Link: link, Token: token}
		for _, s := range g.access.sessions() {
			if s.Phone {
				p.Phones = append(p.Phones, s)
			}
		}
		g.show(w, "readers.html", p)
	}
	back := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, veg("/readers"), http.StatusSeeOther)
	}
	fail := func(w http.ResponseWriter, err error) {
		log.Printf("readers: %v", err)
		http.Error(w, "could not save",
			http.StatusInternalServerError)
	}
	m.HandleFunc("GET /readers", func(w http.ResponseWriter,
		r *http.Request) {
		page(w, "", "")
	})
	m.HandleFunc("POST /readers/invite", func(w http.ResponseWriter,
		r *http.Request) {
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" || utf8.RuneCountInString(name) > 60 {
			back(w, r)
			return
		}
		code, err := g.access.newInvite(name, false)
		if err != nil {
			fail(w, err)
			return
		}
		page(w, inviteLink(siteOf(r), code), "")
	})
	m.HandleFunc("POST /readers/uninvite", func(w http.ResponseWriter,
		r *http.Request) {
		g.access.dropInvite(r.FormValue("id"))
		back(w, r)
	})
	m.HandleFunc("POST /readers/remove", func(w http.ResponseWriter,
		r *http.Request) {
		// the owner can not shut themself out
		who, ok := g.access.reader(r.FormValue("account"))
		if ok && !who.Owner {
			err := g.access.removeReader(who.Account)
			if err != nil {
				fail(w, err)
				return
			}
		}
		back(w, r)
	})
	m.HandleFunc("POST /readers/phone", func(w http.ResponseWriter,
		r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			back(w, r)
			return
		}
		who, ok := g.access.readerOf(c.Value, false)
		if !ok {
			back(w, r)
			return
		}
		token, err := g.access.newSession(session{Phone: true,
			Account: who.Account})
		if err != nil {
			fail(w, err)
			return
		}
		page(w, "", token)
	})
	m.HandleFunc("POST /readers/unphone", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := g.access.sessionByID(r.FormValue("id"))
		if ok && s.Phone {
			if err := g.access.endSession(s.ID); err != nil {
				fail(w, err)
				return
			}
		}
		back(w, r)
	})
	g.ownMux = m
}
