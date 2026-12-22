package epub

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAartavla(t *testing.T) {
	sti := filepath.Join(t.TempDir(), Aartavla)
	if aar, err := lesAar(sti); err != nil || len(aar) != 0 {
		t.Errorf("utan tavla: %v %v", aar, err)
	}
	skriv := func(s string) {
		if err := os.WriteFile(sti, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	skriv("# merknad\n\nkatten  1931 # soga um katten\n")
	if aar, err := lesAar(sti); err != nil || aar["katten"] != "1931" {
		t.Errorf("%v %v", aar, err)
	}
	skriv("katten 1931\nhunden ukjent\n")
	if aar, err := lesAar(sti); err == nil || aar["katten"] != "1931" {
		t.Errorf("ei gali line: %v %v", aar, err)
	}
}
