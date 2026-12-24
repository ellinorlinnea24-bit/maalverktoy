package main

// Who may read: the readers, the invites and the sessions, one small
// JSON file each. They are read anew on every request, so what the
// command line writes (-invite-owner) counts at once, and a reader who
// is removed is out at once.
//
//	access/readers/<account>.json    account: the random id it has at
//	                                 Gehør and Nøklar both
//	access/invites/<hash>.json       a link not used yet
//	access/sessions/<hash>.json      a browser, or a phone's token
//	                                 (not Nøklar's: see noklar.go)
//
// Nøklar has invites of its own; those here are for -accounts.
//
// Invites and tokens are kept only as their SHA-256.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	inviteLife  = 7 * 24 * time.Hour
	sessionLife = 90 * 24 * time.Hour
)

// accountRE is what an account id from Gehør looks like. It becomes a
// file name, so nothing else is let through.
var accountRE = regexp.MustCompile(`^[A-Za-z0-9_-]{16,200}$`)

// hashRE is the id of an invite or a session: its hash.
var hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

var errNoInvite = errors.New("no such invite")

type reader struct {
	Account string    `json:"account"`
	Name    string    `json:"name"`
	Owner   bool      `json:"owner,omitempty"`
	Made    time.Time `json:"made"`
}

type invite struct {
	ID      string    `json:"-"`
	Name    string    `json:"name"`
	Owner   bool      `json:"owner,omitempty"`
	Expires time.Time `json:"expires"`
}

// session is a signed-in browser, or a phone: a token that never
// expires and opens /api/v1 only.
type session struct {
	ID      string    `json:"-"`
	Account string    `json:"account"`
	Phone   bool      `json:"phone,omitempty"`
	Name    string    `json:"name,omitempty"`
	Made    time.Time `json:"made"`
	Expires time.Time `json:"expires"`
}

type access struct {
	mu  sync.Mutex // held while an invite is spent, a reader removed
	dir string
	now func() time.Time
}

func openAccess(dir string) (*access, error) {
	for _, d := range []string{"readers", "invites", "sessions"} {
		err := os.MkdirAll(filepath.Join(dir, d), 0o700)
		if err != nil {
			return nil, err
		}
	}
	return &access{dir: dir, now: time.Now}, nil
}

