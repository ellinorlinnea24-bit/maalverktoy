package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The entries are invented.
const aasenTestfil = `{"id":"1","ord":"Tull-hus","variantar":["Tullhus"],` +
	`"slag":"namnord","kjønn":"inkjekjønn",` +
	`"etymon":{"ord":"tullhús"},"tyding":"1) et. – 2) to."}
{"id":"2","ord":"tulla","slag":"gjerningord","bøying":"sterkt",` +
	`"hovudformer":["tull","tall","tullet"],"tyding":"at tulle."}
`

func TestSokAasen(t *testing.T) {
	stig := filepath.Join(t.TempDir(), "aasen.ndjson")
	if err := os.WriteFile(stig, []byte(aasenTestfil), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAAUPP_AASEN", stig)

	svar, err := sokAasen(context.Background(), "tullhus")
	if err != nil {
		t.Fatal(err)
	}
	if len(svar.Uppslag) != 1 || len(svar.Uppslag[0].Tydingar) != 2 {
		t.Fatalf("fekk %+v", svar.Uppslag)
	}
	if s := svar.Uppslag[0].Tydingar[0].Tekst; s != "et." {
		t.Errorf("fyrste tydingi er %q", s)
	}
	if k := normkjoen(svar.Uppslag[0].Kjoen); k != "inkjekjøn" {
		t.Errorf("kjønnet er %q", k)
	}
	if f := svar.Norroentformer; len(f) != 1 || f[0] != "tullhús" {
		t.Errorf("norrønt er %q", f)
	}

	svar, err = sokAasen(context.Background(), "tulla")
	if err != nil || len(svar.Uppslag) != 1 {
		t.Fatalf("fekk %+v, %v", svar, err)
	}
	if k := svar.Uppslag[0].Klassa; k != klasseGjerningord {
		t.Errorf("klassa er %v", k)
	}
}

// The flag wins over the variable, and a chosen file that does not exist
// is an error.
func TestFinnAasen(t *testing.T) {
	t.Cleanup(func() { aasenVald = "" })
	mappa := t.TempDir()
	fil := func(namn string) string {
		s := filepath.Join(mappa, namn)
		if err := os.WriteFile(s, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return s
	}
	miljo := fil("miljo.ndjson")
	t.Setenv("SLAAUPP_AASEN", miljo)
	if s, err := finnAasen(); s != miljo || err != nil {
		t.Errorf("fekk %q, %v", s, err)
	}
	aasenVald = fil("flagg.ndjson")
	if s, err := finnAasen(); s != aasenVald || err != nil {
		t.Errorf("fekk %q, %v", s, err)
	}
	aasenVald = filepath.Join(mappa, "vantar.ndjson")
	if _, err := finnAasen(); err == nil {
		t.Error("ei fil som ikkje finst, gav ingen feil")
	}
	if m := aasenMelding(); !strings.Contains(m, "-aasen") {
		t.Errorf("meldingi er %q", m)
	}
}
