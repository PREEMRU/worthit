package web

import (
	"context"
	"crypto/tls"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"worthbuying/internal/store"
)

func TestComparisonFlow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comparison.sqlite")
	server, stop := openServer(t, path, false)
	first := server.browser(t)
	second := server.browser(t)
	firstPage := request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	if got := request(t, first, "GET", server.URL+"/static/style.css", nil, http.StatusOK); !strings.Contains(got, ".workspace") {
		t.Fatal("embedded style sheet was not served")
	}

	budget := formFrom(t, firstPage, "/c/laptop/budget")
	budget.Set("budget", "30 000")
	request(t, first, "POST", server.URL+"/c/laptop/budget", budget, http.StatusSeeOther)

	page := request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	newOffer := formFrom(t, page, "/c/laptop/offers")
	newOffer.Set("title", "Lenovo IdeaPad")
	newOffer.Set("condition", "new")
	newOffer.Set("price", "30000")
	request(t, first, "POST", server.URL+"/c/laptop/offers", newOffer, http.StatusSeeOther, "/c/laptop#offer-1")
	request(t, first, "POST", server.URL+"/c/laptop/offers", newOffer, http.StatusSeeOther, "/c/laptop#offer-1")

	page = request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	usedOffer := formFrom(t, page, "/c/laptop/offers")
	usedOffer.Set("title", "HP Victus 15")
	usedOffer.Set("condition", "used")
	usedOffer.Set("price", "36\u202f000")
	// The repeated insert consumes an SQLite sequence value without creating a row.
	request(t, first, "POST", server.URL+"/c/laptop/offers", usedOffer, http.StatusSeeOther, "/c/laptop#offer-3")

	page = request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Lenovo IdeaPad", "HP Victus 15", "Ровно в бюджете", "Выше бюджета на 6 000 ₽", `id="offer-3"`)
	offerCount(t, page, 2)
	pricePath := offerPath(t, page, "HP Victus 15")
	edit := formFrom(t, page, pricePath)
	edit.Set("price", "29 000")
	followRedirect := *first
	followRedirect.CheckRedirect = nil
	page = request(t, &followRedirect, "POST", server.URL+pricePath, edit, http.StatusOK)
	request(t, first, "POST", server.URL+pricePath, edit, http.StatusSeeOther, "/c/laptop#offer-3")
	contains(t, page, "Ниже бюджета на 1 000 ₽")
	offerCount(t, page, 2)

	edit.Set("price", "28 000")
	conflict := request(t, first, "POST", server.URL+pricePath, edit, http.StatusConflict)
	contains(t, conflict, "в другой вкладке", `class="notice" role="alert" tabindex="-1" autofocus`)
	if got := formFrom(t, conflict, pricePath); got.Get("price") != "29 000" || got.Get("version") == edit.Get("version") {
		t.Fatal("the conflict response did not restore the current price and version")
	}
	invalid := formFrom(t, page, pricePath)
	invalid.Set("price", "0")
	message := request(t, first, "POST", server.URL+pricePath, invalid, http.StatusUnprocessableEntity)
	contains(t, message, moneyError, `value="0"`, "Ниже бюджета на 1 000 ₽")

	page = request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, `value="29 000"`, `value="30 000"`)
	staleBudget := budget
	budget = formFrom(t, page, "/c/laptop/budget")
	budget.Set("budget", "31 000")
	request(t, first, "POST", server.URL+"/c/laptop/budget", budget, http.StatusSeeOther)
	staleBudget.Set("budget", "32 000")
	conflict = request(t, first, "POST", server.URL+"/c/laptop/budget", staleBudget, http.StatusConflict)
	contains(t, conflict, `class="notice" role="alert" tabindex="-1" autofocus`)
	if got := formFrom(t, conflict, "/c/laptop/budget").Get("budget"); got != "31 000" {
		t.Fatalf("budget after conflict = %q, want current budget of 31 000", got)
	}
	page = request(t, first, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Ниже бюджета на 1 000 ₽", "Ниже бюджета на 2 000 ₽")

	otherPage := request(t, second, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	offerCount(t, otherPage, 0)
	otherBudget := formFrom(t, otherPage, "/c/laptop/budget")
	otherBudget.Set("budget", "10 000")
	request(t, second, "POST", server.URL+"/c/laptop/budget", otherBudget, http.StatusSeeOther)
	foreign := url.Values{"csrf": {otherBudget.Get("csrf")}, "version": {"2"}, "price": {"25000"}}
	request(t, second, "POST", server.URL+pricePath, foreign, http.StatusNotFound)
	foreign.Set("price", "-1")
	request(t, second, "POST", server.URL+pricePath, foreign, http.StatusNotFound)

	// A new HTTP client represents reopening the browser with its saved cookie.
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	saved := first.Jar.Cookies(address)
	if len(saved) != 1 {
		t.Fatalf("got %d saved cookies, want 1", len(saved))
	}
	stop()
	restarted, _ := openServer(t, path, false)
	reopened := restarted.browser(t)
	restartAddress, err := url.Parse(restarted.URL)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Jar.SetCookies(restartAddress, saved)
	page = request(t, reopened, "GET", restarted.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Lenovo IdeaPad", "HP Victus 15", `value="31 000"`, `value="29 000"`, `value="30 000"`)
	offerCount(t, page, 2)
	reopened.Jar.SetCookies(restartAddress, []*http.Cookie{{Name: cookieName, Path: "/", MaxAge: -1}})
	cleared := request(t, reopened, "GET", restarted.URL+"/c/laptop", nil, http.StatusOK)
	offerCount(t, cleared, 0)
	if formFrom(t, cleared, "/c/laptop/budget").Get("budget") != "" {
		t.Fatal("cleared client still sees a budget")
	}
}

func TestSessionCookieAndFormProtection(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "test.sqlite"), true)
	browser := server.browser(t)
	response, err := browser.Get(server.URL + "/c/laptop")
	if err != nil {
		t.Fatal(err)
	}
	cookies := response.Cookies()
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.MaxAge != 90*24*60*60 || cookie.Expires.IsZero() || len(decodeKey(cookie.Value, 32)) != 32 {
		t.Fatalf("unexpected cookie attributes: secure=%t httpOnly=%t maxAge=%d", cookie.Secure, cookie.HttpOnly, cookie.MaxAge)
	}
	budget := formFrom(t, string(body), "/c/laptop/budget")
	budget.Set("budget", "30000")
	req, err := http.NewRequest("POST", server.URL+"/c/laptop/budget", strings.NewReader(budget.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://example.test")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err = browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin response status = %d, want 403", response.StatusCode)
	}
	budget.Del("csrf")
	request(t, browser, "POST", server.URL+"/c/laptop/budget", budget, http.StatusForbidden)

	page := request(t, browser, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	offer := formFrom(t, page, "/c/laptop/offers")
	offer.Set("title", "Ноутбук с кавычками \"Pro\"")
	offer.Set("price", "1.5")
	offer.Set("condition", "used")
	page = request(t, browser, "POST", server.URL+"/c/laptop/offers", offer, http.StatusUnprocessableEntity)
	contains(t, page, moneyError, `value="used" required checked`,
		`autofocus aria-invalid="true" aria-describedby="add-price-error"`)
	returned := formFrom(t, page, "/c/laptop/offers")
	if returned.Get("title") != offer.Get("title") || returned.Get("price") != "1.5" ||
		returned.Get("create_key") != offer.Get("create_key") {
		t.Fatal("the validation response did not preserve the add form")
	}
}

func TestOfferFormSize(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	browser := server.browser(t)
	page := request(t, browser, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	offer := formFrom(t, page, "/c/laptop/offers")
	offer.Set("title", strings.Repeat("💻", 160))
	offer.Set("extra_note", strings.Repeat("🔋", 160))
	offer.Set("source_url", "https://example.test/"+strings.Repeat("💻", 506))
	offer.Set("price", "29000")
	offer.Set("condition", "used")
	if len(offer.Encode()) <= 8192 {
		t.Fatal("test form does not exceed the previous request limit")
	}
	request(t, browser, "POST", server.URL+"/c/laptop/offers", offer, http.StatusSeeOther, "/c/laptop#offer-1")

	page = request(t, browser, "GET", server.URL+"/c/laptop", nil, http.StatusOK)
	saved := formFrom(t, page, "/c/laptop/offers/1/edit")
	for _, field := range []string{"title", "extra_note", "source_url"} {
		if saved.Get(field) != offer.Get(field) {
			t.Errorf("%s was not saved in full", field)
		}
	}
	offer.Set("title", strings.Repeat("💻", 2000))
	request(t, browser, "POST", server.URL+"/c/laptop/offers", offer, http.StatusRequestEntityTooLarge)
}

func TestPurchaseDecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comparison.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	budget := formFrom(t, page, "/c/laptop/budget")
	budget.Set("budget", "30 000")
	request(t, browser, "POST", site.URL+"/c/laptop/budget", budget, http.StatusSeeOther)

	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	add := formFrom(t, page, "/c/laptop/offers")
	add.Set("title", "HP Victus 15")
	add.Set("condition", "used")
	add.Set("price", "29 000")
	add.Set("source_url", "https://example.test/offer?a=1&b=2")
	request(t, browser, "POST", site.URL+"/c/laptop/offers", add, http.StatusSeeOther, "/c/laptop#offer-1")
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Доплаты нужно уточнить", "Ниже бюджета на 1 000 ₽ по цене объявления",
		`href="https://example.test/offer?a=1&amp;b=2"`)
	if strings.Contains(page, "Максимум для торга") {
		t.Fatal("an offer with unknown extras has a seller limit")
	}

	pricePath := offerPath(t, page, "HP Victus 15")
	editPath := strings.TrimSuffix(pricePath, "/price") + "/edit"
	deletePath := strings.TrimSuffix(pricePath, "/price") + "/delete"
	oldDelete := formFrom(t, page, deletePath)
	edit := formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("extra_cost", "2 500")
	edit.Set("extra_note", "Замена батареи")
	edit.Set("source_url", "javascript:alert(1)")
	invalid := request(t, browser, "POST", site.URL+editPath, edit, http.StatusUnprocessableEntity)
	contains(t, invalid, "<details open>", "Введите полную ссылку", "Доплаты нужно уточнить", "Замена батареи")
	if strings.Contains(invalid, `href="javascript:`) {
		t.Fatal("an invalid source URL became a link")
	}
	edit.Set("source_url", "https://example.test/updated")
	edit.Set("title", "HP Victus 15 обновлённый")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/c/laptop#offer-1")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/c/laptop#offer-1")
	conflict := request(t, browser, "POST", site.URL+deletePath, oldDelete, http.StatusConflict)
	contains(t, conflict, "<details open>", `class="notice" role="alert" tabindex="-1" autofocus`, "Вариант уже изменился")

	stop()
	site, _ = openServer(t, path, false)
	browser.Transport = site
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "HP Victus 15 обновлённый", "Замена батареи", "Итого 31 500 ₽", "Выше бюджета на 1 500 ₽",
		"Максимум для торга — 27 500 ₽", `href="https://example.test/updated"`)
	other := site.browser(t)
	otherPage := request(t, other, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	foreign := formFrom(t, page, editPath)
	foreign.Set("condition", "used")
	foreign.Set("csrf", formFrom(t, otherPage, "/c/laptop/budget").Get("csrf"))
	request(t, other, "POST", site.URL+editPath, foreign, http.StatusNotFound)
	request(t, other, "POST", site.URL+deletePath, foreign, http.StatusNotFound)

	edit = formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("extra_cost", "30 000")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/c/laptop#offer-1")
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Доплаты исчерпывают бюджет.")
	if strings.Contains(page, "Максимум для торга") {
		t.Fatal("an offer with extras exhausting the budget has a seller limit")
	}

	edit = formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("extra_cost", "0")
	edit.Set("source_url", "")
	edit.Set("extra_note", "")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/c/laptop#offer-1")
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, page, "Доплат нет", "Итого 29 000 ₽", "Максимум для торга — 30 000 ₽")
	if strings.Contains(page, "Открыть объявление") {
		t.Fatal("the cleared link is still shown")
	}

	remove := formFrom(t, page, deletePath)
	request(t, browser, "POST", site.URL+deletePath, remove, http.StatusSeeOther, "/c/laptop#offers-heading")
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	offerCount(t, page, 0)
	add = formFrom(t, page, "/c/laptop/offers")
	add.Set("title", "Lenovo IdeaPad")
	add.Set("condition", "new")
	add.Set("price", "30000")
	request(t, browser, "POST", site.URL+"/c/laptop/offers", add, http.StatusSeeOther, "/c/laptop#offer-2")
	request(t, browser, "POST", site.URL+deletePath, remove, http.StatusNotFound)
	page = request(t, browser, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	offerCount(t, page, 1)
	contains(t, page, "Lenovo IdeaPad")
}

func TestCategoryIsolationAndLegacyForms(t *testing.T) {
	const laptop, phone = "/c/laptop", "/c/phone"
	site, _ := openServer(t, filepath.Join(t.TempDir(), "categories.sqlite"), false)
	first, second := site.browser(t), site.browser(t)
	phonePage := request(t, first, "GET", site.URL+phone, nil, http.StatusOK)
	laptopPage := request(t, first, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, phonePage, `href="/c/phone" aria-current="page"`, "Бюджет на смартфон")
	contains(t, laptopPage, `href="/c/laptop" aria-current="page"`, "Бюджет на ноутбук")
	phoneBudget := formFrom(t, phonePage, phone+"/budget")
	laptopBudget := formFrom(t, laptopPage, laptop+"/budget")
	if phoneBudget.Get("csrf") != laptopBudget.Get("csrf") ||
		phoneBudget.Get("version") != "1" || laptopBudget.Get("version") != "1" ||
		phoneBudget.Get("budget") != "" || laptopBudget.Get("budget") != "" {
		t.Fatal("the initial lists should share a session and have independent empty budgets")
	}
	laptopBudget.Set("budget", "30000")
	request(t, first, "POST", site.URL+"/budget", laptopBudget, http.StatusSeeOther, laptop)
	phoneBudget.Set("budget", "35000")
	request(t, first, "POST", site.URL+phone+"/budget", phoneBudget, http.StatusSeeOther, phone)

	// Each category has its own idempotency key namespace, even within one profile.
	key := formFrom(t, laptopPage, laptop+"/offers").Get("create_key")
	add := func(browser *http.Client, category, action, title string) {
		t.Helper()
		view := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
		input := formFrom(t, view, category+"/offers")
		input.Set("create_key", key)
		input.Set("title", title)
		input.Set("condition", "used")
		input.Set("price", "29000")
		// Follow the redirect and verify the resulting list.
		follow := *browser
		follow.CheckRedirect = nil
		result := request(t, &follow, "POST", site.URL+action, input, http.StatusOK)
		contains(t, result, title)
		offerCount(t, result, 1)
	}
	add(first, laptop, "/offers", "Первый ноутбук")
	add(first, phone, phone+"/offers", "Первый смартфон")
	add(second, laptop, laptop+"/offers", "Чужой ноутбук")
	add(second, phone, phone+"/offers", "Чужой смартфон")

	firstLaptop := request(t, first, "GET", site.URL+laptop, nil, http.StatusOK)
	firstPhone := request(t, first, "GET", site.URL+phone, nil, http.StatusOK)
	secondLaptop := request(t, second, "GET", site.URL+laptop, nil, http.StatusOK)
	secondPhone := request(t, second, "GET", site.URL+phone, nil, http.StatusOK)
	for _, list := range []struct {
		html, path, title, budget string
	}{
		{firstLaptop, laptop, "Первый ноутбук", "30 000"},
		{firstPhone, phone, "Первый смартфон", "35 000"},
		{secondLaptop, laptop, "Чужой ноутбук", ""},
		{secondPhone, phone, "Чужой смартфон", ""},
	} {
		offerCount(t, list.html, 1)
		contains(t, list.html, list.title)
		if got := formFrom(t, list.html, list.path+"/budget").Get("budget"); got != list.budget {
			t.Errorf("%s budget = %q, want %q", list.title, got, list.budget)
		}
	}

	laptopPrice := offerPath(t, firstLaptop, "Первый ноутбук")
	legacyPrice := strings.TrimPrefix(laptopPrice, laptop)
	price := formFrom(t, firstLaptop, laptopPrice)
	price.Set("price", "28000")
	request(t, first, "POST", site.URL+phone+legacyPrice, price, http.StatusNotFound)
	price.Set("price", "0")
	request(t, first, "POST", site.URL+phone+legacyPrice, price, http.StatusNotFound)
	price.Set("price", "28000")
	request(t, first, "POST", site.URL+legacyPrice, price, http.StatusSeeOther, laptop+"#offer-1")

	phonePrice := offerPath(t, firstPhone, "Первый смартфон")
	price = formFrom(t, firstPhone, phonePrice)
	price.Set("price", "26000")
	request(t, first, "POST", site.URL+strings.TrimPrefix(phonePrice, phone), price, http.StatusNotFound)
	price.Set("csrf", formFrom(t, secondPhone, phone+"/budget").Get("csrf"))
	request(t, second, "POST", site.URL+phonePrice, price, http.StatusNotFound)

	firstLaptop = request(t, first, "GET", site.URL+laptop, nil, http.StatusOK)
	legacyItem := strings.TrimSuffix(legacyPrice, "/price")
	edit := formFrom(t, firstLaptop, laptop+legacyItem+"/edit")
	edit.Set("condition", "used")
	edit.Set("title", "Ноутбук после правки")
	request(t, first, "POST", site.URL+legacyItem+"/edit", edit, http.StatusSeeOther, laptop+"#offer-1")
	firstLaptop = request(t, first, "GET", site.URL+"/c/laptop", nil, http.StatusOK)
	contains(t, firstLaptop, "Ноутбук после правки", `value="28 000"`)
	remove := formFrom(t, firstLaptop, laptop+legacyItem+"/delete")
	request(t, first, "POST", site.URL+legacyItem+"/delete", remove, http.StatusSeeOther, laptop+"#offers-heading")
	offerCount(t, request(t, first, "GET", site.URL+laptop, nil, http.StatusOK), 0)
	contains(t, request(t, first, "GET", site.URL+phone, nil, http.StatusOK),
		"Первый смартфон", `value="29 000"`, `value="35 000"`)
	request(t, first, "GET", site.URL+"/c/tablet", nil, http.StatusNotFound)
	request(t, first, "POST", site.URL+"/c/tablet/budget", laptopBudget, http.StatusNotFound)
}

func TestManualSpecificationsAndLegacyEdit(t *testing.T) {
	const addPath, editPath, pricePath = "/c/laptop/offers", "/c/laptop/offers/1/edit", "/c/laptop/offers/1/price"
	const laptopPage = "/c/laptop"
	path := filepath.Join(t.TempDir(), "specifications.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	add := formFrom(t, page, addPath)
	add.Set("title", "Ноутбук")
	add.Set("price", "29000")
	add.Set("condition", "used")
	request(t, browser, "POST", site.URL+addPath, add, http.StatusSeeOther, laptopPage+"#offer-1")

	page = request(t, browser, "GET", site.URL+laptopPage+"?specs=1", nil, http.StatusOK)
	contains(t, page, "<details open>", `id="edit-1-specs" open`)
	request(t, browser, "GET", site.URL+"/c/phone?specs=1", nil, http.StatusNotFound)
	other := site.browser(t)
	request(t, other, "GET", site.URL+laptopPage+"?specs=1", nil, http.StatusNotFound)
	edit := formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("cpu", "  Ryzen 5  ")
	edit.Set("gpu", "<Встроенная>")
	edit.Set("ram_gb", "2048")
	edit.Set("storage_gb", "131072")
	edit.Set("screen_hundredths", "15,60")
	edit.Set("refresh_hz", "1000")
	edit.Set("weight_g", "99")
	invalid := request(t, browser, "POST", site.URL+editPath, edit, http.StatusUnprocessableEntity)
	contains(t, invalid, `id="edit-1-specs" open`, `class="spec-fields" open`,
		`value="99" autofocus aria-invalid="true" aria-describedby="edit-1-weight_g-hint edit-1-weight_g-error"`, `value="  Ryzen 5  "`)
	page = request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	if got := formFrom(t, page, editPath); got.Get("cpu") != "" || got.Get("version") != "1" {
		t.Fatalf("invalid update changed the specification or version: %v", got)
	}
	edit.Set("weight_g", "100")
	edit.Set("price", "28000")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, laptopPage+"#offer-1")
	edit.Set("screen_hundredths", "15.6")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, laptopPage+"#offer-1")
	edit.Set("ram_gb", "8")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusConflict)

	stop()
	restarted, _ := openServer(t, path, false)
	browser.Transport = restarted
	page = request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	contains(t, page, "<dd>Ryzen 5</dd>", "<dd>&lt;Встроенная&gt;</dd>", "<dd>2048 ГБ</dd>")
	saved := formFrom(t, page, editPath)
	for field, want := range map[string]string{
		"version": "2", "price": "28 000", "screen_hundredths": "15,6", "weight_g": "100", "ram_gb": "2048",
	} {
		if got := saved.Get(field); got != want {
			t.Errorf("%s after restart = %q, want %q", field, got, want)
		}
	}

	// A tab opened before specifications shipped can edit the common fields.
	legacy := url.Values{
		"csrf": {saved.Get("csrf")}, "version": {saved.Get("version")},
		"title": {"После старой правки"}, "condition": {"used"}, "price": {"28000"},
	}
	request(t, browser, "POST", site.URL+"/offers/1/edit", legacy, http.StatusSeeOther, laptopPage+"#offer-1")
	legacy.Set("price", "0")
	invalid = request(t, browser, "POST", site.URL+"/offers/1/edit", legacy, http.StatusUnprocessableEntity)
	if got := formFrom(t, invalid, editPath).Get("cpu"); got != "Ryzen 5" {
		t.Errorf("legacy validation lost saved specification: %q", got)
	}
	page = request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	price := formFrom(t, page, pricePath)
	price.Set("price", "27000")
	request(t, browser, "POST", site.URL+pricePath, price, http.StatusSeeOther, laptopPage+"#offer-1")
	page = request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	saved = formFrom(t, page, editPath)
	if saved.Get("cpu") != "Ryzen 5" || saved.Get("price") != "27 000" {
		t.Fatal("quick price edit changed a saved specification or failed to update the price")
	}
	saved.Set("condition", "used")
	saved.Set("cpu", "")
	request(t, browser, "POST", site.URL+editPath, saved, http.StatusSeeOther, laptopPage+"#offer-1")
	page = request(t, browser, "GET", site.URL+laptopPage, nil, http.StatusOK)
	saved = formFrom(t, page, editPath)
	if saved.Get("cpu") != "" || saved.Get("ram_gb") != "2048" || saved.Get("version") != "5" {
		t.Fatalf("clearing CPU affected other data: %v", saved)
	}
}

