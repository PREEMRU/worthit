package web

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaptopPairFromLegacyList(t *testing.T) {
	const category = "/c/laptop"
	const pair = category + "/compare?a=1&b=2"
	path := filepath.Join(t.TempDir(), "laptop-pair.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	budget := formFrom(t, page, category+"/budget")
	budget.Set("budget", "30000")
	request(t, browser, "POST", site.URL+"/budget", budget, http.StatusSeeOther, category)
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Ноутбук A", "price": "30000", "condition": "new", "extra_cost": "0",
		"cpu": "Core i3-1115G4", "gpu": "Встроенная", "ram_gb": "8", "storage_gb": "512", "weight_g": "1650",
	}, "1")
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "HP Victus 15", "price": "29000", "condition": "used", "extra_cost": "2500", "extra_note": "За зарядку",
		"cpu": "Ryzen 5 5600H", "gpu": "RTX 3050", "ram_gb": "16", "storage_gb": "512", "source_url": "https://example.test/offer",
	}, "2")
	list := request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	selection := formFrom(t, list, category+"/compare")
	if selection.Get("a") != "1" || selection.Get("b") != "2" {
		t.Fatalf("two-offer shortcut selected %v", selection)
	}
	full := request(t, browser, "GET", site.URL+pair, nil, http.StatusOK)
	contains(t, full, "Ноутбук A", "HP Victus 15", "30 000 ₽", "31 500 ₽", "−1 500 ₽", "27 500 ₽",
		"За зарядку", "512 ГБ", "RTX 3050", "1650 г", "Уточнить", "Не указано",
		`href="/c/laptop/compare?a=1&amp;b=2&amp;mode=diff"`, `href="https://example.test/offer"`)
	diff := request(t, browser, "GET", site.URL+pair+"&mode=diff", nil, http.StatusOK)
	contains(t, diff, "Различаются", "Уточнить", "31 500 ₽", "Масса ноутбука")
	_, table, _ := strings.Cut(diff, `<table class="pair-table"`)
	if strings.Contains(table, "Объём накопителей") || strings.Contains(table, "Диагональ") {
		t.Fatal("differences include an equal or entirely unknown specification")
	}

	pricePath := offerPath(t, list, "HP Victus 15")
	price := formFrom(t, list, pricePath)
	price.Set("price", "27500")
	request(t, browser, "POST", site.URL+pricePath, price, http.StatusSeeOther, category+"#offer-2")
	stop()
	restarted, _ := openServer(t, path, false)
	browser.Transport = restarted
	diff = request(t, browser, "GET", restarted.URL+pair+"&mode=diff", nil, http.StatusOK)
	contains(t, diff, "30 000 ₽", "27 500 ₽", "Ryzen 5 5600H", "RTX 3050")
	if strings.Contains(diff, "31 500 ₽") {
		t.Fatal("pair still shows the previous total after price change and restart")
	}
}

