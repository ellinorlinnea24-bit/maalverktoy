package main

import (
	"strings"
	"testing"
)

// Ei lita ordbok i same XML-en som Zoëga.
const prøveZoega = `<?xml version='1.0' encoding='utf8'?>
<dictionary>
<entry word="brandr"><m1>(-s, -ar), <p>m.</p></m1>
<m2>1) <i><trn>brand</trn></i>, <i><trn>firebrand</trn></i> (~ af brandi
brennr); hafa ~, <i><trn>to hold a brand</trn></i>;</m2>
<m2>2) <i><trn>blade</trn></i>;</m2>
<m3>~ góðr, <i><trn>a good blade</trn></i>.</m3></entry>
<entry word="hjörð"><m1>(<p>gen.</p> hjarðar; <p>pl.</p> hjarðir),
<p>f.</p> <i><trn>herd</trn></i>.</m1></entry>
<entry word="ganga"><m1><b>I)</b></m1>
<m2>(geng; gekk, gengum; genginn), <p>v.</p></m2>
<m3>1) <i><trn>to walk</trn></i>;</m3>
<m1><b>II)</b> <p>f.</p> <i><trn>walking</trn></i>.</m1></entry>
<entry word="skoða"><m1>(að), <p>v.</p> <i><trn>to view</trn></i>.</m1>
</entry>
<entry word="sá"><m1><b>I)</b></m1>
<m2>(sú, þat), <p>dem. pron.</p> <i><trn>that</trn></i>;</m2>
<m1><b>II)</b> (-ða), <p>v.</p> <i><trn>to sow</trn></i>.</m1></entry>
<entry word="er"><m1><b>I)</b> <p>pron.</p> <i><trn>who</trn></i>;</m1>
<m1><b>II)</b> from <ref>vera</ref>.</m1></entry>
<entry word="vera"><m1>(er; var, várum; verit), <p>v.</p>
<i><trn>to be</trn></i>.</m1></entry>
<entry word="úsnotr"></entry>
<entry word="úsvinnr"><m1><p>a.</p> <i><trn>unwise</trn></i>.</m1></entry>
<entry word="til"><m1>(til handa), <p>prep.</p>
<i><trn>to</trn></i>.</m1></entry>
</dictionary>`

func TestZoegaFormer(t *testing.T) {
	b, err := lesZoega(strings.NewReader(prøveZoega))
	if err != nil {
		t.Fatal(err)
	}
	for ord, skal := range map[string]string{
		"brandr":   "brandr",
		"brǫndum":  "brandr",
		"brandinn": "brandr",
		"hjarðir":  "hjörð",
		"hjǫrðu":   "hjörð",
		"gekk":     "ganga I",
		"gengu":    "ganga I",
		"gengnir":  "ganga I",
		"skoðask":  "skoða",
		"þeim":     "sá I",
		"er":       "er I, vera",
		"váru":     "vera",
		"ósnotr":   "úsvinnr",
		"handa":    "",
		"xyz":      "",
	} {
		var fekk []string
		for _, z := range b.finn(ord) {
			fekk = append(fekk, strings.TrimSpace(z.Ord+" "+z.Bolk))
		}
		if f := strings.Join(fekk, ", "); f != skal {
			t.Errorf("%s: %q, venta %q", ord, f, skal)
		}
	}
}

// Umsetjingi av eit bruksdøme er ikkje ei tyding av ordet.
func TestZoegaTydingar(t *testing.T) {
	b, err := lesZoega(strings.NewReader(prøveZoega))
	if err != nil {
		t.Fatal(err)
	}
	ty := b.finn("brandr")[0].Tydingar
	if len(ty) != 2 || ty[0].Tekst != "brand; firebrand" ||
		ty[1].Tekst != "blade" || ty[1].Nr != "2" {
		t.Fatalf("tydingar: %+v", ty)
	}
	if len(ty[1].Doeme) != 1 ||
		ty[1].Doeme[0] != "brandr góðr, a good blade" {
		t.Errorf("døme: %q", ty[1].Doeme)
	}
}
