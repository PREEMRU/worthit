package web

import (
	"net/http"
	"time"

	"worthbuying/internal/compare"
)

type homeCollection struct {
	Title, Path, CountLabel, Finalist string
	Count                             int
}

func (a *app) chooseCategory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		return
	}
	var collections []homeCollection
	if key := sessionKey(r); key != "" {
		summaries, err := a.store.CollectionSummaries(r.Context(), ownerHash(key), time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		for _, summary := range summaries {
			title := "Ноутбуки"
			if summary.Category == compare.Phone {
				title = "Смартфоны"
			}
			collections = append(collections, homeCollection{
				Title: title, Path: categoryPath(summary.Category), Count: summary.Count,
				CountLabel: variantPlural(summary.Count), Finalist: summary.Finalist,
			})
		}
	}
	renderTemplate(w, http.StatusOK, "choose-category.html", collections)
}

func variantPlural(count int) string {
	switch {
	case count%100 >= 11 && count%100 <= 14:
		return "вариантов"
	case count%10 == 1:
		return "вариант"
	case count%10 >= 2 && count%10 <= 4:
		return "варианта"
	default:
		return "вариантов"
	}
}