func TestPhonePairSelectionAndUnknownCosts(t *testing.T) {
	const category = "/c/phone"
	const endpoint = category + "/compare"
	const pair = endpoint + "?a=1&b=2"
	path := filepath.Join(t.TempDir(), "phone-pair.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	if strings.Contains(page, "Сравнить 2") {
		t.Fatal("empty list exposes a comparison button")
	}
	budget := formFrom(t, page, category+"/budget")
	budget.Set("budget", "35000")
	request(t, browser, "POST", site.URL+category+"/budget", budget, http.StatusSeeOther, category)
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Смартфон A", "price": "34000", "condition": "new", "extra_cost": "0",
		"storage_gb": "128", "ram_gb": "8", "screen_hundredths": "6,4",
	}, "1")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "Добавьте ещё один вариант")
	if strings.Contains(page, "Сравнить 2") {
		t.Fatal("a single offer exposes a comparison button")
	}
	request(t, browser, "GET", site.URL+endpoint+"?a=1&b=1", nil, http.StatusUnprocessableEntity)
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Смартфон Б", "price": "30500", "condition": "used", "extra_cost": "1500",
		"extra_note": "Доставка и кабель", "storage_gb": "256", "screen_hundredths": "6,1",
	}, "2")
	full := request(t, browser, "GET", site.URL+pair, nil, http.StatusOK)
	contains(t, full, "34 000 ₽", "32 000 ₽", "3 000 ₽", "33 500 ₽", "Доставка и кабель",
		"128 ГБ", "256 ГБ", "6,4″", "6,1″")
	page = request(t, browser, "GET", site.URL+category+"?specs=2&a=1&b=2", nil, http.StatusOK)
	edit := formFrom(t, page, category+"/offers/2/edit")
	edit.Set("condition", "used")
	edit.Set("battery_health_pct", "86")
	request(t, browser, "POST", site.URL+category+"/offers/2/edit", edit, http.StatusSeeOther, category+"#offer-2")
	stop()
	site, _ = openServer(t, path, false)
	browser.Transport = site
	diff := request(t, browser, "GET", site.URL+pair+"&mode=diff", nil, http.StatusOK)
	contains(t, diff, "Состояние аккумулятора", "86%", "Не указано", "Уточнить", "32 000 ₽")

	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Смартфон В", "price": "29000", "condition": "used", "refresh_hz": "120",
	}, "3")
	page = request(t, browser, "GET", site.URL+category+"?a=1&b=2", nil, http.StatusOK)
	contains(t, page, `name="pick" value="1" form="pair-picker" aria-label="В сравнение: Смартфон A" checked`,
		`name="pick" value="2" form="pair-picker" aria-label="В сравнение: Смартфон Б" checked`)
	invalid := request(t, browser, "GET", site.URL+endpoint+"?pick=1&pick=2&pick=3&pick=4", nil, http.StatusUnprocessableEntity)
	contains(t, invalid, "Выберите два или три разных варианта", `name="pick" value="3" form="pair-picker" aria-label="В сравнение: Смартфон В" checked`)
	trio := endpoint + "?a=1&b=2&c=3"
	request(t, browser, "GET", site.URL+endpoint+"?pick=1&pick=2&pick=3", nil, http.StatusSeeOther, trio)
	three := request(t, browser, "GET", site.URL+trio+"&mode=diff&trial_c=26000", nil, http.StatusOK)
	contains(t, three, "Смартфон A", "Смартфон Б", "Смартфон В", "29 000 ₽", "Частота экрана", "120 Гц",
		`colspan="3"`, `name="trial_c" inputmode="numeric" value="26000"`,
		`href="/c/phone?a=1&amp;b=2&amp;c=3#offers-heading"`)
	request(t, browser, "GET", site.URL+endpoint+"?a=1&b=2&c=2", nil, http.StatusUnprocessableEntity)
	minimum := formFrom(t, three, strings.ReplaceAll(trio+"&trial_c=26000&mode=diff", "&", "&amp;"))
	minimum.Set("minimum_metric", "storage")
	minimum.Set("minimum_value", "256")
	request(t, browser, "POST", site.URL+trio+"&trial_c=26000&mode=diff", minimum, http.StatusSeeOther, trio+"&trial_c=26000&mode=diff#pair-results")
	three = request(t, browser, "GET", site.URL+trio, nil, http.StatusOK)
	contains(t, three, "Не подходит · 128 ГБ", "Подходит · 256 ГБ", `class="minimum-status unknown">Уточнить`)
	request(t, browser, "GET", site.URL+endpoint+"?pick=1&pick=3", nil, http.StatusSeeOther, endpoint+"?a=1&b=3")
	changed := request(t, browser, "GET", site.URL+endpoint+"?a=1&b=3", nil, http.StatusOK)
	contains(t, changed, "Смартфон В", "Предварительная цена", "Уточнить доплаты",
		`href="/c/phone?a=1&amp;b=3#offers-heading"`, `href="/c/phone?specs=3&amp;a=1&amp;b=3#edit-3-specs"`)
	if strings.Contains(changed, "Смартфон Б") {
		t.Fatal("changed pair still contains the previous offer")
	}

	addPairOffer(t, site, browser, "/c/laptop", map[string]string{
		"title": "Ноутбук", "price": "30000", "condition": "new",
	}, "4")
	request(t, browser, "GET", site.URL+endpoint+"?a=1&b=4", nil, http.StatusNotFound)
	request(t, browser, "GET", site.URL+endpoint+"?a=1&b=2&c=4", nil, http.StatusNotFound)
	other := site.browser(t)
	request(t, other, "GET", site.URL+category, nil, http.StatusOK)
	request(t, other, "GET", site.URL+pair, nil, http.StatusNotFound)
	request(t, browser, "GET", site.URL+pair+"&mode=other", nil, http.StatusBadRequest)
}

func addPairOffer(t *testing.T, site testSite, browser *http.Client, category string, values map[string]string, id string) {
	t.Helper()
	page := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	input := formFrom(t, page, category+"/offers")
	for field, value := range values {
		input.Set(field, value)
	}
	request(t, browser, "POST", site.URL+category+"/offers", input, http.StatusSeeOther, category+"#offer-"+id)
}
