package main

// Samlingane: hyllone bøkene stend paa. Samlingi stend i books.txt.
// Vantar ho der, avgjer maalet, so ei ny bok finn plassen sin sjølv.

import "slices"

const (
	samlingIbsen   = "Henrik Ibsen"
	samlingNynorsk = "Nynorsk og norrønt"
	samlingNorsk   = "Norsk"
	samlingNorden  = "Dansk og svensk"
	samlingEngelsk = "Engelsk"
)

// samlingane i den rekkjefylgja dei stend paa sida. Dei stutte stend
// attmed kvarandre naar det er rom. Ei samling som ikkje er her, kjem
// etter desse.
var samlingane = []string{samlingNynorsk, "Data og teknikk",
	samlingIbsen, samlingNorsk, samlingEngelsk, "Samfunn",
	samlingNorden, "Liv og handverk"}

func samlingsplass(s string) int {
	if i := slices.Index(samlingane, s); i >= 0 {
		return i
	}
	return len(samlingane)
}

// samlingEtter er samlingi til ei bok paa desse maali. Ei tvimaalt bok
// med nynorsk i høyrer til nynorsken.
func samlingEtter(maal []string) string {
	for _, s := range []struct {
		maal    []string
		samling string
	}{{[]string{"Nynorsk", "Norrønt"}, samlingNynorsk},
		{[]string{"Bokmål", danskNorsk}, samlingNorsk},
		{[]string{"Dansk", "Svensk"}, samlingNorden}} {
		for _, m := range maal {
			if slices.Contains(s.maal, m) {
				return s.samling
			}
		}
	}
	if len(maal) == 0 {
		return samlingNorsk
	}
	return maal[0]
}
