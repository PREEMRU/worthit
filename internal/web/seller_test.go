package web

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestSellerQuestionForMissingMainSpecifications(t *testing.T) {
	tests := []struct {
		category, allMissing, missing, question string
		fields, fill                            map[string]string
	}{
		{
			category:   "/c/laptop",
			allMissing: "модель процессора, видеокарту, объём оперативной памяти, объём накопителей",
			missing:    "видеокарту, объём накопителей",
			question:   "Какой общий объём накопителей в ГБ?",
			fields:     map[string]string{"cpu": "Ryzen 5", "ram_gb": "16"},
			fill:       map[string]string{"gpu": "Встроенная", "storage_gb": "512"},
		},
		{
			category:   "/c/phone",
			allMissing: "объём встроенной памяти, объём оперативной памяти, состояние аккумулятора, диагональ экрана",
			missing:    "состояние аккумулятора, диагональ экрана",
			question:   "Какая диагональ экрана в дюймах?",
			fields:     map[string]string{"storage_gb": "128", "ram_gb": "8"},
			fill:       map[string]string{"battery_health_pct": "86", "screen_hundredths": "6,4"},
		},
	}
	for _, test := range tests {
		t.Run(test.category, func(t *testing.T) {
			site, _ := openServer(t, filepath.Join(t.TempDir(), "seller.sqlite"), false)
			browser := site.browser(t)
			const widget = `class="seller-question"`
			addPairOffer(t, site, browser, test.category,
				map[string]string{"title": "Без характеристик", "condition": "new", "price": "29000"}, "1")
			page := request(t, browser, "GET", site.URL+test.category, nil, http.StatusOK)
			contains(t, page, `<strong>Рекомендуется уточнить</strong> `+test.allMissing+".", test.question)
			editPath := test.category + "/offers/1/edit"
			edit := formFrom(t, page, editPath)
			edit.Set("condition", "new")
			for name, value := range test.fields {
				edit.Set(name, value)
			}
			request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, test.category+"#offer-1")

			complete := map[string]string{"title": "С основными характеристиками", "condition": "used", "price": "30000"}
			for name, value := range test.fields {
				complete[name] = value
			}
			for name, value := range test.fill {
				complete[name] = value
			}
			addPairOffer(t, site, browser, test.category, complete, "2")
			pair := test.category + "/compare?a=1&b=2&mode=diff"
			for _, path := range []string{test.category, pair} {
				page := request(t, browser, "GET", site.URL+path, nil, http.StatusOK)
				contains(t, page, `<strong>Рекомендуется уточнить</strong> `+test.missing+".", test.question)
				if strings.Count(page, widget) != 1 || strings.Contains(page, "Сколько ГБ оперативной памяти?") ||
					strings.Contains(page, "Сколько ГБ физической оперативной памяти?") {
					t.Errorf("%s suggested a question for a known or additional characteristic", path)
				}
			}
			page = request(t, browser, "GET", site.URL+test.category, nil, http.StatusOK)
			edit = formFrom(t, page, editPath)
			edit.Set("condition", "new")
			for name, value := range test.fill {
				edit.Set(name, value)
			}
			request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, test.category+"#offer-1")
			for _, path := range []string{test.category, pair} {
				page := request(t, browser, "GET", site.URL+path, nil, http.StatusOK)
				if strings.Contains(page, widget) {
					t.Errorf("%s still suggests a question when only additional fields are missing", path)
				}
			}
		})
	}
}
