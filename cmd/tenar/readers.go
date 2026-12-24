package main

// The readers page, for the owner only: who may read, the links not used
// yet, and the phones. With Nøklar, who may read is chosen on its own
// page, and this one only shows them. A new link or token is shown once,
// right after it is made; only its hash is kept.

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
	Tilgang string // Nøklar's page for who may read, if it has one
	Readers []reader
	Invites []invite
	Phones  []session
	Link    string // just made
	Token   string // just made
}

// inviteLink keeps the code behind the #, which browsers never send:
// it stays out of logs and link previews.
func inviteLink(site, code string) string {
	return site + base(grunnSti).veg("/login") + "#" + code
}

func siteOf(r *http.Request) string {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func (g *gate) ownerRoutes() {
	m := http.NewServeMux()
	page := func(w http.ResponseWriter, r *http.Request,
		link, token string) {
		p := readersPage{Readers: g.access.readers(),
			Invites: g.access.invites(), Link: link, Token: token}
		if g.own.here(r) {
			p.Tilgang = g.own.Noklar + "/access"
		} else if g.noklar != nil {
			p.Tilgang = noklarPath + "/access"
		}
		for _, s := range g.access.sessions() {
			if s.Phone {
				p.Phones = append(p.Phones, s)
			}
		}
		g.show(w, r, "readers.html", p)
	}
	back := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, g.base(r).veg("/readers"), http.StatusSeeOther)
	}
	fail := func(w http.ResponseWriter, err error) {
		log.Printf("readers: %v", err)
		http.Error(w, "could not save",
			http.StatusInternalServerError)
	}
	m.HandleFunc("GET /readers", func(w http.ResponseWriter,
		r *http.Request) {
		page(w, r, "", "")
	})
	m.HandleFunc("POST /readers/phone", func(w http.ResponseWriter,
		r *http.Request) {
		who, err := g.whoIs(r)
		if err != nil {
			g.refuse(w, r, err)
			return
		}
		token, err := g.access.newSession(session{Phone: true,
			Account: who.Account})
		if err != nil {
			fail(w, err)
			return
		}
		page(w, r, "", token)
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
	if g.noklar != nil {
		return
	}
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
		page(w, r, inviteLink(siteOf(r), code), "")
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
}
