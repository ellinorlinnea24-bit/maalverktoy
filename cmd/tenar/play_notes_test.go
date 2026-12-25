package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/tekst"
)

const notedPlay = `<TEI><teiHeader/><text>
<front><div><head>PROLOG</head><lg><l>Ein.</l></lg></div></front>
<body><div><head>AKT</head><sp who="#A"><speaker>KARI</speaker>
<p>Kua er borte.</p></sp></div></body></text></TEI>`

// Merket stend i teksti, og ordforklaringi sist i akti, paa telefonen og
// i nettlesaren. Teksti sjølv er den same.
func TestPlayNotes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"prove.xml": notedPlay,
		"notes/prove.json": `[{"at":19,"last":"TKARIKua","runs":[` +
			`{"t":"Kua:","b":true},{"t":" eit "},{"t":"dyr","em":true}]}]`,
	} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	b := nyttBibliotek(&Verk{Delar: []tekst.Del{{}}}, dir, "", "",
		t.TempDir())
	m := b.modell["prove"]
	if v := m.Delar[0].Blokker[0]; v.Slag != bok.Vers || !v.Fyrst {
		t.Errorf("prologen: %+v", v)
	}
	bl := m.Delar[1].Blokker
	if len(bl) != 2 || bl[1].Slag != bok.Note || bl[1].Nr != "1" ||
		bl[1].Maal != "nb" || bl[1].Tekst() != "Kua: eit dyr" {
		t.Fatalf("noti: %+v", bl)
	}
	if bl[0].Tekst() != "Kua er borte." {
		t.Errorf("replikken: %q", bl[0].Tekst())
	}
	r := bl[0].Bitar[1].Note
	if r == nil || r.Mark != "1" || r.Part != "a2" || r.Block != bl[1].Id {
		t.Errorf("merket: %+v", r)
	}
	mux := http.NewServeMux()
	text := func(s string) template.HTML { return template.HTML(s) }
	mal := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": text,
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	b.ruter(mux, mal, "")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/ibsen/prove/2", nil))
	for _, v := range []string{
		`data-note="` + bl[1].Id + `" data-n="1"`,
		`<template class="notar"><p class="tekst note" id="` +
			bl[1].Id + `" data-n="1" lang="nb"><strong>Kua:</strong> eit `,
	} {
		if !strings.Contains(w.Body.String(), v) {
			t.Errorf("vantar %s", v)
		}
	}
}
