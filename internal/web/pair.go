package web

import (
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
	Category                 compare.Category
	Budget                   int64
	Columns                  []comparisonColumn
	Deal, Specs              []compare.PairRow
	DifferencesOnly          bool
	Minimum                  minimumForm
	HasTrial, HasNegotiation bool
	ShareActive              bool
	ShareKey                 string
}

type comparisonColumn struct {
	compare.Offer
	Param, Letter string
	Trial         trialForm
	Minimum       compare.Suitability
}

var comparisonParams = [...]string{"a", "b", "c"}
var comparisonLetters = [...]string{"А", "Б", "В"}

func (p pairPage) CategoryPath() string {
	return categoryPath(p.Category)
}

func (p pairPage) pairQuery() string {
	query := make(url.Values, len(p.Columns))
	for _, column := range p.Columns {
		query.Set(column.Param, strconv.FormatInt(column.ID, 10))
	}
	return query.Encode()
}

func (p pairPage) PairURL() string {
	address := p.CategoryPath() + "/compare?" + p.pairQuery()
	for _, column := range p.Columns {
		trial := column.Trial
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
	if !fromPicker && len(query["a"]) == 1 && len(query["b"]) == 1 && len(query["c"]) <= 1 {
		ids = []string{query.Get("a"), query.Get("b")}
		ids = append(ids, query["c"]...)
	}
	invalidChoice := func() {
		render(w, http.StatusUnprocessableEntity, category, comparison, key,
			form{PairChoice: selectedOffers(ids), PairError: true})
	}
	if len(ids) < 2 || len(ids) > len(comparisonParams) {
		invalidChoice()
		return
	}
	pair := pairPage{Category: category, Budget: comparison.Budget, DifferencesOnly: mode == "diff"}
	offers := make([]compare.Offer, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for i, raw := range ids {
		id, valid := offerID(raw)
		if !valid || seen[id] {
			invalidChoice()
			return
		}
		offer, found := findOffer(comparison, id)
		if !found {
			http.NotFound(w, r)
			return
		}
		seen[id] = true
		offers = append(offers, offer)
		pair.Columns = append(pair.Columns, comparisonColumn{Offer: offer, Param: comparisonParams[i], Letter: comparisonLetters[i]})
	}
	if fromPicker {
		http.Redirect(w, r, pair.CurrentURL(), http.StatusSeeOther)
		return
	}
	if len(offers) == 2 {
		pair.ShareActive, err = a.store.PairShareActive(r.Context(), now, offers[0].ID, offers[1].ID)
		if err != nil {
			fail(w, err)
			return
		}
		pair.ShareKey = randomKey(16)
	}
	pair.Minimum = newMinimumForm(category, key, comparison.Minimum)
	for i := range pair.Columns {
		column := &pair.Columns[i]
		name := "trial_" + column.Param
		column.Trial = newTrialForm(name, query.Get(name), column.Offer, pair.Budget)
		pair.HasTrial = pair.HasTrial || column.Trial.Name != ""
		pair.HasNegotiation = pair.HasNegotiation || column.NegotiationStatus != ""
		if metric := pair.Minimum.Metric; metric != nil {
			column.Minimum = metric.Evaluate(comparison.Minimum.Value, column.Offer)
		}
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = a.savePairMinimum(w, r, key, now, &pair)
		if status != http.StatusUnprocessableEntity {
			return
		}
	}
	pair.Deal = compare.DealRows(pair.Budget, offers...)
	pair.Specs = compare.SpecificationRows(pair.Category, pair.DifferencesOnly, offers...)
	renderTemplate(w, status, "pair.html", pair)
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
