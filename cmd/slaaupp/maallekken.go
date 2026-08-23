package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Mållekken er høgnorskwikien paa ivaraasen.no. Aasen er domar, men han
// døydde i 1896 og hev ikkje ord for «compiler». Rørsla hev fyllt det holet
// i hundrad aar, og listorne deira stend her.
const maallekkenBase = "https://www.ivaraasen.no/wiki/index.php"

// maallekkenFersk er kor lenge ei henta lista fær liggja i buffermappa fyrr
// me spyrja wikien um henne paa nytt.
const maallekkenFersk = 30 * 24 * time.Hour

// maallekkenMaksTreff avgrensar kor mange linor kvar lista fær leggja fram.
const maallekkenMaksTreff = 12

type ordlista struct {
	namn   string // slik ho vert kalla i utskrifti
	side   string // sidenamnet paa wikien
	buffer string // filnamnet i buffermappa
}

var maallekkenListor = []ordlista{
	{"Dataordlista", "Dataordlista", "maallekken-data.wiki"},
	{"Uppnorskingsordlista", "Uppnorskingsordlista", "maallekken-uppnorsking.wiki"},
	{"Norskdansk-lista", "Norskdansk-høgnorsk_ordlista", "maallekken-norskdansk.wiki"},
}

// sokMaallekken leitar gjenom alle tri ordlistorne etter linor som nemna
// ordet — anten som norsk avløysar eller som det framande ordet som skal
// avløysast.
func sokMaallekken(ctx context.Context, ord string) (Svar, error) {
	mynster, err := regexp.Compile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(ord) + `([^\p{L}\p{N}]|$)`)
	if err != nil {
		return Svar{}, err
	}

	type utfall struct {
		bolk Bolk
		feil error
	}
	utfall_ := make([]utfall, len(maallekkenListor))

	var vent sync.WaitGroup
	for i, l := range maallekkenListor {
		vent.Add(1)
		go func(i int, l ordlista) {
			defer vent.Done()
			tekst, err := maallekkenHent(ctx, l)
			if err != nil {
				utfall_[i].feil = fmt.Errorf("%s: %w", l.namn, err)
				return
			}
			var linor []string
			for _, raa := range strings.Split(tekst, "\n") {
				rein := reinsWiki(raa)
				if rein == "" || strings.HasPrefix(rein, "=") {
					continue
				}
				if !mynster.MatchString(rein) {
					continue
				}
				if len(linor) >= maallekkenMaksTreff {
					linor = append(linor, dim("… fleire treff i lista"))
					break
				}
				linor = append(linor, avkort(rein, 200))
			}
			if len(linor) > 0 {
				utfall_[i].bolk = Bolk{Yverskrift: l.namn, Linor: linor}
			}
		}(i, l)
	}
	vent.Wait()

	var svar Svar
	var feil []string
	for _, u := range utfall_ {
		if u.feil != nil {
			feil = append(feil, u.feil.Error())
			continue
		}
		if u.bolk.Yverskrift != "" {
			svar.Bolkar = append(svar.Bolkar, u.bolk)
		}
	}
	// Ei lista som ikkje svarar skal ikkje kverva dei hine: gjekk noko
	// gjenom, so er det eit svar, og feili vert nemnd som merknad.
	if len(feil) > 0 {
		if len(svar.Bolkar) == 0 {
			return Svar{}, fmt.Errorf("%s", strings.Join(feil, "; "))
		}
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("desse listorne svara ikkje"),
			Linor:      feil,
		})
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne i nokor av dei tri listorne"
	}
	return svar, nil
}

// maallekkenHent gjev wikiteksten til ei lista, or buffermappa naar han er
// fersk nok, elles beint frå wikien.
func maallekkenHent(ctx context.Context, l ordlista) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	stig := filepath.Join(mappa, l.buffer)

	if fi, err := os.Stat(stig); err == nil && fi.Size() > 0 &&
		time.Since(fi.ModTime()) < maallekkenFersk {
		if b, err := os.ReadFile(stig); err == nil {
			return string(b), nil
		}
	}

	adresse := maallekkenBase + "?" + url.Values{
		"title":  {l.side},
		"action": {"raw"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "slaaupp (skrivc; ordboksuppslag)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Er nettet nede, men me hava ei gamal utgaava, so er ho betre enn inkje.
		if b, lesFeil := os.ReadFile(stig); lesFeil == nil && len(b) > 0 {
			return string(b), nil
		}
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if b, lesFeil := os.ReadFile(stig); lesFeil == nil && len(b) > 0 {
			return string(b), nil
		}
		return "", fmt.Errorf("wikien svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	// Wikien sender ISO-8859-1; teiknumsetjingi er den same som for ordbanken.
	tekst := latin1Streng(raatt)
	_ = os.WriteFile(stig, []byte(tekst), 0o644)
	return tekst, nil
}

// latin1Streng les byte som ISO-8859-1, men lét tekst som alt er gild UTF-8
// vera i fred — wikien hev skifta koding gjenom aari.
func latin1Streng(b []byte) string {
	if utf8Gild(b) {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func utf8Gild(b []byte) bool {
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c < 0x80:
			i++
		case c&0xE0 == 0xC0:
			if i+1 >= len(b) || b[i+1]&0xC0 != 0x80 {
				return false
			}
			i += 2
		case c&0xF0 == 0xE0:
			if i+2 >= len(b) || b[i+1]&0xC0 != 0x80 || b[i+2]&0xC0 != 0x80 {
				return false
			}
			i += 3
		case c&0xF8 == 0xF0:
			if i+3 >= len(b) || b[i+1]&0xC0 != 0x80 || b[i+2]&0xC0 != 0x80 || b[i+3]&0xC0 != 0x80 {
				return false
			}
			i += 4
		default:
			return false
		}
	}
	return true
}

var (
	lenkjeMedNamn = regexp.MustCompile(`\[\[[^\]|]*\|([^\]]*)\]\]`)
	lenkjeUtan    = regexp.MustCompile(`\[\[([^\]]*)\]\]`)
	malRe         = regexp.MustCompile(`\{\{[^}]*\}\}`)
	merknadRe     = regexp.MustCompile(`(?s)<ref[^>]*>.*?</ref>|<[^>]+>`)
)

// reinsWiki tek wikimerkingi av ei lina, so ho kann lesast som vanleg tekst.
func reinsWiki(s string) string {
	s = merknadRe.ReplaceAllString(s, "")
	s = malRe.ReplaceAllString(s, "")
	s = lenkjeMedNamn.ReplaceAllString(s, "$1")
	s = lenkjeUtan.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "'''", "")
	s = strings.ReplaceAll(s, "''", "")
	s = strings.TrimLeft(s, "*:;# \t")
	return strings.TrimSpace(s)
}
