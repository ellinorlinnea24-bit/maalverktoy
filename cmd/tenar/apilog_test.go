package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"aasen/internal/grunn"
)

// Loggen skal segja kven som kom fram og kva dei fekk, utan teiknet og
// utan det som stend etter «?».
func TestAPILog(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	phone := x.phone(ownerID)
	path := filepath.Join(t.TempDir(), "api.log")
	x.h = grunn.Handler(grunnSti, logRequests(x.g, newAPILog(path)))

	x.want(x.do("GET", "/api/v1/library?q=løynd", "", "",
		phone...), 200)
	x.want(x.do("GET", "/api/v1/library", owner, ""), 200)
	x.want(x.do("GET", "/api/v1/library", "", "",
		"Authorization", "Bearer gale-teiknet"), 401)
	x.want(x.do("GET", "/api/v1/library", "", ""), 401)
	x.want(x.do("GET", "/api/v1/a%0Ab", "", "", phone...), 404)
	x.do("GET", "/readers", owner, "") // ikkje til /api/v1

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const start = `^\d{4}-\d\d-\d\dT[\d:.]{12}(Z|[+-]\d\d:\d\d) GET `
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	want := []string{`/api/v1/library 200 \d+ms phone-[0-9a-f]{8}$`,
		`/api/v1/library 200 \d+ms web-[0-9a-f]{8}$`,
		`/api/v1/library 401 \d+ms phone-[0-9a-f]{8}$`,
		`/api/v1/library 401 \d+ms -$`,
		`/api/v1/a%0Ab 404 \d+ms phone-[0-9a-f]{8}$`}
	if len(lines) != len(want) {
		t.Fatalf("%d linor:\n%s", len(lines), raw)
	}
	mark := func(i int) string {
		return lines[i][strings.LastIndex(lines[i], " ")+1:]
	}
	for i, w := range want {
		if !regexp.MustCompile(start + w).MatchString(lines[i]) {
			t.Errorf("%q", lines[i])
		}
	}
	if mark(0) != mark(4) || mark(0) == mark(2) {
		t.Error("merket skil ikkje telefonane")
	}
	token := strings.TrimPrefix(phone[1], "Bearer ")
	for _, s := range []string{token, owner, "gale", "q=", "ynd",
		hashOf(token)[:8]} {
		if strings.Contains(string(raw), s) {
			t.Errorf("%q stend i loggen", s)
		}
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Errorf("%v", st.Mode())
	}
}

func TestAPILogRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.log")
	if err := os.WriteFile(path, []byte("gamal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := newAPILog(path)
	l.max = 20
	for _, s := range []string{"ein\n", "tvo\n", "tri\n", "fire\n",
		"fem\n"} {
		if err := l.write(s); err != nil {
			t.Fatal(err)
		}
	}
	for f, want := range map[string]string{
		path + ".1": "gamal\nein\ntvo\ntri\n", path: "fire\nfem\n"} {
		if raw, _ := os.ReadFile(f); string(raw) != want {
			t.Errorf("%s: %q", filepath.Base(f), raw)
		}
	}
}
