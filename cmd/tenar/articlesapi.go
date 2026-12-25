package main

// Saving from outside the reader: a Safari Shortcut, or an app's share
// menu. ARTICLES.md has the steps.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"aasen/internal/article"
)

const maxPost = 14 << 20 // a whole page from the browser, at most

// ownPages turns away what other sites make the browser send. A
// Shortcut or an app is no browser and says nothing about sites.
func ownPages(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Sec-Fetch-Site") {
		case "", "none", "same-origin":
			r.Body = http.MaxBytesReader(w, r.Body, maxPost)
			h(w, r)
		default:
			http.Error(w, "wrong origin", http.StatusForbidden)
		}
	}
}

// savedAnswer is what POST /api/v1/articles answers. Message is ready
// to show to the reader as it is.
type savedAnswer struct {
	Id      string `json:"id,omitempty"`
	Title   string `json:"title,omitempty"`
	Site    string `json:"site,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Extent  string `json:"extent,omitempty"`
	New     bool   `json:"new"`
	Error   string `json:"error,omitempty"`
	Message string `json:"message"`
}

// saveFromOutside takes {url, html?} as JSON or as a form. html is the
// page as the reader's own browser has it, logged in or not.
func (b *Bibliotek) saveFromOutside(w http.ResponseWriter,
	r *http.Request) {
	var in struct {
		URL  string `json:"url"`
		HTML string `json:"html"`
	}
	kind := r.Header.Get("Content-Type")
	if strings.HasPrefix(kind, "application/json") {
		err := json.NewDecoder(r.Body).Decode(&in)
		if err != nil {
			answer(w, http.StatusBadRequest, savedAnswer{
				Error:   "invalid JSON",
				Message: "Vart ikkje lagra."})
			return
		}
	} else {
		in.URL, in.HTML = r.FormValue("url"), r.FormValue("html")
	}
	e, isNew, err := b.articles.Save(r.Context(),
		findAddress(in.URL), in.HTML)
	if err != nil {
		log.Printf("article: %v", err)
		f := saveFailure(findAddress(in.URL), err)
		answer(w, f.status, savedAnswer{Error: err.Error(),
			Message: f.Message})
		return
	}
	answer(w, http.StatusOK, savedAnswer{Id: e.Id(),
		Title: e.Title(), Site: e.Site, Minutes: e.Minutes(),
		Extent: e.Extent(), New: isNew,
		Message: savedMessage(e, isNew)})
}

func answer(w http.ResponseWriter, status int, a savedAnswer) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(a)
}

func savedMessage(e *article.Entry, isNew bool) string {
	what := "Lagra"
	if !isNew {
		what = "Låg der alt"
	}
	switch e.Extent() {
	case article.Opening:
		what += ", men berre starten"
	case article.Unsure:
		what += ", men kanskje berre starten"
	}
	return fmt.Sprintf("%s: %s · %d min", what, e.Title(),
		e.Minutes())
}

// failure says why an article was not saved, in the reader's words.
type failure struct {
	Message string
	status  int
	// Page is set when the reader's own browser can get the page, and
	// the reader can copy it from there and paste it (articles.js).
	Page, Site string
}

func saveFailure(link string, err error) failure {
	if errors.Is(err, article.ErrAddress) {
		return failure{Message: "Dette er inga nettadresse.",
			status: http.StatusBadRequest}
	}
	site := "Sida"
	u, e := article.CleanURL(link)
	if e == nil {
		site = strings.TrimPrefix(u.Hostname(), "www.")
	}
	f := failure{status: http.StatusBadGateway, Site: site}
	byBrowser := func() {
		if e == nil {
			f.Page = u.String()
		}
	}
	var got *article.StatusError
	var slow interface{ Timeout() bool }
	switch {
	case errors.Is(err, article.ErrNoText):
		f.Message = "Fann ingen artikkel på sida."
		f.status = http.StatusUnprocessableEntity
		byBrowser()
	case errors.As(err, &got) && got.Browsers:
		f.Message = site + " slepper berre inn nettlesarar."
		byBrowser()
	case errors.As(err, &got) && (got.Code == http.StatusNotFound ||
		got.Code == http.StatusGone):
		f.Message = site + " har inga slik side."
	case errors.As(err, &got):
		f.Message = fmt.Sprintf("%s svara med feil %d.", site,
			got.Code)
	case errors.As(err, &slow) && slow.Timeout():
		f.Message = site + " svara ikkje i tide."
	default:
		f.Message = "Fekk ikkje kontakt med " + site + "."
	}
	return f
}

var addressRE = regexp.MustCompile(`https?://[^\s<>"]+`)

// findAddress finds the link in what was shared: some apps send the
// title and the link as one text.
func findAddress(s string) string {
	if m := addressRE.FindString(s); m != "" {
		return m
	}
	return s
}
