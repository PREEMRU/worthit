package web

import (
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestMinimumAndTrialPrice(t *testing.T) {
	const category = "/c/phone"
	const pair = category + "/compare?a=1&b=2&mode=diff"
	path := filepath.Join(t.TempDir(), "pair-options.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Новый смартфон", "price": "30000", "condition": "new", "storage_gb": "128",
	}, "1")
	addPairOffer(t, site, browser, category, map[string]string{
		"title": "Б/у смартфон", "price": "30000", "condition": "used", "extra_cost": "1500",
	}, "2")
	page := request(t, browser, "GET", site.URL+pair, nil, http.StatusOK)
	form := url.Values{
		"csrf": {formFrom(t, page, html.EscapeString(pair)).Get("csrf")}, "minimum_metric": {"storage"}, "minimum_value": {"256"},
	}
	request(t, browser, "POST", site.URL+pair, form, http.StatusSeeOther, pair+"#pair-results")
	page = request(t, browser, "GET", site.URL+pair+"&trial_a=29900&trial_b=27000", nil, http.StatusOK)
	contains(t, page, "Не подходит · 128 ГБ", `class="minimum-status unknown">Уточнить`,
		"Встроенная память от 256 ГБ", "Ориентировочная вероятность согласия · ≈ 70%",
		"итог с доплатами 28 500 ₽", "Цена объявления")
	if strings.Contains(page, `name="trial_a"`) {
		t.Fatal("new offers expose a trial price")
	}
	bad := request(t, browser, "GET", site.URL+pair+"&trial_b=31000", nil, http.StatusOK)
	contains(t, bad, "Введите целую цену от 1 ₽ до цены объявления.")
	if strings.Contains(bad, "Ориентировочная вероятность согласия ·") {
		t.Fatal("invalid trial price produced an estimate")
	}
	form.Set("minimum_value", "16385")
	bad = request(t, browser, "POST", site.URL+pair, form, http.StatusUnprocessableEntity)
	contains(t, bad, "Введите значение от 1 до 16384.", `value="16385"`, "Не подходит · 128 ГБ")
	form.Set("minimum_value", "512")
	form.Del("csrf")
	request(t, browser, "POST", site.URL+pair, form, http.StatusForbidden)

	stop()
	restarted, _ := openServer(t, path, false)
	browser.Transport = restarted
	page = request(t, browser, "GET", restarted.URL+pair, nil, http.StatusOK)
	contains(t, page, "Встроенная память от 256 ГБ", "Не подходит · 128 ГБ")
	if strings.Contains(page, "28 500 ₽") {
		t.Fatal("trial result was stored")
	}
	list := request(t, browser, "GET", restarted.URL+category, nil, http.StatusOK)
	if got := formFrom(t, list, category+"/offers/2/price").Get("price"); got != "30 000" {
		t.Fatalf("stored price changed to %q", got)
	}
	set := url.Values{"csrf": {formFrom(t, page, html.EscapeString(pair)).Get("csrf")}, "reset_minimum": {"1"}}
	request(t, browser, "POST", restarted.URL+pair, set, http.StatusSeeOther, pair+"#pair-results")
	page = request(t, browser, "GET", restarted.URL+pair, nil, http.StatusOK)
	if strings.Contains(page, "Не подходит ·") || strings.Contains(page, "Встроенная память от 256 ГБ") {
		t.Fatal("reset did not remove the minimum")
	}
}
