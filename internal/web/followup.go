package web

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"worthbuying/internal/store"
)

func (p page) FinalistID() int64 {
	for _, offer := range p.Offers {
		if offer.Finalist {
			return offer.ID
		}
	}
	return 0
}

const inspectionLimit = 1000

func parseInspectionNote(raw string) (string, bool) {
	note := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	return note, utf8.ValidString(note) && utf8.RuneCountInString(note) <= inspectionLimit &&
		strings.IndexFunc(note, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) < 0
}

func (a *app) priceHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	category, categoryOK := categoryForRequest(r)
	id, idOK := offerID(r.PathValue("id"))
	key := sessionKey(r)
	if !categoryOK || !idOK || key == "" {
		http.NotFound(w, r)
		return
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		var ok bool
		if before, ok = offerID(raw); !ok {
			http.NotFound(w, r)
			return
		}
	}

	title, records, err := a.store.PriceHistory(r.Context(), ownerHash(key), time.Now(), category, id, before)
	switch {
	case errors.Is(err, store.ErrSession), errors.Is(err, store.ErrOffer):
		http.NotFound(w, r)
		return
	case err != nil:
		fail(w, err)
		return
	}
	back := fmt.Sprintf("%s#offer-%d", categoryPath(category), id)
	var next string
	if len(records) > store.PricePageSize {
		records = records[:store.PricePageSize]
		next = fmt.Sprintf("%s/offers/%d/history?before=%d", categoryPath(category), id, records[len(records)-1].ID)
	}
	renderTemplate(w, http.StatusOK, "history.html", struct {
		Title, Back, Next string
		Records           []store.PriceRecord
	}{title, back, next, records})
}

func renderTemplate(w http.ResponseWriter, status int, name string, data any) {
	var output bytes.Buffer
	if err := pageTemplate.ExecuteTemplate(&output, name, data); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(output.Bytes())
}
