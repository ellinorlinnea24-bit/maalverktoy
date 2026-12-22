package main

// EPUB-bøkene: kvar .epub i -epub-mappa vert ei bok i biblioteket, med
// eit kapittel per side. Bøkene er lesaren sine eigne og ligg utanfor
// git (bøker/epub/ er i .gitignore); ingenting av teksten skal til
// GitHub.

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"aasen/internal/epub"
)

// lesEpub les bøkene i mappa inn i biblioteket.
func (b *Bibliotek) lesEpub(mappe string) {
	bøker, feil := epub.LesMappe(mappe)
	for _, f := range feil {
		log.Printf("EPUB: %v", f)
	}
	b.bøker = bøker
	b.bok = map[string]*epub.Bok{}
	for _, bk := range bøker {
		b.bok[bk.Id] = bk
	}
	log.Printf("%d EPUB-bøker frå %s", len(bøker), mappe)
}

// maalAv gjev «nn» eller «nb» for boki. Mange EPUB-ar seier berre
// «no» um maalet; teksten seier meir.
func maalAv(bk *epub.Bok) string {
	switch bk.Maal {
	case "nn", "nn-no", "no-nn":
		return "nn"
	case "nb", "nb-no", "no-nb":
		return "nb"
	}
	var t strings.Builder
	for _, k := range bk.Kapittel {
		if t.Len() > 200000 {
			break
		}
		t.WriteString(k.Tekst + "\n")
	}
	if epub.GjetMaal(t.String(), "nb", "nn") == "nn" {
		return "nn"
	}
	return "nb"
}

// namnFram snur «Ibsen, Henrik» til «Henrik Ibsen».
func namnFram(s string) string {
	if i := strings.Index(s, ", "); i > 0 && !strings.Contains(s[i+2:],
		",") {
		return s[i+2:] + " " + s[:i]
	}
	return s
}

// bokgruppe er bøkene til éin forfattar paa framsida.
type bokgruppe struct {
	Forfattar string
	Bøker     []*epub.Bok
}

func (b *Bibliotek) bokgrupper() []bokgruppe {
	var ut []bokgruppe
	for _, bk := range b.bøker {
		namn := namnFram(bk.Forfattar)
		if n := len(ut); n > 0 && ut[n-1].Forfattar == namn {
			ut[n-1].Bøker = append(ut[n-1].Bøker, bk)
			continue
		}
		ut = append(ut, bokgruppe{Forfattar: namn,
			Bøker: []*epub.Bok{bk}})
	}
	return ut
}

type bokside struct {
	B         *epub.Bok
	Forfattar string
	Maal      string
}

type kapittelside struct {
	B         *epub.Bok
	Forfattar string
	Maal      string
	K         epub.Kapittel
	Nr        int // fraa 1
	Førre     int // 0: ingen
	Neste     int
	// Berre for tvimaalte kapittel: visingi, vali, og kvar i Bitar
	// fyrste paret stend (veljaren kjem rett fyre det).
	Vising    string
	Val       []visval
	FyrstePar int
}

func (b *Bibliotek) epubruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /bok/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		bk, ok := b.bok[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		vis(w, "bok.html", bokside{B: bk,
			Forfattar: namnFram(bk.Forfattar), Maal: maalAv(bk)})
	})
	mux.HandleFunc("GET /bok/{id}/{nr}", func(w http.ResponseWriter,
		r *http.Request) {
		bk, ok := b.bok[r.PathValue("id")]
		n, err := strconv.Atoi(r.PathValue("nr"))
		if !ok || err != nil || n < 1 || n > len(bk.Kapittel) {
			http.NotFound(w, r)
			return
		}
		side := kapittelside{B: bk, Forfattar: namnFram(bk.Forfattar),
			Maal: maalAv(bk), K: bk.Kapittel[n-1], Nr: n}
		if side.K.Bitar != nil {
			side.Vising = b.vising.hent(bk.Id)
			side.Val = visval3(side.K.Maal, side.Vising)
			for side.K.Bitar[side.FyrstePar].Par == nil {
				side.FyrstePar++
			}
		}
		if n > 1 {
			side.Førre = n - 1
		}
		if n < len(bk.Kapittel) {
			side.Neste = n + 1
		}
		vis(w, "kapittel.html", side)
	})
	b.visingrute(mux)
}
