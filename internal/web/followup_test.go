package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func addFollowupOffer(t *testing.T, server testSite, browser *http.Client, category, title string, id int) {
	t.Helper()
	page := request(t, browser, "GET", server.URL+category, nil, http.StatusOK)
	create := formFrom(t, page, category+"/offers")
	create.Set("title", title)
	create.Set("price", "32000")
	create.Set("condition", "used")
	create.Set("source_url", "https://example.test/private-source")
	create.Set("extra_cost", "500")
	create.Set("extra_note", "Личное пояснение к доплатам")
	request(t, browser, "POST", server.URL+category+"/offers", create, http.StatusSeeOther, fmt.Sprintf("%s#offer-%d", category, id))
}

func TestFinalistInspectionAndPriceHistory(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	browser := server.browser(t)
	const category = "/c/laptop"
	addFollowupOffer(t, server, browser, category, "Ноутбук A", 1)
	addFollowupOffer(t, server, browser, category, "Ноутбук B", 2)
	addFollowupOffer(t, server, browser, "/c/phone", "Смартфон C", 3)
	page := request(t, browser, "GET", server.URL+category, nil, http.StatusOK)
	one, two := category+"/offers/1", category+"/offers/2"
	first := formFrom(t, page, one+"/finalist")
	second := formFrom(t, page, two+"/finalist")
	request(t, browser, "POST", server.URL+one+"/finalist", first, http.StatusSeeOther, category+"#offer-1")
	request(t, browser, "POST", server.URL+one+"/finalist", first, http.StatusSeeOther, category+"#offer-1")
	conflict := request(t, browser, "POST", server.URL+two+"/finalist", second, http.StatusConflict)
	contains(t, conflict, "Финалист уже изменился", `href="#offer-1">Перейти к финалисту`)
	second = formFrom(t, conflict, two+"/finalist")
	request(t, browser, "POST", server.URL+two+"/finalist", second, http.StatusSeeOther, category+"#offer-2")
	phone := request(t, browser, "GET", server.URL+"/c/phone", nil, http.StatusOK)
	pickPhone := formFrom(t, phone, "/c/phone/offers/3/finalist")
	request(t, browser, "POST", server.URL+"/c/phone/offers/3/finalist", pickPhone, http.StatusSeeOther, "/c/phone#offer-3")

	page = request(t, browser, "GET", server.URL+category, nil, http.StatusOK)
	contains(t, page, `href="#offer-2">Перейти к финалисту`)
	if strings.Count(page, `class="finalist">Финалист`) != 1 {
		t.Fatal("expected a single finalist in the category")
	}
	note := formFrom(t, page, one+"/inspection")
	putPrice := formFrom(t, page, one+"/price")
	putPrice.Set("price", "30000")
	request(t, browser, "POST", server.URL+one+"/price", putPrice, http.StatusSeeOther, category+"#offer-1")
	request(t, browser, "POST", server.URL+one+"/price", putPrice, http.StatusSeeOther, category+"#offer-1")
	note.Set("inspection_note", "Вмятина на крышке\nUSB <проверен>")
	conflict = request(t, browser, "POST", server.URL+one+"/inspection", note, http.StatusConflict)
	contains(t, conflict, "Сверьте сохранённую заметку", "USB &lt;проверен&gt;")
	note = formFrom(t, conflict, one+"/inspection")
	note.Set("inspection_note", "Вмятина на крышке\nUSB <проверен>")
	request(t, browser, "POST", server.URL+one+"/inspection", note, http.StatusSeeOther, category+"#offer-1")
	page = request(t, browser, "GET", server.URL+category, nil, http.StatusOK)

	edit := formFrom(t, page, one+"/edit")
	edit.Set("title", "Ноутбук A уточнён")
	edit.Set("price", "29000")
	edit.Set("condition", "used")
	request(t, browser, "POST", server.URL+one+"/edit", edit, http.StatusSeeOther, category+"#offer-1")
	history := request(t, browser, "GET", server.URL+one+"/history", nil, http.StatusOK)
	contains(t, history, "Ноутбук A уточнён", "29 000 ₽", "30 000 ₽", "32 000 ₽")
	if strings.Count(history, "30 000 ₽") != 1 || strings.Index(history, "29 000 ₽") > strings.Index(history, "32 000 ₽") {
		t.Fatal("history is duplicated or out of order")
	}
	pair := request(t, browser, "GET", server.URL+category+"/compare?a=1&b=2", nil, http.StatusOK)
	contains(t, pair, "Вмятина на крышке", "USB &lt;проверен&gt;", "Финалист")
	request(t, server.browser(t), "GET", server.URL+one+"/history", nil, http.StatusNotFound)
	request(t, browser, "GET", server.URL+"/c/phone/offers/1/history", nil, http.StatusNotFound)
}

var issuedLinkPattern = regexp.MustCompile(`id="issued-link" readonly value="([^"]+)"`)

