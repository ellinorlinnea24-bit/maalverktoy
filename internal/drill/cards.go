// Package drill is vendored from gehoer/internal/drill (commit
// c2e77f9, ~/gehoer, owned by other sessions; never changed from
// here).
//
// Only the parts that are not about music are kept: the FSRS card
// store, keyed by a plain string id, and the Progress (stars, XP, day
// streak with repair, daily goal). The saved-file helpers of
// gehoer/internal/files are replaced with plain os calls, and the
// paths are given by the caller. FSRS itself is the vendored copy of
// go-fsrs v4 in internal/fsrs, as v4 asks for Go 1.26 and heim has
// 1.24.
//
// Identifiers and comments stay in English, as in gehoer.
package drill

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	fsrs "aasen/internal/fsrs"
)

// Rating is the FSRS grade of one answer.
type Rating = fsrs.Rating

// The grades, as gehoer gives them: wrong is Again, right but slow is
// Hard, right is Good.
const (
	Again = fsrs.Again
	Hard  = fsrs.Hard
	Good  = fsrs.Good
)

// CardStore is every card met, with when each is due again (FSRS).
type CardStore struct {
	Cards map[string]fsrs.Card `json:"cards"`

	scheduler *fsrs.FSRS
	cardsPath string
	logPath   string
}

// LoadCards reads the cards from dir/kort.json; the answer log is
// dir/svar.jsonl. A file that is not there is an empty store. FSRS-6
// with its default 90 % wanted retention.
func LoadCards(dir string) *CardStore {
	c := &CardStore{
		Cards:     map[string]fsrs.Card{},
		scheduler: fsrs.NewFSRS(fsrs.DefaultParam()),
		cardsPath: filepath.Join(dir, "kort.json"),
		logPath:   filepath.Join(dir, "svar.jsonl"),
	}
	data, err := os.ReadFile(c.cardsPath)
	if err == nil {
		if err := json.Unmarshal(data, c); err != nil {
			log.Printf("drill: %s does not parse: %v",
				c.cardsPath, err)
			backUpDamaged(c.cardsPath, data)
		}
		if c.Cards == nil {
			c.Cards = map[string]fsrs.Card{}
		}
	}
	return c
}

// Save writes the cards.
func (c *CardStore) Save() {
	data, err := json.MarshalIndent(c, "", "  ")
	if err == nil {
		err = writeFile(c.cardsPath, data)
	}
	if err != nil {
		log.Printf("drill: saving %s: %v", c.cardsPath, err)
	}
}

// IntroduceID adds the card with this id, due at once, if it is new.
func (c *CardStore) IntroduceID(id string) {
	if _, ok := c.Cards[id]; ok {
		return
	}
	c.Cards[id] = fsrs.NewCard(Now())
	c.Save()
}

// Remove drops a card.
func (c *CardStore) Remove(id string) {
	if _, ok := c.Cards[id]; !ok {
		return
	}
	delete(c.Cards, id)
	c.Save()
}

// Review grades a card and returns when it is due again.
func (c *CardStore) Review(id string, rating Rating) time.Time {
	now := Now()
	info, err := c.scheduler.Next(c.Cards[id], now, rating)
	if err != nil {
		return now
	}
	c.Cards[id] = info.Card
	c.Save()
	return info.Card.Due
}

// NextDue returns the card that has been due the longest, among those
// usable says yes to.
func (c *CardStore) NextDue(now time.Time,
	usable func(string) bool) (string, bool) {
	best := ""
	for id, card := range c.Cards {
		if card.Due.After(now) || !usable(id) {
			continue
		}
		b := c.Cards[best].Due
		if best == "" || card.Due.Before(b) ||
			(card.Due.Equal(b) && id < best) {
			best = id
		}
	}
	return best, best != ""
}

// DueCount counts the usable cards that are due.
func (c *CardStore) DueCount(now time.Time,
	usable func(string) bool) int {
	n := 0
	for id, card := range c.Cards {
		if usable(id) && !card.Due.After(now) {
			n++
		}
	}
	return n
}

// Soonest returns the earliest due time of the usable cards.
func (c *CardStore) Soonest(
	usable func(string) bool) (time.Time, bool) {
	var soonest time.Time
	for id, card := range c.Cards {
		if !usable(id) {
			continue
		}
		if soonest.IsZero() || card.Due.Before(soonest) {
			soonest = card.Due
		}
	}
	return soonest, !soonest.IsZero()
}

// Log adds one record to the answer log, the raw review log
// (oversyn §4.5).
func (c *CardStore) Log(record any) { appendLine(c.logPath, record) }

// appendLine adds one JSON line to a log file.
func appendLine(path string, record any) {
	data, err := json.Marshal(record)
	if err != nil {
		log.Printf("drill: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("drill: %v", err)
		return
	}
	f, err := os.OpenFile(path,
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("drill: adding to %s: %v", path, err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		log.Printf("drill: adding to %s: %v", path, err)
	}
}

// writeFile writes through a temporary file, so a crash never leaves
// half a file.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// backUpDamaged keeps a saved file that does not parse as
// path+".bak", so the data is still there when the file is later
// written anew. A .bak already there is kept: it may be the older,
// better one.
func backUpDamaged(path string, data []byte) {
	bak := path + ".bak"
	if _, err := os.Stat(bak); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err := os.WriteFile(bak, data, 0o644); err != nil {
		log.Printf("drill: keeping %s: %v", bak, err)
	}
}

// InWords says how long it is until t, in Nynorsk.
func InWords(t time.Time) string {
	d := t.Sub(Now())
	switch {
	case d < 90*time.Second:
		return "om 1 minutt"
	case d < 90*time.Minute:
		return fmtInt("om %d minutt", int(d.Minutes()+0.5))
	case d < 36*time.Hour:
		if h := int(d.Hours() + 0.5); h > 1 {
			return fmtInt("om %d timar", h)
		}
		return "om 1 time"
	default:
		return fmtInt("om %d dagar", int(d.Hours()/24+0.5))
	}
}
