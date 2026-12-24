package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Gamle svar kann ha ein NAOB-artikkel um eit heilt anna ord.
func TestGamleSvar(t *testing.T) {
	mappe := t.TempDir()
	svar := `{"nn|gvelva":{"Ord":"gvelva","Utg":2,"Kjelder":[` +
		`{"kjelde":"ordbokapi"},{"kjelde":"naob"},` +
		`{"kjelde":"maallekken"}]},"nn|gvo":{"Ord":"gvo","Utg":3,` +
		`"Kjelder":[{"kjelde":"naob"}]}}`
	err := os.WriteFile(filepath.Join(mappe, "uppslag.json"),
		[]byte(svar), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	m := lesMinne(mappe)
	s, _ := m.hent("nn|gvelva")
	if len(s.Kjelder) != 1 || s.Kjelder[0].Kjelde != "ordbokapi" {
		t.Errorf("det gamle svaret hev %+v", s.Kjelder)
	}
	if s, _ := m.hent("nn|gvo"); len(s.Kjelder) != 1 {
		t.Errorf("det nye svaret misste NAOB: %+v", s.Kjelder)
	}
}
