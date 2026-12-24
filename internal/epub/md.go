package epub

// Bøker i Markdown: skanna og korrekturlesne bøker, med eit hovud av
// felt millom to «---», «#» for bolkane i boki, «##» for kapitli og
// «[s. N]» framfor fyrste ordet paa kvar prenta sida. Dei vert same
// slags Bok som ei EPUB, so resten av lesaren merkar ingen skilnad.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"aasen/internal/bok"
)

var (
	reSidemerke = regexp.MustCompile(`\[s\. (\d+)\]\s*`)
	reKursiv    = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
	reBerreTal  = regexp.MustCompile(`^\d+\.?$`)
)

// LesMd les éi bok i Markdown.
func LesMd(sti string) (*Bok, error) {
	raatt, err := os.ReadFile(sti)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSuffix(filepath.Base(sti), ".md")
	return tolkMd(id, string(raatt))
}

func tolkMd(id, s string) (*Bok, error) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	hovud, kropp, ok := strings.Cut(
		strings.TrimPrefix(s, "---\n"), "\n---\n")
	if !strings.HasPrefix(s, "---\n") || !ok {
		return nil, fmt.Errorf("vantar hovudet millom --- og ---")
	}
	felt := map[string]string{}
	for _, l := range strings.Split(hovud, "\n") {
		if n, v, ok := strings.Cut(l, ":"); ok {
			felt[n] = strings.Trim(strings.TrimSpace(v), `'"`)
		}
	}
	b := &Bok{Id: id, Tittel: felt["title"],
		Undertittel: felt["subtitle"], Forfattar: felt["author"],
		Aar: felt["year"], Utgjeving: felt["published"],
		Kjelde: felt["source"], Maal: felt["language"]}
	if b.Maal == "" {
		b.Maal = "no" // lesaren gjet or teksten
	}
	if b.Tittel == "" {
		return nil, fmt.Errorf("vantar «title» i hovudet")
	}
	m := mdsetjar{bok: b}
	for _, blokk := range strings.Split(kropp, "\n\n") {
		m.blokk(strings.Trim(blokk, "\n"))
	}
	m.slutt()
	if len(b.Kapittel) == 0 {
		return nil, fmt.Errorf("ingen tekst")
	}
	return b, nil
}

// mdsetjar set boki kapittel for kapittel.
type mdsetjar struct {
	bok   *Bok
	bolk  string // «I. Siss og Unn»
	ny    bool   // bolken byrjar med dette kapitlet
	k     Kapittel
	tekst strings.Builder
	side  int
}

func (m *mdsetjar) slutt() {
	m.k.Tekst = strings.TrimSpace(m.tekst.String())
	if m.k.Tekst != "" {
		if m.k.Tittel == "" {
			m.k.Tittel = stutt(rein(m.k.Tekst), 40)
		}
		m.bok.Kapittel = append(m.bok.Kapittel, m.k)
	}
	m.k = Kapittel{Bolk: m.bolk, Side: m.side}
	m.tekst.Reset()
}

func (m *mdsetjar) blokk(s string) {
	switch {
	case strings.TrimSpace(s) == "":
	case strings.HasPrefix(s, "# "):
		m.bolk, m.ny = rein(s[2:]), true
		m.slutt()
	case strings.HasPrefix(s, "## "):
		m.slutt()
		m.k.Tittel = rein(s[3:])
		if m.ny {
			m.legg(bok.Yverskrift, []bok.Bit{{T: m.bolk}}).Nivaa = 1
			m.ny = false
		}
		m.legg(bok.Yverskrift, []bok.Bit{{T: m.k.Tittel}}).Nivaa = 2
	case rein(s) == "* * *", rein(s) == "***":
		m.legg(bok.Skil, nil)
	default:
		// Liner som er haldne fraa kvarandre, er vers.
		liner := strings.Split(s, "\n")
		for i, l := range liner {
			bitar := m.line(l)
			if len(liner) > 1 {
				m.legg(bok.Vers, bitar).Fyrst = i == 0
			} else {
				m.legg(bok.Avsnitt, bitar)
			}
		}
	}
}

func (m *mdsetjar) legg(slag string, bitar []bok.Bit) *bok.Blokk {
	b := &bok.Blokk{Slag: slag, Bitar: bitar}
	m.k.Blokker = append(m.k.Blokker, b)
	return b
}

// line set éi line, med sidemerki som tome bitar.
func (m *mdsetjar) line(l string) []bok.Bit {
	// Eit kapittel byrjar paa sida det fyrste merket segjer; stend det
	// ikkje fyrst, byrja kapitlet midt paa sida fyre.
	if t := reSidemerke.FindStringSubmatchIndex(l); t != nil &&
		(m.k.Side == 0 || m.tekst.Len() == 0 && t[0] == 0) {
		m.k.Side, _ = strconv.Atoi(l[t[2]:t[3]])
	}
	t := reSidemerke.ReplaceAllString(l, "")
	t = reKursiv.ReplaceAllString(t, "$1")
	m.tekst.WriteString(rein(t) + "\n")
	var ut []bok.Bit
	l = rein(l)
	slutt := 0
	for _, k := range reKursiv.FindAllStringSubmatchIndex(l, -1) {
		ut = m.sider(ut, l[slutt:k[0]], false)
		ut = m.sider(ut, l[k[2]:k[3]], true)
		slutt = k[1]
	}
	return bok.Reins(m.sider(ut, l[slutt:], false))
}

// sider legg til teksten, med ein tom bit der kvar prenta sida byrjar.
func (m *mdsetjar) sider(ut []bok.Bit, s string,
	kursiv bool) []bok.Bit {
	slutt := 0
	for _, t := range reSidemerke.FindAllStringSubmatchIndex(s, -1) {
		m.side, _ = strconv.Atoi(s[t[2]:t[3]])
		m.bok.Sider = m.side
		ut = append(ut, bok.Bit{T: s[slutt:t[0]], Kursiv: kursiv},
			bok.Bit{Side: m.side})
		slutt = t[1]
	}
	return append(ut, bok.Bit{T: s[slutt:], Kursiv: kursiv})
}

// Namn er kapitteltittelen slik han kann standa aaleine: «Kapittel 4»
// naar boki berre hev tal paa kapitli. Eit nake tal kunde vera kva som
// helst.
func (k Kapittel) Namn() string {
	if k.BerreTal() {
		return "Kapittel " + strings.TrimSuffix(k.Tittel, ".")
	}
	return k.Tittel
}

// BerreTal segjer um kapitlet heiter eit tal og ikkje noko meir.
func (k Kapittel) BerreTal() bool {
	return reBerreTal.MatchString(k.Tittel)
}