func issuedPath(t *testing.T, page string) string {
	t.Helper()
	match := issuedLinkPattern.FindStringSubmatch(page)
	if match == nil {
		t.Fatal("missing issued link")
	}
	u, err := url.Parse(match[1])
	if err != nil || u.Host == "" {
		t.Fatal("missing absolute URL")
	}
	return u.Path
}

func TestSharedPairPrivacyAndRevocation(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	owner, recipient := server.browser(t), server.browser(t)
	const category = "/c/laptop"
	addFollowupOffer(t, server, owner, category, "Ноутбук A", 1)
	addFollowupOffer(t, server, owner, category, "Ноутбук B", 2)
	addFollowupOffer(t, server, owner, category, "Третий ноутбук", 3)
	page := request(t, owner, "GET", server.URL+category, nil, http.StatusOK)
	budget := formFrom(t, page, category+"/budget")
	budget.Set("budget", "56900")
	request(t, owner, "POST", server.URL+category+"/budget", budget, http.StatusSeeOther, category)
	note := formFrom(t, page, category+"/offers/1/inspection")
	note.Set("inspection_note", "Личная заметка после осмотра")
	request(t, owner, "POST", server.URL+category+"/offers/1/inspection", note, http.StatusSeeOther, category+"#offer-1")

	const pair = category + "/compare?a=2&b=1"
	private := request(t, owner, "GET", server.URL+pair, nil, http.StatusOK)
	form := formFrom(t, private, category+"/share")
	form.Set("action", "create")
	issued := request(t, owner, "POST", server.URL+category+"/share", form, http.StatusOK)
	shared := issuedPath(t, issued)
	retry := request(t, owner, "POST", server.URL+category+"/share", form, http.StatusOK)
	if issuedPath(t, retry) != shared {
		t.Fatal("retrying the same form replaced the link")
	}
	public := request(t, recipient, "GET", server.URL+shared, nil, http.StatusOK)
	contains(t, public, "Ноутбук A", "Ноутбук B", "Только просмотр", "32 000 ₽")
	if strings.Index(public, "Ноутбук B") > strings.Index(public, "Ноутбук A") {
		t.Fatal("shared pair did not preserve the comparison order")
	}
	for _, secret := range []string{"56 900", "Третий ноутбук", "Личная заметка", "Личное пояснение", "private-source", "<form", "name=\"csrf\""} {
		if strings.Contains(public, secret) {
			t.Errorf("shared page exposed %q", secret)
		}
	}
	request(t, recipient, "POST", server.URL+shared, nil, http.StatusMethodNotAllowed)
	request(t, recipient, "GET", server.URL+pair, nil, http.StatusNotFound)
	form.Set("action", "revoke")
	request(t, owner, "POST", server.URL+category+"/share", form, http.StatusSeeOther, pair)
	request(t, recipient, "GET", server.URL+shared, nil, http.StatusNotFound)
}

func TestTransferMovesBothCategoriesOnce(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	source, destination, occupied := server.browser(t), server.browser(t), server.browser(t)
	addFollowupOffer(t, server, source, "/c/laptop", "Исходный ноутбук", 1)
	addFollowupOffer(t, server, source, "/c/phone", "Исходный смартфон", 2)
	addFollowupOffer(t, server, occupied, "/c/phone", "Свой смартфон", 3)
	start := request(t, source, "GET", server.URL+"/transfer", nil, http.StatusOK)
	form := formFrom(t, start, "/transfer")
	result := request(t, source, "POST", server.URL+"/transfer", form, http.StatusOK)
	path := issuedPath(t, result)

	preview := request(t, occupied, "GET", server.URL+path, nil, http.StatusOK)
	formOccupied := formFrom(t, preview, path)
	request(t, occupied, "POST", server.URL+path, formOccupied, http.StatusConflict)
	stillOwn := request(t, occupied, "GET", server.URL+"/c/phone", nil, http.StatusOK)
	contains(t, stillOwn, "Свой смартфон")

	preview = request(t, destination, "GET", server.URL+path, nil, http.StatusOK)
	if strings.Contains(preview, "Исходный") {
		t.Fatal("confirmation page exposed owned data")
	}
	confirm := formFrom(t, preview, path)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	originalCookies := destination.Jar.Cookies(address)
	request(t, destination, "POST", server.URL+path, confirm, http.StatusSeeOther, "/")
	phone := request(t, destination, "GET", server.URL+"/c/phone", nil, http.StatusOK)
	laptop := request(t, destination, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, phone, "Исходный смартфон")
	contains(t, laptop, "Исходный ноутбук")
	old := request(t, source, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	offerCount(t, old, 0)
	request(t, occupied, "GET", server.URL+path, nil, http.StatusNotFound)
	request(t, occupied, "POST", server.URL+path, formOccupied, http.StatusNotFound)

	// A browser can recover when the first success response did not arrive.
	destination.Jar.SetCookies(address, originalCookies)
	request(t, destination, "POST", server.URL+path, confirm, http.StatusSeeOther, "/")
}
