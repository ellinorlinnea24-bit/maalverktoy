package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var flexikonKlient = nettklient()

// Flexikon er DSL si fullformliste med bøygningsupplysningar — 80 000
// danske lemma, laga av Jørg Asmussen kring aar 2000. Ho er den einaste
// frie danske kjelda som segjer *kva* bøygningsform kvar form er, og utan
// det kann dansk ikkje stillast attmed norskt og svenskt i ein tabell.
//
// `ddo-fullform` hev nyare og ortografisk sikrare former, men ingi merke.
// Difor: DDO til lista yver former, flexikon til tabellen.
const flexikonURL = "https://korpus.dsl.dk/download/flexikon.zip"

const flexikonBuffer = "flexikon.txt"

// Fila er bygd upp slik, med ei stjerna fyre kvart nytt lemma:
//
//	*
//	certifikat
//	S
//	2	certifikat
//	8	certifikatet
//
// Talet er ei bitmaske. Kvar sett bit svarar til ei bøygningsform, og ei
// form kann fylla fleire slott på ein gong: «hus» i fleirtal ubunde og
// eintal ubunde er same ordet. Kva bit tyder kva, skifter med ordklassa —
// sjaa korpus.dsl.dk/resources/details/flexikon.html.
//
// Posisjonane nedanfor er talde frå 0, so bit N hev verdet 1<<N.
var flexikonSlott = map[byte]map[int]slot{
	// Substantiver: 1 sg-ub, 3 sg-bu, 5 pl-ub, 7 pl-bu (2/4/6/8 er genitiv).
	'S': {1: eintUb, 3: eintBu, 5: fleirUb, 7: fleirBu},
	// Verber: 1 inf, 2 pres, 5 pret, 9 perf.part., 15 imperativ.
	// 3/4/6 er passiv og 7/8 presens partisipp — dei lata me liggja.
	'V': {1: infinitiv, 2: presens, 5: preteritum, 9: perfPart, 15: imperativ},
	// Adjektiver: 1 sg-fellekjøn, 7 komparativ, 9 superlativ.
	'A': {1: positiv, 7: komparativ, 9: superlativ},
}

var flexikonKlassa = map[byte]ordklassa{
	'S': klasseNamnord,
	'V': klasseGjerningord,
	'A': klasseKjenneord,
	'D': klasseBiord,
}

// flexikonParadigme leitar upp eit dansk lemma og byggjer paradigmet.
// Han tek ei liste med lemma, av di me alt hava løyst grunnformi gjenom
// DDO-fullformlista og ikkje vil lesa fila ein gong per ord.
func flexikonUppslag(ctx context.Context, lemma []string) ([]Uppslag, error) {
	if len(lemma) == 0 {
		return nil, nil
	}
	stig, err := flexikonKlar(ctx)
	if err != nil {
		return nil, err
	}

	vil := map[string]bool{}
	for _, l := range lemma {
		vil[strings.ToLower(l)] = true
	}

	fil, err := os.Open(stig)
	if err != nil {
		return nil, err
	}
	defer fil.Close()

	var ut []Uppslag
	var no *Uppslag
	var slott map[int]slot

	// Ein liten tilstandsmaskin: tri linor hovud, so formerne.
	const (
		utanfor = iota
		ventarLemma
		ventarKlassa
		iBolken
	)
	stoda := utanfor

	les := bufio.NewScanner(bufio.NewReaderSize(fil, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		lina := les.Text()
		if lina == "*" {
			if no != nil && len(no.Former) > 0 {
				ut = append(ut, *no)
			}
			no, slott, stoda = nil, nil, ventarLemma
			continue
		}
		switch stoda {
		case ventarLemma:
			if vil[strings.ToLower(lina)] {
				no = nyttUppslag("dansk", "Den Danske Ordbog", lina, klasseUkjend, rangDansk)
				// Upphavet stend berre paa ordnet.dk. Hev nokon lagra
				// sida der, tek me han med; elles ikkje.
				no.leggUpphav(ddoUpphav(lina))
			}
			stoda = ventarKlassa
		case ventarKlassa:
			stoda = iBolken
			if no == nil || lina == "" {
				no = nil
				continue
			}
			k := lina[0]
			klassa, kjend := flexikonKlassa[k]
			if !kjend {
				no = nil
				continue
			}
			no.Klassa, slott = klassa, flexikonSlott[k]
		case iBolken:
			if no == nil {
				continue
			}
			tab := strings.IndexByte(lina, '\t')
			if tab < 0 {
				continue
			}
			maske, err := strconv.ParseUint(lina[:tab], 10, 64)
			if err != nil {
				continue
			}
			form := lina[tab+1:]
			for pos, s := range slott {
				if maske&(1<<uint(pos)) != 0 {
					no.legg(s, form)
				}
			}
		}
	}
	if err := les.Err(); err != nil {
		return nil, err
	}
	if no != nil && len(no.Former) > 0 {
		ut = append(ut, *no)
	}
	return ut, nil
}

// flexikonKlar hentar og pakkar ut lista fyrste gongen ho trengst.
func flexikonKlar(ctx context.Context) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	stig := filepath.Join(mappa, flexikonBuffer)
	if fi, err := os.Stat(stig); err == nil && fi.Size() > 0 {
		return stig, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, flexikonURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := flexikonKlient.Do(req)
	if err != nil {
		return "", fmt.Errorf("henta flexikon: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("korpus.dsl.dk svara %s paa flexikon", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	pakke, err := zip.NewReader(bytes.NewReader(raatt), int64(len(raatt)))
	if err != nil {
		return "", fmt.Errorf("opna flexikon: %w", err)
	}

	for _, f := range pakke.File {
		namn := filepath.Base(f.Name)
		// Zip-fila hev ei __MACOSX-mappa med skuggefiler; hopp yver henne.
		if namn != "flexikon.txt" || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		kjelde, err := f.Open()
		if err != nil {
			return "", err
		}
		raa, err := io.ReadAll(io.LimitReader(kjelde, 64<<20))
		kjelde.Close()
		if err != nil {
			return "", err
		}
		// Fila er ISO-8859-1.
		mellombels := stig + ".nybygd"
		if err := os.WriteFile(mellombels, []byte(latin1Streng(raa)), 0o644); err != nil {
			os.Remove(mellombels)
			return "", err
		}
		return stig, os.Rename(mellombels, stig)
	}
	return "", fmt.Errorf("fann ikkje flexikon.txt i pakka")
}
