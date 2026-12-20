package main

// Uppslaget: eit trykt ord gjeng til slaaupp (/tyding) og, naar han
// finst, til /kjede for upphavet. Tenaren spør, ikkje nettlesaren, so
// det gjeng likt same kvar slaaupp ligg bak framdøra.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Ordside er det uppslagsmalen fær.
type Ordside struct {
	Ord     string
	Kjelder []Ordkjelda
	Kjede   []Kjedeledd // upphavet, eldste sist; tom naar /kjede vantar
	Feil    string
}

// Ordkjelda er det éi ordbok sa, slik /tyding gjev det.
type Ordkjelda struct {
	Kjelde  string `json:"kjelde"`
	Tittel  string `json:"tittel"`
	Lenkja  string `json:"lenkja"`
	Uppslag []struct {
		Lemma    string   `json:"lemma"`
		Klassa   string   `json:"klassa"`
		Kjoen    string   `json:"kjoen"`
		Tydingar []string `json:"tydingar"`
		Upphav   []string `json:"upphav"`
	} `json:"uppslag"`
	Linor []string `json:"linor"`
}

// Kjedeledd er eitt steg i upphavet: maal og ord.
type Kjedeledd struct {
	Maal, Ord, Tyding string
}

// Rekkjefylgja paa kjeldone. Ibsen skreiv dansk-norsk: ODS og DDO,
// NAOB og Bokmålsordboka fyrst. Aasen: hans eigi Ordbog fyrst.
var kjeldeRekkje = map[string][]string{
	"ibsen": {"dansk", "naob", "ordbokapi", "wiktionary", "ordbank",
		"svenska", "aasen"},
	"aasen": {"aasen", "ordbank", "ordbokapi", "naob", "maallekken",
		"wiktionary", "dansk"},
}

// Maal i /kjede som høver for boki, i den rekkjefylgja. /kjede gjev
// dei vanlege maali paa nynorsk og dei sjeldne med Wiktionary sitt
// engelske namn, so baae stend her.
var kjedeMaal = map[string][]string{
	"ibsen": {"dansk", "bokmål", "Danish", "Norwegian Bokmål",
		"nynorsk"},
	"aasen": {"nynorsk", "norrønt", "Norwegian Nynorsk", "Old Norse",
		"bokmål"},
}

// Kor mykje kvar kjelda fær syna i panelet.
const (
	fleireUppslag  = 2
	fleireTydingar = 3
	fleireLinor    = 3
)

// rettOrd gjer det trykte ordet klart til uppslag: lang ſ vert s, og
// ein stor fyrstebokstav i eit elles lite ord vert liten (det stod
// fyrst i setningi).
func rettOrd(ord string) string {
	ord = strings.TrimSpace(strings.ReplaceAll(ord, "ſ", "s"))
	r := []rune(ord)
	if len(r) > 1 && unicode.IsUpper(r[0]) &&
		strings.ToLower(string(r[1:])) == string(r[1:]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

func bokslag(bok string) string {
	if bok == "grammatik" {
		return "aasen"
	}
	return "ibsen"
}

func (b *Bibliotek) slaaUpp(ctx context.Context, ord, bok string) Ordside {
	ord = rettOrd(ord)
	side := Ordside{Ord: ord}
	if ord == "" {
		return side
	}
	slag := bokslag(bok)
	var vent sync.WaitGroup
	vent.Add(2)
	go func() {
		defer vent.Done()
		k, err := b.tydingar(ctx, ord)
		if err != nil {
			side.Feil = "Ordboki svarar ikkje."
			return
		}
		side.Kjelder = ordna(k, kjeldeRekkje[slag])
	}()
	go func() {
		defer vent.Done()
		side.Kjede = b.kjede(ctx, ord, kjedeMaal[slag])
	}()
	vent.Wait()
	return side
}

func (b *Bibliotek) hentJSON(ctx context.Context, adr string,
	ut any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", adr, nil)
	if err != nil {
		return err
	}
	svar, err := b.klient.Do(req)
	if err != nil {
		return err
	}
	defer svar.Body.Close()
	if svar.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", adr, svar.Status)
	}
	return json.NewDecoder(svar.Body).Decode(ut)
}

func (b *Bibliotek) tydingar(ctx context.Context,
	ord string) ([]Ordkjelda, error) {
	var svar struct {
		Kjelder []Ordkjelda `json:"kjelder"`
	}
	adr := b.ordbok + "/tyding?ord=" + url.QueryEscape(ord)
	if err := b.hentJSON(ctx, adr, &svar); err != nil {
		return nil, err
	}
	return svar.Kjelder, nil
}

// ordna set kjeldone i rekkjefylgja for boki og kortar kvar av deim.
func ordna(k []Ordkjelda, rekkje []string) []Ordkjelda {
	plass := map[string]int{}
	for i, n := range rekkje {
		plass[n] = i + 1
	}
	rang := func(n string) int {
		if p := plass[n]; p > 0 {
			return p
		}
		return len(rekkje) + 1
	}
	sort.SliceStable(k, func(i, j int) bool {
		return rang(k[i].Kjelde) < rang(k[j].Kjelde)
	})
	for i := range k {
		u := k[i].Uppslag
		if len(u) > fleireUppslag {
			u = u[:fleireUppslag]
		}
		for j := range u {
			if len(u[j].Tydingar) > fleireTydingar {
				u[j].Tydingar = u[j].Tydingar[:fleireTydingar]
			}
		}
		k[i].Uppslag = u
		k[i].Linor = reineLinor(k[i].Linor)
	}
	return k
}

// reineLinor tek burt liner som er meinte for terminalen: adresser og
// rettleiingar um bufferen.
func reineLinor(l []string) []string {
	var ut []string
	for _, s := range l {
		t := strings.TrimSpace(s)
		// Etter «upphav: ikkje lagra» kjem rettleiingi um aa lagra
		// DDO-sida i bufferen; ho høyrer til terminalen.
		if strings.HasPrefix(t, "upphav: ikkje") {
			break
		}
		if t == "" || strings.HasPrefix(s, "  ") ||
			strings.HasPrefix(t, "artikkel:") ||
			strings.Contains(t, "http") {
			continue
		}
		ut = append(ut, t)
		if len(ut) == fleireLinor {
			break
		}
	}
	return ut
}

// kjede hentar upphavet fraa /kjede, um tenaren hev det. Han finst
// berre i ein ny slaaupp (kjede.go); utan han vert det tomt.
func (b *Bibliotek) kjede(ctx context.Context, ord string,
	maal []string) []Kjedeledd {
	var svar struct {
		Kjeder []struct {
			Maal string `json:"maal"`
			Steg []struct {
				Maal   string `json:"maal"`
				Ord    string `json:"ord"`
				Tyding string `json:"tyding"`
			} `json:"steg"`
		} `json:"kjeder"`
	}
	adr := b.upphav + "/kjede?ord=" + url.QueryEscape(ord)
	if b.hentJSON(ctx, adr, &svar) != nil || len(svar.Kjeder) == 0 {
		return nil
	}
	val := -1
	for _, m := range maal {
		for i, k := range svar.Kjeder {
			if k.Maal == m && len(k.Steg) > 0 && val < 0 {
				val = i
			}
		}
	}
	if val < 0 {
		return nil
	}
	var ut []Kjedeledd
	for _, s := range svar.Kjeder[val].Steg {
		ut = append(ut, Kjedeledd{s.Maal, s.Ord, s.Tyding})
	}
	return ut
}