func (a *access) file(kind, id string) string {
	return filepath.Join(a.dir, kind, id+".json")
}

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no randomness, no secrets
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashOf(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// writePrivate writes v whole or not at all, for this user's eyes only.
func writePrivate(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already when all went well
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// load reads a file into v. An error that is os.ErrNotExist says the
// file is not there; any other, that it could not be read just now.
func load(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func readInto(path string, v any) bool { return load(path, v) == nil }

// ids are the names of the files of one kind.
func (a *access) ids(kind string) []string {
	files, _ := filepath.Glob(a.file(kind, "*"))
	var out []string
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		out = append(out, id)
	}
	return out
}

// --- readers ---

func (a *access) reader(account string) (reader, bool) {
	r, err := a.loadReader(account)
	return r, err == nil
}

// loadReader fails with os.ErrNotExist for one who is not a reader.
func (a *access) loadReader(account string) (reader, error) {
	var r reader
	if !accountRE.MatchString(account) {
		return r, os.ErrNotExist
	}
	path := a.file("readers", account)
	err := load(path, &r)
	if err == nil && r.Account != account {
		err = fmt.Errorf("%s: another's account in it", path)
	}
	return r, err
}

func (a *access) readers() []reader {
	var out []reader
	for _, id := range a.ids("readers") {
		if r, ok := a.reader(id); ok {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Made.Before(out[j].Made)
	})
	return out
}

// admit makes the account a reader, unless it is one already.
func (a *access) admit(account, name string) (reader, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, err := a.loadReader(account)
	if !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	r = reader{Account: account, Name: name, Made: a.now()}
	return r, writePrivate(a.file("readers", account), r)
}

// removeReader shuts a reader out and ends every session of theirs.
// The cards stay, in case they are invited again.
func (a *access) removeReader(account string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.reader(account); !ok {
		return os.ErrNotExist
	}
	if err := os.Remove(a.file("readers", account)); err != nil {
		return err
	}
	var failed error
	for _, s := range a.sessions() {
		if s.Account == account {
			failed = errors.Join(failed, a.endSession(s.ID))
		}
	}
	return failed
}

// --- invites ---

func (a *access) newInvite(name string, owner bool) (string, error) {
	code := newToken()
	return code, writePrivate(a.file("invites", hashOf(code)), invite{
		Name: name, Owner: owner, Expires: a.now().Add(inviteLife)})
}

func (a *access) inviteByID(id string) (invite, bool) {
	inv := invite{ID: id}
	if !hashRE.MatchString(id) ||
		!readInto(a.file("invites", id), &inv) {
		return inv, false
	}
	return inv, a.now().Before(inv.Expires)
}

func (a *access) invites() []invite {
	var out []invite
	for _, id := range a.ids("invites") {
		if inv, ok := a.inviteByID(id); ok {
			out = append(out, inv)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Expires.Before(out[j].Expires)
	})
	return out
}

func (a *access) dropInvite(id string) {
	if hashRE.MatchString(id) {
		os.Remove(a.file("invites", id))
	}
}

// redeem spends the invite and lets the account in. An account already
// in keeps the invite unspent, unless the invite makes it the owner.
func (a *access) redeem(code, account string) (reader, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	inv, ok := a.inviteByID(hashOf(code))
	r, known := a.reader(account)
	if known && (!ok || !inv.Owner || r.Owner) {
		return r, nil
	}
	if !ok || !accountRE.MatchString(account) {
		return reader{}, errNoInvite
	}
	r = reader{Account: account, Name: inv.Name, Owner: inv.Owner,
		Made: a.now()}
	// spent first: if the rest fails, the link is lost, never reused
	if err := os.Remove(a.file("invites", inv.ID)); err != nil {
		return reader{}, err
	}
	return r, writePrivate(a.file("readers", account), r)
}

// --- sessions ---

func (a *access) newSession(s session) (string, error) {
	token := newToken()
	s.Made = a.now()
	if !s.Phone && s.Expires.IsZero() {
		s.Expires = s.Made.Add(sessionLife)
	}
	path := a.file("sessions", hashOf(token))
	return token, writePrivate(path, s)
}

func (a *access) sessionByID(id string) (session, bool) {
	s, err := a.loadSession(id)
	return s, err == nil && (s.Phone || a.now().Before(s.Expires))
}

// loadSession fails with os.ErrNotExist when there is no such session.
// It does not look at whether the session has expired.
func (a *access) loadSession(id string) (session, error) {
	s := session{ID: id}
	if !hashRE.MatchString(id) {
		return s, os.ErrNotExist
	}
	return s, load(a.file("sessions", id), &s)
}

func (a *access) sessions() []session {
	var out []session
	for _, id := range a.ids("sessions") {
		if s, ok := a.sessionByID(id); ok {
			out = append(out, s)
		}
	}
	return out
}

// endSession ends a session; one that is not there has ended already.
func (a *access) endSession(id string) error {
	if !hashRE.MatchString(id) {
		return nil
	}
	err := os.Remove(a.file("sessions", id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// readerOf is the reader a browser's cookie belongs to. For a phone's
// token there is readerOfPhone, in noklar.go.
func (a *access) readerOf(token string) (reader, bool) {
	if token == "" {
		return reader{}, false
	}
	s, ok := a.sessionByID(hashOf(token))
	if !ok || s.Phone {
		return reader{}, false
	}
	return a.reader(s.Account)
}

// tidy drops what has lapsed.
func (a *access) tidy() {
	for _, id := range a.ids("invites") {
		if _, ok := a.inviteByID(id); !ok {
			a.dropInvite(id)
		}
	}
	for _, id := range a.ids("sessions") {
		if _, ok := a.sessionByID(id); !ok {
			a.endSession(id)
		}
	}
}
