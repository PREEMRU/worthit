package web

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestCategoryChoiceAndStartOver(t *testing.T) {
	site, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	browser := site.browser(t)
	home := request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, home, "Что сравниваем?", `href="/c/laptop">Ноутбуки`, `href="/c/phone">Смартфоны`)
	if strings.Contains(home, "<form") {
		t.Fatal("category chooser displayed comparison forms")
	}

	const phone = "/c/phone"
	first := request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	contains(t, first, "Бюджет на смартфон", `href="/">Начать заново`)
	budget := formFrom(t, first, phone+"/budget")
	budget.Set("budget", "30000")
	request(t, browser, "POST", site.URL+phone+"/budget", budget, http.StatusSeeOther, phone)
	addFollowupOffer(t, site, browser, phone, "Pixel 8", 1)
	addFollowupOffer(t, site, browser, phone, "Galaxy S24", 2)
	pair := request(t, browser, "GET", site.URL+phone+"/compare?a=1&b=2", nil, http.StatusOK)
	contains(t, pair, `href="/">Начать заново`)

	request(t, browser, "GET", site.URL, nil, http.StatusOK)
	laptop := request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, laptop, "Бюджет на ноутбук", `href="/">Начать заново`)
	offerCount(t, laptop, 0)
	returned := request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	offerCount(t, returned, 2)
	contains(t, returned, `value="30 000"`, "Pixel 8", "Galaxy S24")
}
