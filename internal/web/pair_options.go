package web

import (
	"crypto/hmac"
	"fmt"
	"net/http"
	"strings"
	"time"

	"worthbuying/internal/compare"
)

type minimumForm struct {
	Metrics            []compare.Metric
	CSRF, Field, Input string
	Label, Error       string
	A, B               compare.Suitability
}

func newMinimumForm(category compare.Category, key string, saved *compare.Requirement, a, b compare.Offer) minimumForm {
	form := minimumForm{Metrics: compare.RequirementMetrics(category), CSRF: csrfToken(key)}
	if saved != nil {
		for _, metric := range form.Metrics {
			if metric.Key == saved.Metric {
				form.Field = metric.Key
				form.Input = metric.Format(saved.Value)
				form.Label = fmt.Sprintf("%s %s %s %s", metric.Label, metric.Direction(), form.Input, metric.Unit)
				form.A, form.B = metric.Evaluate(saved.Value, a), metric.Evaluate(saved.Value, b)
				break
			}
		}
	}
	return form
}

func (a *app) savePairMinimum(w http.ResponseWriter, r *http.Request, key string, now time.Time, pair *pairPage) int {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
		return http.StatusBadRequest
	}
	if !hmac.Equal([]byte(r.PostForm.Get("csrf")), []byte(csrfToken(key))) {
		http.Error(w, "Обновите страницу и повторите действие.", http.StatusForbidden)
		return http.StatusForbidden
	}
	var requirement *compare.Requirement
	form := &pair.Minimum
	if r.PostForm.Get("reset_minimum") != "1" {
		form.Field, form.Input = r.PostForm.Get("minimum_metric"), r.PostForm.Get("minimum_value")
		form.Error = "Выберите характеристику."
		for _, metric := range form.Metrics {
			if metric.Key != form.Field {
				continue
			}
			value, valid := metric.Parse(form.Input)
			if !valid || value == nil {
				form.Error = fmt.Sprintf("Введите значение от %d до %d.", metric.Min, metric.Max)
			} else {
				requirement = &compare.Requirement{Metric: metric.Key, Value: *value}
				form.Error = ""
			}
			break
		}
		if form.Error != "" {
			return http.StatusUnprocessableEntity
		}
	}
	if err := a.store.SetMinimum(r.Context(), ownerHash(key), now, pair.Category, requirement); err != nil {
		handlePostError(w, r, err)
		return http.StatusInternalServerError
	}
	a.issueCookie(w, r, key, now)
	http.Redirect(w, r, pair.CurrentURL()+"#pair-results", http.StatusSeeOther)
	return http.StatusSeeOther
}

type trialForm struct {
	Title, Name, Input, Error string
	compare.BargainEstimate
}

func newTrialForm(name, input string, offer compare.Offer, budget int64) trialForm {
	if offer.Condition != "used" {
		return trialForm{}
	}
	trial := trialForm{Title: offer.Title, Name: name, Input: strings.TrimSpace(input)}
	if trial.Input == "" {
		return trial
	}
	amount, ok := compare.ParseRubles(trial.Input)
	if !ok || amount > offer.Price {
		trial.Error = "Введите целую цену от 1 ₽ до цены объявления."
		return trial
	}
	trial.BargainEstimate = compare.EstimateBargain(offer, amount, budget)
	return trial
}
