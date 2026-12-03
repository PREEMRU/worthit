package web

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNegotiationStatusFlow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comparison.sqlite")
	server, stop := openServer(t, path, false)
	browser := server.browser(t)
	const category = "/c/phone"
	const statusURL = category + "/offers/1/negotiation"
	page := request(t, browser, "GET", server.URL+category, nil, http.StatusOK)
	for i, title := range []string{"Pixel 8", "Galaxy S24"} {
		create := formFrom(t, page, category+"/offers")
		create.Set("title", title)
		create.Set("price", "32000")
		create.Set("condition", "used")
		request(t, browser, "POST", server.URL+category+"/offers", create, http.StatusSeeOther, category+"#offer-"+strconv.Itoa(i+1))
		page = request(t, browser, "GET", server.URL+category, nil, http.StatusOK)
	}
	initial := formFrom(t, page, statusURL)
	initial.Set("negotiation_status", "waiting")
	request(t, browser, "POST", server.URL+statusURL, initial, http.StatusSeeOther, category+"#offer-1")
	request(t, browser, "POST", server.URL+statusURL, initial, http.StatusSeeOther, category+"#offer-1")
	initial.Set("negotiation_status", "agreed")
	conflict := request(t, browser, "POST", server.URL+statusURL, initial, http.StatusConflict)
	contains(t, conflict, "Проверьте текущий статус", `value="waiting" selected`)
	current := formFrom(t, conflict, statusURL)
	current.Set("negotiation_status", "bad-status")
	invalid := request(t, browser, "POST", server.URL+statusURL, current, http.StatusUnprocessableEntity)
	contains(t, invalid, "Выберите статус переговоров из списка.", `value="waiting" selected`)
	current.Set("negotiation_status", "replied")
	request(t, browser, "POST", server.URL+"/c/laptop/offers/1/negotiation", current, http.StatusNotFound)
	stranger := server.browser(t)
	strangerPage := request(t, stranger, "GET", server.URL+category, nil, http.StatusOK)
	current.Set("csrf", formFrom(t, strangerPage, category+"/offers").Get("csrf"))
	request(t, stranger, "POST", server.URL+statusURL, current, http.StatusNotFound)
	current.Set("csrf", initial.Get("csrf"))
	request(t, browser, "POST", server.URL+statusURL, current, http.StatusSeeOther, category+"#offer-1")

	stop()
	restarted, _ := openServer(t, path, false)
	client := restarted.browser(t)
	client.Jar = browser.Jar
	page = request(t, client, "GET", restarted.URL+category, nil, http.StatusOK)
	contains(t, page, `value="replied" selected`)
	pair := request(t, client, "GET", restarted.URL+category+"/compare?a=1&b=2", nil, http.StatusOK)
	contains(t, pair, "Продавец ответил", "Без статуса", "32 000 ₽")
	current = formFrom(t, page, statusURL)
	current.Set("negotiation_status", "")
	request(t, client, "POST", restarted.URL+statusURL, current, http.StatusSeeOther, category+"#offer-1")
	pair = request(t, client, "GET", restarted.URL+category+"/compare?a=1&b=2", nil, http.StatusOK)
	if strings.Contains(pair, "Продавец ответил") {
		t.Fatal("cleared negotiation status remained visible")
	}
}
