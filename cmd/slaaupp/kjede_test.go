package main

import (
	"reflect"
	"testing"
)

// Ein mal utan felt segjer ingen ting um ordet, og skal ikkje velta
// heile svaret.
func TestLesKjedeTomMal(t *testing.T) {
	for _, bolk := range []string{
		"{{af}}", "From {{prefix|}}.", "{{compound|t1=light}}",
		"{{bor}}", "{{m}} + {{m}}", "{{cog}}", "{{root}}",
	} {
		for _, l := range lesKjede(bolk).Ledd {
			if l.Ord != "" {
				t.Errorf("%s: fekk leddet %q", bolk, l.Ord)
			}
		}
	}
}

// Lånt i fleire steg, og det eldste ordet delt med «+».
func TestLesKjedeLaan(t *testing.T) {
	k := lesKjede("From {{bor|en|la-med|diaphanus}}, from " +
		"{{der|en|grc|διαφανής||transparent}}, from " +
		"{{m|grc|δια-|t=through}} + {{m|grc|φαίνω|t=to show}}.")
	steg := []Steg{
		{Maal: "mellomlatin", Kode: "la-med", Ord: "diaphanus",
			Slag: "lånt"},
		{Maal: kodeNamn("grc"), Kode: "grc", Ord: "διαφανής",
			Tyding: "transparent", Slag: "frå"},
	}
	ledd := []Steg{
		{Maal: kodeNamn("grc"), Kode: "grc", Ord: "δια-",
			Tyding: "through", Slag: "ledd"},
		{Maal: kodeNamn("grc"), Kode: "grc", Ord: "φαίνω",
			Tyding: "to show", Slag: "ledd"},
	}
	if !reflect.DeepEqual(k.Steg, steg) {
		t.Errorf("steg:\nfekk  %+v\nventa %+v", k.Steg, steg)
	}
	if !reflect.DeepEqual(k.Ledd, ledd) {
		t.Errorf("ledd:\nfekk  %+v\nventa %+v", k.Ledd, ledd)
	}
}

// Eit ord sett saman av delar i sitt eige mål.
func TestLesKjedeLedd(t *testing.T) {
	k := lesKjede("From {{prefix|de|ver|haften|t2=to stick}}.")
	ledd := []Steg{
		{Maal: kodeNamn("de"), Kode: "de", Ord: "ver-", Slag: "ledd"},
		{Maal: kodeNamn("de"), Kode: "de", Ord: "haften",
			Tyding: "to stick", Slag: "ledd"},
	}
	if len(k.Steg) != 0 {
		t.Errorf("venta ingen steg, fekk %+v", k.Steg)
	}
	if !reflect.DeepEqual(k.Ledd, ledd) {
		t.Errorf("ledd:\nfekk  %+v\nventa %+v", k.Ledd, ledd)
	}
}