func TestPhoneSpecificationsDistinguishUnknownAndNo(t *testing.T) {
	const phone, addPath, editPath = "/c/phone", "/c/phone/offers", "/c/phone/offers/1/edit"
	site, _ := openServer(t, filepath.Join(t.TempDir(), "phone-specifications.sqlite"), false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	add := formFrom(t, page, addPath)
	add.Set("title", "Смартфон")
	add.Set("condition", "used")
	add.Set("price", "34000")
	add.Set("storage_gb", "16384")
	add.Set("ram_gb", "128")
	add.Set("screen_hundredths", "6.04")
	add.Set("battery_mah", "50000")
	add.Set("battery_health_pct", "0")
	add.Set("esim", "0")
	add.Set("os", "ios")
	invalid := request(t, browser, "POST", site.URL+addPath, add, http.StatusUnprocessableEntity)
	contains(t, invalid, `id="add-specs" open`, `value="0" autofocus aria-invalid="true" aria-describedby="add-battery_health_pct-hint add-battery_health_pct-error"`)
	offerCount(t, invalid, 0)
	add.Set("battery_health_pct", "")
	request(t, browser, "POST", site.URL+addPath, add, http.StatusSeeOther, phone+"#offer-1")
	add.Set("battery_health_pct", "99")
	request(t, browser, "POST", site.URL+addPath, add, http.StatusSeeOther, phone+"#offer-1")
	page = request(t, browser, "GET", site.URL+phone+"?specs=1", nil, http.StatusOK)
	offerCount(t, page, 1)
	contains(t, page, `<option value="0" selected>Нет</option>`, `<option value="ios" selected>iOS</option>`, "<dd>6,04″</dd>")
	edit := formFrom(t, page, editPath)
	if edit.Get("battery_health_pct") != "" {
		t.Fatal("unknown battery health should stay empty")
	}
	edit.Set("condition", "used")
	edit.Set("battery_health_pct", "86")
	edit.Set("os", "ios")
	edit.Set("esim", "0")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, phone+"#offer-1")
	page = request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	contains(t, page, "<dd>86%</dd>")
	edit = formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("os", "ios")
	edit.Set("esim", "")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, phone+"#offer-1")
	page = request(t, browser, "GET", site.URL+phone, nil, http.StatusOK)
	if strings.Contains(page, `<option value="0" selected>Нет</option>`) {
		t.Fatal("cleared eSIM should be unknown")
	}
	contains(t, page, "<dd>86%</dd>", `<option value="ios" selected>iOS</option>`)
}

