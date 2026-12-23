package drill

import (
	"bytes"
	"encoding/json"
	"flag"
	"math/rand"
	"os"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write vectors/log.json anew")

// A step is one event and what the log says after it.
type step struct {
	Event json.RawMessage `json:"event"`
	Card  *vectorCard     `json:"state,omitempty"`
	Progress
}

type vectorCard struct {
	Due        time.Time `json:"due"`
	Stability  float64   `json:"stability"`
	Difficulty float64   `json:"difficulty"`
	Reps       uint64    `json:"reps"`
	Lapses     uint64    `json:"lapses"`
	State      int       `json:"state"` // 0 new 1 learning 2 review 3 re
}

type vector struct {
	Name  string `json:"name"`
	Steps []step `json:"steps"`
}

func run(name string, events []Event) vector {
	s, v := NewState(), vector{Name: name}
	for i, e := range events {
		e.Dev, e.Seq = "phone", i+1
		line, err := json.Marshal(e)
		if err != nil {
			panic(err)
		}
		if e, err = ParseEvent(line); err != nil {
			panic(err)
		}
		s.Apply(e)
		st := step{Event: line, Progress: s.Progress}
		if c, ok := s.Cards[e.Card]; ok {
			st.Card = &vectorCard{c.Due.UTC(), c.Stability,
				c.Difficulty, c.Reps, c.Lapses, int(c.State)}
		}
		v.Steps = append(v.Steps, st)
	}
	return v
}

// The vectors in the repo are what the code does. They are for the
// other reader, and tell here when a change moves someone's cards.
func TestVectors(t *testing.T) {
	const ku = "word:x:ku"
	after := func(gaps ...time.Duration) (ut []Event) {
		at := start
		for _, g := range gaps {
			at = at.Add(g)
			ut = append(ut, answer(ku, "ku", at))
		}
		return ut
	}
	const day = 24 * time.Hour
	add := []Event{card(ku, "ku")}
	all := []vector{run("always right", append(add, after(time.Minute,
		10*time.Minute, 3*day, 11*day, 40*day, 120*day)...))}

	r := rand.New(rand.NewSource(1))
	mixed, at := add, start
	for range 40 {
		at = at.Add(time.Duration(r.Intn(5*24*60)) * time.Minute)
		e := answer(ku, []string{"ku", " ku ", "hest"}[r.Intn(3)], at)
		e.Ms = []int{800, 10000, 10001, 25000}[r.Intn(4)]
		mixed = append(mixed, e)
	}
	all = append(all, run("mixed", mixed))

	// two missed days, and then enough to make them good
	repair := append(add, after(day, day, day)...)
	at = repair[len(repair)-1].T.Add(3 * day)
	for i := range 60 {
		repair = append(repair, answer(ku, "ku",
			at.Add(time.Duration(i)*time.Second)))
	}
	all = append(all, run("streak repaired", repair))

	west := answer(ku, "ku", time.Date(2026, 3, 2, 1, 0, 0, 0,
		time.FixedZone("", 3600)))
	home := answer(ku, "ku", time.Date(2026, 3, 1, 20, 0, 0, 0,
		time.FixedZone("", -5*3600)))
	gone := answer(ku, "hest", home.T.Add(time.Hour))
	gone.Right = true
	all = append(all, run("flying west; a card that is gone",
		append(add, west, home, Event{T: home.T, Type: CardRemove,
			Card: ku}, gone)))

	data, err := json.MarshalIndent(all, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	const path = "../../vectors/log.json"
	if *update {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(old, data) {
		t.Error("the state after a log is not what vectors/log.json " +
			"says; -update if it was meant to change")
	}
}
