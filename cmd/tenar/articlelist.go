package main

// The reading list as data, for the phone: the articles by status, and
// moving one from unread to read or archived. Saving is in
// articlesapi.go. ARTICLES.md has the shapes.

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"aasen/internal/article"
)

// listedArticle is an article in GET /api/v1/articles. The text itself
// is in /api/v1/books/{id}.zip, whatever the status.
type listedArticle struct {
	Id        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Site      string `json:"site"`
	URL       string `json:"url"`
	Lang      string `json:"lang"`
	Published string `json:"published"` // 2006-01-02, or ""
	Saved     string `json:"saved"`     // RFC 3339
	Minutes   int    `json:"minutes"`
	Left      int    `json:"left"` // 0: not begun
	Extent    string `json:"extent"`
	Status    string `json:"status"`
}

func (b *Bibliotek) listed(e *article.Entry) listedArticle {
	l := listedArticle{Id: e.Id(), Title: e.Title(),
		Author: e.Byline(), Site: e.Site, URL: e.URL(),
		Lang: e.Lang(), Published: e.Published,
		Saved:   e.Saved.Format(time.RFC3339),
		Minutes: e.Minutes(), Extent: e.Extent(),
		Status: e.State.Status}
	if place := b.plass.hent(e.Id()); place != nil {
		l.Left = e.MinutesLeft(place.Blokk)
	}
	return l
}

// refusal is why nothing was done: Error for whoever writes the app,
// Message ready to show to the reader.
type refusal struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func refuse(w http.ResponseWriter, status int, why, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(refusal{why, message})
}

func isStatus(s string) bool {
	return s == article.Unread || s == article.Read ||
		s == article.Archived
}

func (b *Bibliotek) articleListAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/articles", b.sendArticles)
	mux.HandleFunc("POST /api/v1/articles/{id}",
		ownPages(b.setArticleStatus))
}

// sendArticles gives the articles with ?status=, the newest first.
// Without it, all of them: unread, then read, then archived.
func (b *Bibliotek) sendArticles(w http.ResponseWriter,
	r *http.Request) {
	statuses := []string{article.Unread, article.Read, article.Archived}
	if s := r.FormValue("status"); s != "" {
		if !isStatus(s) {
			refuse(w, http.StatusBadRequest, "unknown status",
				"Fann ikkje lista.")
			return
		}
		statuses = []string{s}
	}
	out := []listedArticle{}
	for _, s := range statuses {
		for _, e := range b.articles.List(s) {
			out = append(out, b.listed(e))
		}
	}
	svarJSON(w, out)
}

// setArticleStatus takes {"status": …}. Sending the same again does no
// harm, so a phone may repeat what it is unsure of.
func (b *Bibliotek) setArticleStatus(w http.ResponseWriter,
	r *http.Request) {
	const notSaved = "Vart ikkje lagra."
	id := r.PathValue("id")
	if _, ok := b.article(id); !ok {
		refuse(w, http.StatusNotFound, "no such article", notSaved)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "invalid JSON", notSaved)
		return
	}
	if !isStatus(in.Status) {
		refuse(w, http.StatusBadRequest, "unknown status", notSaved)
		return
	}
	err := b.articles.Update(id, func(s *article.State) {
		s.Status = in.Status
	})
	if err != nil {
		log.Printf("article %s: %v", id, err)
		refuse(w, http.StatusInternalServerError, "not written",
			notSaved)
		return
	}
	e, _ := b.article(id)
	svarJSON(w, b.listed(e))
}
