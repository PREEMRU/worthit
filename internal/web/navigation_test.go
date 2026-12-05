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
	contains(t, home, "Что сравниваем?", `href="/c/laptop">Сравнить ноутбуки`, `href="/c/phone">Сравнить смартфоны`)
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

	phonePage := request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	finalist := formFrom(t, phonePage, phone+"/offers/1/finalist")
	request(t, browser, "POST", site.URL+phone+"/offers/1/finalist", finalist, http.StatusSeeOther, phone+"#offer-1")
	savedHome := request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, savedHome, "Продолжить подборку", "2 варианта", "Финалист · Pixel 8")
	guestHome := request(t, site.browser(t), "GET", site.URL, nil, http.StatusOK)
	if strings.Contains(guestHome, "Продолжить подборку") || strings.Contains(guestHome, "Pixel 8") {
		t.Fatal("home exposed another visitor's collection")
	}
	laptop := request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, laptop, "Бюджет на ноутбук", `href="/">Начать заново`)
	offerCount(t, laptop, 0)
	returned := request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	offerCount(t, returned, 2)
	contains(t, returned, `value="30 000"`, "Pixel 8", "Galaxy S24")
}
