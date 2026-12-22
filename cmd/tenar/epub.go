package main

// Lesaren sine eigne bøker: kvar .epub og .md i -epub-mappone vert ei
// bok i biblioteket, med eit kapittel per side. Dei ligg utanfor git
// (bøker/epub/ og bøker/vesaas/ er i .gitignore); ingenting av teksten
// skal til GitHub. Venene ser dei ikkje (friendView i auth.go).

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"aasen/internal/epub"
)

// lesEpub les bøkene i mappone (med komma imillom) inn i biblioteket.
func (b *Bibliotek) lesEpub(mappor, kortmappe string) {
	b.bok = map[string]*epub.Bok{}
	for _, mappe := range strings.Split(mappor, ",") {
		bøker, feil := epub.LesMappe(strings.TrimSpace(mappe))
		for _, f := range feil {
			log.Printf("bøker: %v", f)
		}
		log.Printf("%d eigne bøker frå %s", len(bøker), mappe)
		for _, bk := range bøker {
			if b.bok[bk.Id] == nil && b.etter[bk.Id] == nil {
				b.bok[bk.Id] = bk
				b.bøker = append(b.bøker, bk)
				b.modell.legg(epubmodell(bk), kortmappe)
			}
		}
	}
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

type bokside struct {
	Topp      toppdata
	B         *epub.Bok
	Forfattar string
	Maal      string
}

type kapittelside struct {
	Topp      toppdata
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
		vis(w, "bok.html", bokside{Topp: b.topp(bk.Id, -1), B: bk,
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
		side := kapittelside{Topp: b.topp(bk.Id, n-1), B: bk,
			Forfattar: namnFram(bk.Forfattar),
			Maal:      maalAv(bk), K: bk.Kapittel[n-1], Nr: n}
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
