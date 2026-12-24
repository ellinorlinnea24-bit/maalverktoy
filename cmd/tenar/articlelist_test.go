package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"aasen/internal/article"
)

func listArticles(t *testing.T, mux http.Handler,
	query string) []listedArticle {
	t.Helper()
	w := get(mux, "/api/v1/articles"+query)
	var l []listedArticle
	err := json.Unmarshal(w.Body.Bytes(), &l)
	if w.Code != http.StatusOK || err != nil || l == nil {
		t.Fatalf("%s: %d %v %s", query, w.Code, err, w.Body)
	}
	return l
}

// An article moves between the three lists, and can be read from the
// archive too.
func TestArticlesByStatus(t *testing.T) {
	_, mux := testReader(t)
	if l := listArticles(t, mux, ""); len(l) != 0 {
		t.Fatalf("an empty list: %+v", l)
	}
	id := saveKettle(t, mux).Id
	first := listArticles(t, mux, "?status=unread")
	if len(first) != 1 {
		t.Fatalf("unread: %+v", first)
	}
	a := first[0]
	if a.Id != id || a.Title != "The Kettle" ||
		a.Author != "Ada Example" || a.Site != "Teapot Weekly" ||
		a.URL != kettle || a.Lang != "en" || a.Minutes != 1 ||
		a.Left != 0 || a.Extent != article.Whole ||
		a.Status != article.Unread || a.Saved == "" {
		t.Errorf("%+v", a)
	}
	all := []string{article.Unread, article.Read, article.Archived}
	for _, to := range []string{article.Read, article.Read,
		article.Archived, article.Unread, article.Archived} {
		w := post(mux, "/api/v1/articles/"+id,
			`{"status":"`+to+`"}`, "")
		var got listedArticle
		err := json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != http.StatusOK || err != nil ||
			got.Id != id || got.Status != to {
			t.Fatalf("to %s: %d %s", to, w.Code, w.Body)
		}
		for _, s := range all {
			want := 0
			if s == to {
				want = 1
			}
			l := listArticles(t, mux, "?status="+s)
			if len(l) != want {
				t.Errorf("set to %s, %s has %d", to, s, len(l))
			}
		}
		if l := listArticles(t, mux, ""); len(l) != 1 ||
			l[0].Status != to {
			t.Errorf("all, after %s: %+v", to, l)
		}
	}
	w := get(mux, "/api/v1/books/"+id+".zip")
	if w.Code != http.StatusOK {
		t.Errorf("the archived text: %d", w.Code)
	}
}

func TestArticleStatusRefused(t *testing.T) {
	b, mux := testReader(t)
	path := "/api/v1/articles/" + saveKettle(t, mux).Id
	for _, c := range []struct {
		path, body, from string
		code             int
	}{
		{path, `{"status":"burnt"}`, "", http.StatusBadRequest},
		{path, `{}`, "", http.StatusBadRequest},
		{path, `{"status":`, "", http.StatusBadRequest},
		{"/api/v1/articles/art-0", `{"status":"read"}`, "",
			http.StatusNotFound},
		{path, `{"status":"read"}`, "cross-site",
			http.StatusForbidden},
	} {
		w := post(mux, c.path, c.body, c.from)
		if w.Code != c.code {
			t.Errorf("%s %s: %d, want %d", c.path, c.body, w.Code,
				c.code)
		}
		if c.from == "" &&
			!strings.Contains(w.Body.String(), `"message":"`) {
			t.Errorf("%s: no message: %s", c.body, w.Body)
		}
	}
	w := get(mux, "/api/v1/articles?status=burnt")
	if w.Code != http.StatusBadRequest {
		t.Errorf("an unknown list: %d", w.Code)
	}
	if n := len(b.articles.List(article.Unread)); n != 1 {
		t.Errorf("a refusal moved the article: %d unread", n)
	}
}

// With login on, the list wants the owner's phone token, like the rest
// of the API.
func TestArticleListWithPhoneToken(t *testing.T) {
	x := newRig(t)
	b, mux := testReader(t)
	x.g.owner = func(base) http.Handler { return mux }
	id := saveKettle(t, mux).Id
	x.in(ownerID, "Eigar", true)
	x.in(friendID, "Ven", false)
	bearer := func(account string) []string {
		token, err := x.g.access.newSession(session{
			Account: account, Phone: true})
		if err != nil {
			t.Fatal(err)
		}
		return []string{"Origin", "", "Content-Type",
			"application/json", "Authorization", "Bearer " + token}
	}
	const api, body = "/api/v1/articles", `{"status":"read"}`
	for _, c := range []struct {
		who       string
		hdr       []string
		get, post int
	}{
		{"no token", []string{"Origin", ""},
			http.StatusUnauthorized, http.StatusForbidden},
		{"wrong token", []string{"Origin", "",
			"Authorization", "Bearer nope"},
			http.StatusUnauthorized, http.StatusUnauthorized},
		{"a friend", bearer(friendID),
			http.StatusNotFound, http.StatusNotFound},
		{"the owner", bearer(ownerID),
			http.StatusOK, http.StatusOK},
	} {
		if e, _ := b.article(id); e.State.Status != article.Unread {
			t.Fatalf("before %s: %s", c.who, e.State.Status)
		}
		w := x.do("GET", api+"?status=unread", "", "", c.hdr...)
		if w.Code != c.get {
			t.Errorf("%s, GET: %d, want %d", c.who, w.Code, c.get)
		}
		w = x.do("POST", api+"/"+id, "", body, c.hdr...)
		if w.Code != c.post {
			t.Errorf("%s, POST: %d, want %d", c.who, w.Code, c.post)
		}
	}
	if e, _ := b.article(id); e.State.Status != article.Read {
		t.Errorf("the owner's phone changed nothing")
	}
}
