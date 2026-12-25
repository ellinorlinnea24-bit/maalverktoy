package tei

// Ordforklaringane til stykki. Dei stend ikkje i TEI-en fraa DraCor;
// cmd/ibsennotes legg deim i mappa notes attmed stykki, og kvar veit kor
// mange bokstavar det er i stykket fyre merket hennar.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// Note er ei ordforklaring.
type Note struct {
	At   int    `json:"at"`   // so mange bokstavar stend fyre merket
	Last string `json:"last"` // dei siste av deim, til kontroll
	Runs []Run  `json:"runs"`

	Mark string `json:"-"` // nummeret i akti
	Id   string `json:"-"` // blokki i den sams modellen
}

// Run er eit stykke av forklaringi med same merking.
type Run struct {
	Text   string `json:"t"`
	Italic bool   `json:"em,omitempty"`
	Bold   bool   `json:"b,omitempty"`
}

// NotesFile er fila med ordforklaringane til stykket i fila play.
func NotesFile(play string) string {
	dir, name := filepath.Split(play)
	return filepath.Join(dir, "notes",
		strings.TrimSuffix(name, ".xml")+".json")
}

func (s *Stykke) readNotes(play string) error {
	data, err := os.ReadFile(NotesFile(play))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var notes []*Note
	if err := json.Unmarshal(data, &notes); err != nil {
		return fmt.Errorf("ordforklaringane: %w", err)
	}
	s.SetNotes(notes)
	return nil
}

// Letters er bokstavane og siffri i s.
func Letters(s string) []rune {
	var out []rune
	for _, r := range s {
		if IsLetter(r) {
			out = append(out, r)
		}
	}
	return out
}

// IsLetter: berre desse vert talde, so mellomrom og teikn kann skilja
// millom tvo utgaavor av same teksti.
func IsLetter(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Letters er bokstavane i stykket, i rekkjefylgja dei stend i.
func (s *Stykke) Letters() (out []rune) {
	for _, a := range s.Akter {
		out = append(out, Letters(a.Tittel)...)
		for _, b := range a.Blokker {
			out = append(out, Letters(b.Tittel+b.Talar)...)
			for _, p := range b.Avsnitt {
				for _, bit := range p.Bitar {
					out = append(out, Letters(bit.Tekst)...)
				}
			}
		}
	}
	return out
}

// SetNotes set merki inn i teksti og gjev talet paa deim. notes er
// sorterte etter At. Høver ikkje bokstavane fyre merket, er stykket eit
// anna enn det noti vart laga til, og ho fell burt. Eit merke paa namnet
// aat den som talar, stend fremst i replikken.
func (s *Stykke) SetNotes(notes []*Note) (placed int) {
	w := noteWalk{notes: notes}
	for i := range s.Akter {
		a := &s.Akter[i]
		w.act = a
		w.text(a.Tittel)
		for j := range a.Blokker {
			b := &a.Blokker[j]
			w.text(b.Tittel + b.Talar)
			for k := range b.Avsnitt {
				b.Avsnitt[k].Bitar = w.bits(b.Avsnitt[k].Bitar)
			}
		}
		placed += len(a.Notes)
	}
	return placed
}

type noteWalk struct {
	notes []*Note // dei som stend att
	act   *Akt
	at    int
	last  []rune
	wait  []*Note // venta paa det næste avsnittet
}

const lastLetters = 8

// Last er dei siste bokstavane i text, slik dei stend i Note.Last.
func Last(text []rune) string {
	return string(text[max(0, len(text)-lastLetters):])
}

// letter tel éin bokstav, og gjev notone som skal standa etter han.
func (w *noteWalk) letter(r rune) (here []*Note) {
	w.at++
	w.last = append(w.last, r)
	if len(w.last) > 4*lastLetters {
		w.last = append([]rune{}, w.last[len(w.last)-lastLetters:]...)
	}
	for len(w.notes) > 0 && w.notes[0].At <= w.at {
		n := w.notes[0]
		if n.At == w.at && n.Last == Last(w.last) {
			here = append(here, n)
		}
		w.notes = w.notes[1:]
	}
	return here
}

func (w *noteWalk) text(s string) {
	for _, r := range Letters(s) {
		w.wait = append(w.wait, w.letter(r)...)
	}
}

// bits er bitane i eit avsnitt med merki sette inn.
func (w *noteWalk) bits(in []Bit) (out []Bit) {
	mark := func(b Bit, notes []*Note) {
		for _, n := range notes {
			w.act.Notes = append(w.act.Notes, n)
			n.Mark = strconv.Itoa(len(w.act.Notes))
			b.Tekst, b.Note = "", n
			out = append(out, b)
		}
	}
	for _, b := range in {
		mark(b, w.wait)
		w.wait = nil
		from := 0
		for i, r := range b.Tekst {
			if !IsLetter(r) {
				continue
			}
			here := w.letter(r)
			if len(here) == 0 {
				continue
			}
			end := i + len(string(r))
			part := b
			part.Tekst = b.Tekst[from:end]
			out = append(out, part)
			mark(b, here)
			from = end
		}
		if b.Tekst = b.Tekst[from:]; b.Tekst != "" {
			out = append(out, b)
		}
	}
	return out
}
