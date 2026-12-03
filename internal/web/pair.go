package web

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"worthbuying/internal/compare"
	"worthbuying/internal/store"
)

type pairPage struct {
	Category        compare.Category
	Budget          int64
	A, B            compare.Offer
	Deal, Specs     []compare.PairRow
	DifferencesOnly bool
	Minimum         minimumForm
	TrialA, TrialB  trialForm
	ShareActive     bool
	ShareKey        string
}

func (p pairPage) CategoryPath() string {
	return categoryPath(p.Category)
}

func (p pairPage) pairQuery() string {
	return fmt.Sprintf("a=%d&b=%d", p.A.ID, p.B.ID)
}

func (p pairPage) PairURL() string {
	address := p.CategoryPath() + "/compare?" + p.pairQuery()
	for _, trial := range []trialForm{p.TrialA, p.TrialB} {
		if trial.Input != "" {
			address += "&" + trial.Name + "=" + url.QueryEscape(trial.Input)
		}
	}
	return address
}

func (p pairPage) CurrentURL() string {
	if p.DifferencesOnly {
		return p.PairURL() + "&mode=diff"
	}
	return p.PairURL()
}

func (p pairPage) ChooseURL() string {
	return p.CategoryPath() + "?" + p.pairQuery() + "#offers-heading"
}

func (p pairPage) SpecsURL(id int64) string {
	return fmt.Sprintf("%s?specs=%d&%s#edit-%d-specs", p.CategoryPath(), id, p.pairQuery(), id)
}

func (a *app) comparePair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	category, ok := categoryForRequest(r)
	key := sessionKey(r)
	if !ok || key == "" {
		http.NotFound(w, r)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "Не удалось прочитать параметры сравнения.", http.StatusBadRequest)
		return
	}
	mode := query.Get("mode")
	if mode != "" && mode != "all" && mode != "diff" {
		http.Error(w, "Неизвестный режим сравнения.", http.StatusBadRequest)
		return
	}
	now := time.Now()
	comparison, err := a.store.Load(r.Context(), ownerHash(key), now, category)
	if errors.Is(err, store.ErrSession) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}

	ids := query["pick"]
	fromPicker := query.Has("pick")
	if !fromPicker && len(query["a"]) == 1 && len(query["b"]) == 1 {
		ids = []string{query.Get("a"), query.Get("b")}
	}
	invalidChoice := func() {
		render(w, http.StatusUnprocessableEntity, category, comparison, key,
			form{PairChoice: selectedOffers(ids), PairError: true})
	}
	if len(ids) != 2 {
		invalidChoice()
		return
	}
	first, firstOK := offerID(ids[0])
	second, secondOK := offerID(ids[1])
	if !firstOK || !secondOK {
		invalidChoice()
		return
	}
	offerA, foundA := findOffer(comparison, first)
	offerB, foundB := findOffer(comparison, second)
	if !foundA || !foundB {
		http.NotFound(w, r)
		return
	}
	if first == second {
		invalidChoice()
		return
	}

	pair := pairPage{Category: category, Budget: comparison.Budget, A: offerA, B: offerB, DifferencesOnly: mode == "diff"}
	if fromPicker {
		http.Redirect(w, r, pair.CurrentURL(), http.StatusSeeOther)
		return
	}
	pair.ShareActive, err = a.store.PairShareActive(r.Context(), now, pair.A.ID, pair.B.ID)
	if err != nil {
		fail(w, err)
		return
	}
	pair.ShareKey = randomKey(16)
	pair.Minimum = newMinimumForm(category, key, comparison.Minimum, offerA, offerB)
	pair.TrialA = newTrialForm("trial_a", query.Get("trial_a"), offerA, pair.Budget)
	pair.TrialB = newTrialForm("trial_b", query.Get("trial_b"), offerB, pair.Budget)
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = a.savePairMinimum(w, r, key, now, &pair)
		if status != http.StatusUnprocessableEntity {
			return
		}
	}
	pair.Deal = compare.DealRows(pair.Budget, pair.A, pair.B)
	pair.Specs = compare.SpecificationRows(pair.Category, pair.A, pair.B, pair.DifferencesOnly)
	var output bytes.Buffer
	if err := pageTemplate.ExecuteTemplate(&output, "pair.html", pair); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(output.Bytes())
}

func selectedOffers(ids []string) map[int64]bool {
	if len(ids) == 0 {
		return nil
	}
	selected := make(map[int64]bool, len(ids))
	for _, raw := range ids {
		if id, ok := offerID(raw); ok {
			selected[id] = true
		}
	}
	return selected
}

func offerID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0
}
