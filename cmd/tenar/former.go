package main

// Formene me spør um naar eit trykt ord ikkje stend i ordbøkene som
// det er. Ibsen skreiv dansk-norsk fraa 1879 og Aasen dansk fraa 1864:
// samanskrivne smaaord (iaften, tilhøjre, hvormeget), bøygde former
// (lærkefuglen, ydertøjet) og gamal stavemaate (Bøiningsformer).
//
// Formene kjem i bylgjor. Fyrst ordet og den moderne stavinga; so
// grunnformene (endingar av, smaaord fraa); til slutt sisteleden i
// samansette ord. Ei bylgja vert berre spurd naar den fyrre kom tom.

import (
	"strings"
	"unicode/utf8"
)

// Gamal stavemaate -> ny. «i» etter vokal var «j» fyrr 1900
// (Bøiningsformer, Vei), «aa» er «å», «qv» er «kv».
var stavemaate = strings.NewReplacer(
	"aa", "å", "Aa", "Å",
	"øi", "øj", "ei", "ej", "ai", "aj",
	"qv", "kv", "Qv", "Kv",
	"ph", "f",
)

// Smaaord som stod samanskrivne med ordet etter: iaften, tilhøjre,
// hvormeget, ifjor, tilbords.
var framfyre = []string{"hvor", "til", "paa", "på", "fra", "ad", "af",
	"om", "i"}

// Endingar me tek av for aa finna grunnforma, med det som skal i
// staden. Lengste fyrst.
var endingar = []struct{ av, paa string }{
	{"ernes", ""}, {"erne", ""}, {"enes", ""}, {"ene", ""},
	{"ede", "e"}, {"ens", ""}, {"ets", ""},
	{"ne", ""}, {"en", ""}, {"et", ""}, {"er", ""}, {"te", "e"},
	{"r", ""}, {"e", ""}, {"s", ""},
}

// Smaaordi hjaa Ibsen og Aasen er danske, og ordbøkene hev deim under
// den nye forma. Baae formene vert spurde um: «hende» er «henne», men òg
// verbet i «det kan hende».
var nyForm = map[string]string{
	"mig": "meg", "dig": "deg", "sig": "seg", "os": "oss",
	"hende": "henne", "hvad": "hva", "mit": "mitt", "dit": "ditt",
	"sit": "sitt", "noget": "noe", "nogen": "noen", "nogle": "noen",
	"af": "av", "ad": "åt", "efter": "etter", "mellem": "mellom",
	"end": "enn", "ind": "inn", "ud": "ut", "op": "opp", "nu": "nå",
	"igen": "igjen", "lidt": "litt", "alligevel": "allikevel",
	"havde": "hadde", "vilde": "ville", "skulde": "skulle",
	"kunde": "kunne", "blev": "ble", "gør": "gjør", "gjør": "gjøre",
	"nej": "nei",
}

// minst er den kortaste forma me spør um.
const minst = 3

// fleireForm er det meste me spør um i éi bylgja.
const fleireForm = 6

func kandidatar(ord string) [][]string {
	sett := map[string]bool{}
	var bylgja []string
	leggTil := func(f string) {
		if utf8.RuneCountInString(f) < minst || sett[f] ||
			len(bylgja) >= fleireForm {
			return
		}
		sett[f] = true
		bylgja = append(bylgja, f)
	}
	var ut [][]string
	ferdig := func() {
		if len(bylgja) > 0 {
			ut = append(ut, bylgja)
		}
		bylgja = nil
	}

	// 1: ordet, med smaa bokstavar, og i ny staving.
	lag := strings.ToLower(ord)
	ny := stavemaate.Replace(lag)
	// Desse er heile ord og vert spurde um same kor stutte dei er
	// (paa -> på).
	for _, f := range []string{ord, lag, ny} {
		if !sett[f] {
			sett[f] = true
			bylgja = append(bylgja, f)
		}
	}
	ferdig()

	// 2: grunnformer og ord utan smaaordet framfyre.
	grunnar := []string{}
	for _, f := range []string{lag, ny} {
		for _, g := range grunnformer(f) {
			leggTil(g)
			grunnar = append(grunnar, g)
		}
	}
	for _, f := range []string{lag, ny} {
		for _, p := range framfyre {
			rest, ok := strings.CutPrefix(f, p)
			if ok && utf8.RuneCountInString(rest) >= minst {
				leggTil(rest)
			}
		}
	}
	ferdig()

	// 3: sisteleden i samansette ord, lengste fyrst.
	for _, f := range append([]string{ny}, grunnar...) {
		for _, s := range sisteledd(f) {
			leggTil(s)
		}
	}
	ferdig()
	return ut
}

// grunnformer gjev ordet med kvar ending som passar teken av.
func grunnformer(f string) []string {
	var ut []string
	for _, e := range endingar {
		rot, ok := strings.CutSuffix(f, e.av)
		if !ok || utf8.RuneCountInString(rot) < minst {
			continue
		}
		ut = append(ut, rot+e.paa)
	}
	return ut
}

// sisteledd gjev dei mogelege sisteleddene i eit langt ord: fraa
// tri bokstavar inn til fire fraa slutten.
func sisteledd(f string) []string {
	r := []rune(f)
	if len(r) < 7 {
		return nil
	}
	var ut []string
	for i := 3; len(r)-i >= 4; i++ {
		ut = append(ut, string(r[i:]))
	}
	return ut
}
