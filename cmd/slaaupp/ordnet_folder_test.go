package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// articleFolders gjev den gamle og den nye mappa, med nokre artiklar i den
// gamle.
func articleFolders(t *testing.T) (from, to string) {
	t.Helper()
	from, err := bufferMappa()
	if err != nil {
		t.Fatal(err)
	}
	to = t.TempDir()
	list := filepath.Join(to, "ordbank.txt")
	if err := os.WriteFile(list, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SLAAUPP_ORDBANK", list)
	for a, text := range map[article]string{
		{bookDDO, "11"}: gvelvDDO, {bookODS, "21"}: gvelvODS,
		{bookDDO, "9"}: "ei halv fil"} {
		osSkriv(a.file(), []byte(text))
	}
	return from, to
}

// Artiklane flyt til den faste mappa, og vert ikkje henta paa nytt. Dei
// gamle filene stend, og nye kjem berre i den nye mappa.
func TestArticlesMoveToTheDataFolder(t *testing.T) {
	server := articleFixture(t)
	from, to := articleFolders(t)
	openArticles()
	if articleRoot != to {
		t.Fatalf("%q, venta %q", articleRoot, to)
	}
	for name, text := range map[string]string{
		"ordnet-ddo/11.html": gvelvDDO, "ordnet-ods/21.html": gvelvODS} {
		for _, root := range []string{from, to} {
			raw, err := osLes(filepath.Join(root, name))
			if err != nil || string(raw) != text {
				t.Error(root, name, err)
			}
		}
	}
	if _, ok := (article{bookDDO, "9"}).cached(); ok {
		t.Error("den øydelagde fili kom med")
	}
	s, err := sokDansk(context.Background(), "gvelv")
	if err != nil || s.Sein || len(meaningsIn(s)) != 6 {
		t.Error(err, s.Sein, meaningsIn(s))
	}
	if asked := server.take(); asked != nil {
		t.Error("henta att:", asked)
	}
	sokDansk(context.Background(), "gvåse")
	if !finstFil(filepath.Join(to, "ordnet-ddo", "12.html")) ||
		finstFil(filepath.Join(from, "ordnet-ddo", "12.html")) {
		t.Error("den nye artikkelen ligg paa feil stad")
	}
	// Neste gong er det ikkje noko aa gjera.
	if n, err := copyArticles(from, to); n != 0 || err != nil {
		t.Error(n, err)
	}
	if left, _ := filepath.Glob(filepath.Join(to, "*", ".ny-*")); left != nil {
		t.Error(left)
	}
}

// Gjeng kopieringi gale, brukar me den gamle mappa.
func TestArticlesStayWhenTheCopyFails(t *testing.T) {
	server := articleFixture(t)
	_, to := articleFolders(t)
	// Ei fil stend der den eine mappa skulde vera.
	err := os.WriteFile(filepath.Join(to, "ordnet-ods"), nil, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	openArticles()
	s, _ := sokDansk(context.Background(), "gvelv")
	if articleRoot != "" || len(meaningsIn(s)) != 6 {
		t.Error(articleRoot, meaningsIn(s))
	}
	if asked := server.take(); asked != nil {
		t.Error(asked)
	}
}

// Utan ei mappa nokon hev peikt ut, ligg artiklane der dei laag.
func TestArticlesWithoutADataFolder(t *testing.T) {
	articleFixture(t)
	openArticles()
	if articleRoot != "" {
		t.Error(articleRoot)
	}
}

// Den som spyr paa fyrehand, fær berre det som alt er henta, og fær vita at
// det vantar noko. Fyrst eit trykk hentar artikkelen.
func TestOnlyATouchFetches(t *testing.T) {
	server := articleFixture(t)
	ahead := withPrefetch(context.Background(), true)
	s, _ := sokDansk(ahead, "gvelv")
	if !s.Sein || len(laterArticles.waiting) != 0 {
		t.Error(s.Sein, laterArticles.waiting)
	}
	if asked := server.take(); asked != nil {
		t.Error(asked)
	}
	server.code = http.StatusAccepted // trykket kjem ikkje fram
	sokDansk(context.Background(), "gvelv")
	if w := laterArticles.waiting; len(w) != 2 || w[0].prefetch {
		t.Error(w)
	}
	server.take()
	// Ord paa fyrehand i ein kø fraa fyrr vert ikkje henta.
	file := filepath.Join(t.TempDir(), "later.json")
	osSkriv(file, []byte(`[{"word":"ddo/12","page":true},`+
		`{"word":"ddo/11","page":true,"prefetch":true}]`))
	q := &laterQueue{pause: laterArticles.pause, running: true,
		have: articleHave}
	q.open(file)
	var words []string
	for _, w := range q.waiting {
		words = append(words, w.word)
	}
	if !slices.Equal(words, []string{"ddo/12"}) {
		t.Error(strings.Join(words, " "))
	}
}
