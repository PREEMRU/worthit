package web

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestPCBuildAndReadyListing(t *testing.T) {
	site, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	browser := site.browser(t)
	const category = "/c/pc"
	home := request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, home, "Сравнить ПК")
	page := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "Собрать свой ПК", "Добавить готовый ПК", "Расчёт стоимости сборки")
	budget := formFrom(t, page, category+"/budget")
	budget.Set("budget", "50000")
	request(t, browser, "POST", site.URL+category+"/budget", budget, http.StatusSeeOther, category)
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, `data-build-budget="50 000"`)
	build := formFrom(t, page[strings.Index(page, "build-panel"):], category+"/offers")
	for name, value := range map[string]string{
		"title": "Рабочая сборка", "cpu": "Ryzen 5 5600", "cpu_price": "12000",
		"motherboard": "MSI B550", "motherboard_price": "8000", "ram_gb": "32",
		"ram_model": "Kingston Fury", "ram_price": "4000", "storage_gb": "1000",
		"storage_model": "WD Blue", "storage_price": "4000", "gpu": "RTX 3060",
		"gpu_price": "10000", "psu": "650 Вт", "psu_price": "4000",
		"pc_case": "Fractal", "case_price": "3000", "extra_cost": "0", "price": "1",
	} {
		build.Set(name, value)
	}
	build.Del("gpu_price")
	invalid := request(t, browser, "POST", site.URL+category+"/offers", build, http.StatusUnprocessableEntity)
	contains(t, invalid, "Укажите цену в рублях", `build-panel" open`)
	offerCount(t, invalid, 0)
	build.Set("gpu_price", "10000")
	request(t, browser, "POST", site.URL+category+"/offers", build, http.StatusSeeOther, category+"#offer-1")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "Своя сборка", "45 000 ₽", "Комплектующие и цены", "12 000 ₽", "Kingston Fury",
		"Проверка сокета и памяти", `data-state="unknown"`)
	if strings.Contains(page, `action="/c/pc/offers/1/price"`) {
		t.Fatal("builder price can be overridden without changing parts")
	}

	imported := formFrom(t, page, category+"/import")
	imported.Set("listing_text", "Готовый ПК\n52 000 ₽\nСостояние: Б/у\nПроцессор: Intel Core i5\nМатеринская плата: Gigabyte B760\nОЗУ: 16 ГБ\nНакопитель: 1 ТБ")
	imported.Set("listing_url", "https://example.test/pc")
	preview := request(t, browser, "POST", site.URL+category+"/import", imported, http.StatusOK)
	ready := formFrom(t, preview, category+"/offers")
	if ready.Get("motherboard") != "Gigabyte B760" || ready.Get("ram_gb") != "16" {
		t.Fatalf("ready PC import did not fill its specifications: %v", ready)
	}
	ready.Set("condition", "used")
	request(t, browser, "POST", site.URL+category+"/offers", ready, http.StatusSeeOther, category+"#offer-2")
	pair := request(t, browser, "GET", site.URL+category+"/compare?a=1&b=2", nil, http.StatusOK)
	contains(t, pair, "Сравнение ПК", "Рабочая сборка", "Готовый ПК", "45 000 ₽", "52 000 ₽",
		"MSI B550", "Gigabyte B760", "Kingston Fury", "Своя сборка")
	request(t, browser, "GET", site.URL+"/c/laptop/compare?a=1&b=2", nil, http.StatusNotFound)

	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	edit := formFrom(t, page, category+"/offers/1/edit")
	edit.Set("gpu_price", "11000")
	edit.Set("extra_cost", "6000")
	edit.Set("compatibility_present", "1")
	edit.Set("cpu_socket", "AM4")
	edit.Set("board_socket", "AM5")
	edit.Set("ram_type", "DDR4")
	edit.Set("board_ram_type", "DDR4")
	request(t, browser, "POST", site.URL+category+"/offers/1/edit", edit, http.StatusSeeOther, category+"#offer-1")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "Итого 52 000 ₽", "Выше бюджета на 2 000 ₽", "11 000 ₽",
		"не совпадают (AM4 и AM5)", "совпадают (DDR4)")
	legacyEdit := formFrom(t, page, category+"/offers/1/edit")
	legacyEdit.Del("compatibility_present")
	request(t, browser, "POST", site.URL+category+"/offers/1/edit", legacyEdit, http.StatusSeeOther, category+"#offer-1")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "не совпадают (AM4 и AM5)", "совпадают (DDR4)")
	invalidCompat := formFrom(t, page, category+"/offers/1/edit")
	invalidCompat.Set("cpu_socket", "unsupported")
	invalid = request(t, browser, "POST", site.URL+category+"/offers/1/edit", invalidCompat, http.StatusUnprocessableEntity)
	contains(t, invalid, "Выберите значение из списка")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	clearCompat := formFrom(t, page, category+"/offers/1/edit")
	clearCompat.Set("compatibility_present", "1")
	clearCompat.Set("cpu_socket", "AM4")
	clearCompat.Set("board_socket", "AM4")
	clearCompat.Set("ram_type", "")
	clearCompat.Set("board_ram_type", "DDR4")
	request(t, browser, "POST", site.URL+category+"/offers/1/edit", clearCompat, http.StatusSeeOther, category+"#offer-1")
	page = request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	contains(t, page, "совпадают (AM4)", `data-state="unknown"`)
	history := request(t, browser, "GET", site.URL+category+"/offers/1/history", nil, http.StatusOK)
	contains(t, history, "45 000 ₽", "46 000 ₽")
	returned := request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, returned, "Продолжить подборку", "2 варианта", `href="/c/pc"><strong>ПК`)
}
