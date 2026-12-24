//go:build ignore

// Tel upp ei tavla or trebankane i Universal Dependencies, eller prøver
// henne paa ein trebank ho ikkje hev set:
//
//	go run internal/tagger/train.go nn no_nynorsk-ud-train.conllu
//	go run internal/tagger/train.go -test nn no_nynorsk-ud-test.conllu
package main

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"aasen/internal/tagger"
)

// Slaget kvar UD-klassa svarar til.
var ud = map[string]int{"NOUN": tagger.Namnord,
	"PROPN": tagger.Eigennamn, "VERB": tagger.Notid,
	"AUX": tagger.Hjelpeverb, "ADJ": tagger.Kjenneord,
	"ADV": tagger.Biord, "PRON": tagger.Pronomen,
	"ADP": tagger.Preposisjon, "CCONJ": tagger.Sideordnande,
	"SCONJ": tagger.Underordnande, "DET": tagger.Determinativ,
	"NUM": tagger.Talord, "INTJ": tagger.Interjeksjon,
	"PART":  tagger.Biord, // «ikkje»
	"PUNCT": tagger.Teikn, "SYM": tagger.Teikn, "X": tagger.Teikn}

type ord struct {
	form string
	slag int
}

// slaget les UD-klassa og, for verb, kva form det er.
func slaget(form, klassa, trekk string) int {
	k, ok := ud[klassa]
	if !ok {
		log.Fatalf("ukjend klassa %q", klassa)
	}
	switch {
	case klassa == "PART" && (form == "å" || form == "at"):
		return tagger.Infinitivmerke
	case klassa == "VERB" && strings.Contains(trekk, "VerbForm=Inf"):
		return tagger.Nemneform
	case klassa == "VERB" && strings.Contains(trekk, "VerbForm=Part"):
		return tagger.Partisipp
	}
	return k
}

func les(fil string) (ut [][]ord) {
	raatt, err := os.ReadFile(fil)
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range strings.Split(string(raatt), "\n\n") {
		var setning []ord
		for _, l := range strings.Split(s, "\n") {
			f := strings.Split(l, "\t")
			if len(f) < 6 ||
				strings.Trim(f[0], "0123456789") != "" {
				continue
			}
			setning = append(setning, ord{f[1],
				slaget(strings.ToLower(f[1]), f[3], f[5])})
		}
		if len(setning) > 0 {
			ut = append(ut, setning)
		}
	}
	return ut
}

const n = len(tagger.Klassor)

type tal [n + 1]int

func (t tal) sum() (s int) {
	for _, x := range t {
		s += x
	}
	return s
}

func (t tal) String() string {
	s := strings.Trim(fmt.Sprint([n + 1]int(t)), "[]")
	for strings.HasSuffix(s, " 0") {
		s = strings.TrimSuffix(s, " 0")
	}
	return s
}

func legg(m map[string]*tal, k string, slag int) {
	if m[k] == nil {
		m[k] = &tal{}
	}
	m[k][slag]++
}

func tel(maal string, filer []string) {
	former, halar := map[string]*tal{}, map[string]*tal{}
	var steg [n + 1]tal
	for _, fil := range filer {
		for _, s := range les(fil) {
			fyrr := n
			for _, o := range s {
				form := strings.ToLower(o.form)
				legg(former, form, o.slag)
				r := []rune(form)
				for i := 1; i <= 4 && i <= len(r); i++ {
					hale := string(r[len(r)-i:])
					legg(halar, hale, o.slag)
				}
				steg[fyrr][o.slag]++
				fyrr = o.slag
			}
			steg[fyrr][n]++
		}
	}
	var ut bytes.Buffer
	for i, t := range steg {
		fmt.Fprintln(&ut, "t", i, t)
	}
	skriv := func(slag string, m map[string]*tal, minst int) {
		var k []string
		for o, t := range m {
			if t.sum() >= minst &&
				!strings.ContainsAny(o, " \u00a0") {
				k = append(k, o)
			}
		}
		sort.Strings(k)
		for _, o := range k {
			fmt.Fprintln(&ut, slag, o, *m[o])
		}
	}
	skriv("s", halar, 5)
	skriv("w", former, 2)
	var pakka bytes.Buffer
	z, _ := gzip.NewWriterLevel(&pakka, gzip.BestCompression)
	z.Write(ut.Bytes())
	z.Close()
	fil := "internal/tagger/tables/" + maal + ".gz"
	if err := os.WriteFile(fil, pakka.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(fil, len(former), "former,", pakka.Len()/1024, "kB")
}

func prov(maal string, filer []string) {
	t := tagger.For(maal)
	var alle, vanleg, lese, ukjende, ukjendeRett int
	var tvi, tviVanleg, tviLese int
	for _, fil := range filer {
		for _, s := range les(fil) {
			var setning []string
			for _, o := range s {
				setning = append(setning, o.form)
			}
			for i, o := range s {
				if o.slag == tagger.Teikn {
					continue
				}
				vil := tagger.Klassor[o.slag]
				v, l := t.Vanleg(o.form), t.Les(setning, i, nil)
				rettL := len(l) > 0 && l[0] == vil
				if len(v) == 0 {
					ukjende++
					if rettL {
						ukjendeRett++
					}
					continue
				}
				alle++
				rettV := v[0] == vil
				if rettV {
					vanleg++
				}
				if rettL {
					lese++
				}
				if len(v) > 1 {
					tvi++
					if rettV {
						tviVanleg++
					}
					if rettL {
						tviLese++
					}
				}
			}
		}
	}
	p := func(a, b int) string {
		return fmt.Sprintf("%.1f%%", 100*float64(a)/float64(b))
	}
	fmt.Println(maal, "kjende ord", alle, "vanlegast", p(vanleg, alle),
		"i setningi", p(lese, alle), "| tvitydige", tvi,
		p(tviVanleg, tvi), p(tviLese, tvi),
		"| ukjende", ukjende, p(ukjendeRett, ukjende),
		"| i alt", p(lese+ukjendeRett, alle+ukjende))
}

func main() {
	proving := flag.Bool("test", false, "prøv tavla, tel ikkje")
	flag.Parse()
	if flag.NArg() < 2 {
		log.Fatal("bruk: train.go [-test] maal trebank …")
	}
	if *proving {
		prov(flag.Arg(0), flag.Args()[1:])
		return
	}
	tel(flag.Arg(0), flag.Args()[1:])
}
