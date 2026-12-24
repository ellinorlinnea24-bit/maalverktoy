package main

// Phones that signed in through Nøklar, the house's own sign-in. Their
// tokens look like the library's own, so readerOfPhone looks for a file
// in access/sessions first, and asks Nøklar only when there is none.
//
// Nøklar says whose the token is. What they may do here is still for
// access/readers to say, and the account ids are the same in both, so
// the cards and the log stay where they are.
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
	"os"
	"regexp"
	"sync"
	"time"
)

const (
	// the host is never looked up: the client knows only the socket
	noklarCheck = "http://noklar/noklar/check?service=bibliotek"
	noklarWait  = 3 * time.Second
	// noklarRemember is how long a phone ended at Nøklar may still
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
	known  map[string]noklarAccount // by the token's hash
}

// noklarAccount is who Nøklar says a token belongs to.
type noklarAccount struct {
	Account string    `json:"account"`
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

// check gives the account a token belongs to: errSignedOut or
// errNotReader when Nøklar says no, errNoklar when it says nothing of
// use. Only a yes is remembered, and counted from before it was asked.
func (n *noklar) check(ctx context.Context,
	token string) (noklarAccount, error) {
	id, asked := hashOf(token), n.now()
	n.mu.Lock()
	who, ok := n.known[id]
	n.mu.Unlock()
	if ok && asked.Before(who.until) {
		return who, nil
	}
	who, err := n.ask(ctx, token)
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
	token string) (noklarAccount, error) {
	var who noklarAccount
	r, err := http.NewRequestWithContext(ctx, http.MethodGet,
		noklarCheck, nil)
	if err != nil {
		return who, err
	}
	r.Header.Set("Authorization", "Bearer "+token)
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
	err = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&who)
	if err == nil && !accountRE.MatchString(who.Account) {
		err = errors.New("no account in it")
	}
	if err != nil {
		return who, fmt.Errorf("%w: %w", errNoklar, err)
	}
	return who, nil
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
	if g.noklar == nil {
		return reader{}, errSignedOut
	}
	a, err := g.noklar.check(ctx, token)
	if err != nil {
		return reader{}, err
	}
	// someone who joined two accounts may be known by the old one
	for _, id := range append([]string{a.Account}, a.Former...) {
		who, err := g.access.loadReader(id)
		if !errors.Is(err, os.ErrNotExist) {
			return who, err
		}
	}
	return reader{}, errNotReader
}

// refusePhone tells a phone why. It signs itself out on a 401, so that
// is only for a token that is no good; trouble here is never one.
func refusePhone(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errSignedOut):
		turnAway(w, r)
	case errors.Is(err, errNotReader):
		http.Error(w, "not a reader", http.StatusForbidden)
	case errors.Is(err, errNoklar):
		if r.Context().Err() == nil { // else the phone hung up
			log.Printf("phone: %v", err)
		}
		http.Error(w, "the sign-in does not answer",
			http.StatusBadGateway)
	default:
		log.Printf("phone: %v", err)
		http.Error(w, "could not read who you are",
			http.StatusInternalServerError)
	}
}