type testSite struct {
	URL     string
	handler http.Handler
}

func openServer(t *testing.T, path string, secure bool) (testSite, func()) {
	t.Helper()
	db, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	address := "http://comparison.test"
	if secure {
		address = "https://comparison.test"
	}
	stop := func() {
		db.Close()
	}
	t.Cleanup(stop)
	return testSite{URL: address, handler: New(db, false)}, stop
}

// RoundTrip runs the handlers in-process so these tests need no listening port.
func (s testSite) RoundTrip(req *http.Request) (*http.Response, error) {
	incoming := req.Clone(req.Context())
	if incoming.URL.Path == "" {
		incoming.URL.Path = "/"
	}
	incoming.RequestURI = req.URL.RequestURI()
	if req.URL.Scheme == "https" {
		incoming.TLS = &tls.ConnectionState{}
	}
	if incoming.Body != nil {
		defer incoming.Body.Close()
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, incoming)
	response := recorder.Result()
	response.Request = req
	return response, nil
}

func (s testSite) browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Transport: s, Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func request(t *testing.T, browser *http.Client, method, address string, values url.Values, status int, redirectTo ...string) string {
	t.Helper()
	req, err := http.NewRequest(method, address, strings.NewReader(values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s %s: got status %d, want %d", method, address, response.StatusCode, status)
	}
	if status == http.StatusSeeOther {
		want := "/c/laptop"
		if len(redirectTo) > 0 {
			want = redirectTo[0]
		}
		if got := response.Header.Get("Location"); got != want {
			t.Fatalf("redirect location = %q, want %q", got, want)
		}
	}
	return string(body)
}

var inputsPattern = regexp.MustCompile(`(?s)<input\b[^>]*\bname="([^"]+)"[^>]*\bvalue="([^"]*)"`)

func formFrom(t *testing.T, page, action string) url.Values {
	t.Helper()
	pattern := regexp.MustCompile(`(?s)<form\b[^>]*\baction="` + regexp.QuoteMeta(action) + `"[^>]*>.*?</form>`)
	body := pattern.FindString(page)
	if body == "" {
		t.Fatalf("form %s not found", action)
	}
	values := make(url.Values)
	for _, field := range inputsPattern.FindAllStringSubmatch(body, -1) {
		values.Set(field[1], html.UnescapeString(field[2]))
	}
	return values
}

var pricePathPattern = regexp.MustCompile(`/c/(?:laptop|phone)/offers/[0-9]+/price`)

func offerPath(t *testing.T, page, title string) string {
	t.Helper()
	for _, card := range strings.Split(page, `<li class="offer" id="offer-`)[1:] {
		if strings.Contains(card, "<h3>"+title+"</h3>") {
			if path := pricePathPattern.FindString(card); path != "" {
				return path
			}
		}
	}
	t.Fatalf("offer %q not found", title)
	return ""
}

func contains(t *testing.T, body string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(body, text) {
			t.Errorf("page does not contain %q", text)
		}
	}
}

func offerCount(t *testing.T, page string, want int) {
	t.Helper()
	if got := strings.Count(page, `<li class="offer" id="offer-`); got != want {
		t.Fatalf("got %d offers, want %d", got, want)
	}
}
