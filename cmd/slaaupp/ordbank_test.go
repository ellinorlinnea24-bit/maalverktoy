package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Flagget vinn yver variabelen, og han yver dei vanlege stadene. Ei vald
// fil som ikkje finst, er ein feil og fell ikkje attende paa dei andre.
func TestOrdbankStig(t *testing.T) {
	heim := t.TempDir()
	t.Setenv("HOME", heim)
	t.Setenv("SLAAUPP_ORDBANK", "")
	t.Cleanup(func() { ordbankVald = "" })
	fil := func(s string) string {
		s = heimStig(s)
		if err := os.MkdirAll(filepath.Dir(s), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return s
	}
	vil := func(stig string, vald bool) {
		t.Helper()
		s, v, err := ordbankStig()
		if s != stig || v != vald || (err != nil) != (stig == "") {
			t.Errorf("fekk %q %v %v, vil ha %q", s, v, err, stig)
		}
	}
	vil("", false)
	vil(fil(ordbankStader[1]), false)
	vil(fil(ordbankStader[0]), false)

	t.Setenv("SLAAUPP_ORDBANK", "~/gvo.xz")
	vil("", true)
	vil(fil("~/gvo.xz"), true)
	ordbankVald = "~/gvelva.xz"
	vil("", true)
	if m := ordbankMelding(); !strings.Contains(m, "-ordbank") {
		t.Errorf("meldingi er %q", m)
	}
	vil(fil("~/gvelva.xz"), true)
}
