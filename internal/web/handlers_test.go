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
	firstPage := request(t, first, "GET", server.URL, nil, http.StatusOK)
	if got := request(t, first, "GET", server.URL+"/static/style.css", nil, http.StatusOK); !strings.Contains(got, ".workspace") {
		t.Fatal("embedded style sheet was not served")
	}

	budget := formFrom(t, firstPage, "/budget")
	budget.Set("budget", "30 000")
	request(t, first, "POST", server.URL+"/budget", budget, http.StatusSeeOther)

	page := request(t, first, "GET", server.URL, nil, http.StatusOK)
	newOffer := formFrom(t, page, "/offers")
	newOffer.Set("title", "Lenovo IdeaPad")
	newOffer.Set("condition", "new")
	newOffer.Set("price", "30000")
	request(t, first, "POST", server.URL+"/offers", newOffer, http.StatusSeeOther, "/#offer-1")
	request(t, first, "POST", server.URL+"/offers", newOffer, http.StatusSeeOther, "/#offer-1")

	page = request(t, first, "GET", server.URL, nil, http.StatusOK)
	usedOffer := formFrom(t, page, "/offers")
	usedOffer.Set("title", "HP Victus 15")
	usedOffer.Set("condition", "used")
	usedOffer.Set("price", "36\u202f000")
	// The repeated insert consumes an SQLite sequence value without creating a row.
	request(t, first, "POST", server.URL+"/offers", usedOffer, http.StatusSeeOther, "/#offer-3")

	page = request(t, first, "GET", server.URL, nil, http.StatusOK)
	contains(t, page, "Lenovo IdeaPad", "HP Victus 15", "Ровно в бюджете", "Выше бюджета на 6 000 ₽", `id="offer-3"`)
	offerCount(t, page, 2)
	pricePath := offerPath(t, page, "HP Victus 15")
	edit := formFrom(t, page, pricePath)
	edit.Set("price", "29 000")
	followRedirect := *first
	followRedirect.CheckRedirect = nil
	page = request(t, &followRedirect, "POST", server.URL+pricePath, edit, http.StatusOK)
	request(t, first, "POST", server.URL+pricePath, edit, http.StatusSeeOther, "/#offer-3")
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

	page = request(t, first, "GET", server.URL, nil, http.StatusOK)
	contains(t, page, `value="29 000"`, `value="30 000"`)
	staleBudget := budget
	budget = formFrom(t, page, "/budget")
	budget.Set("budget", "31 000")
	request(t, first, "POST", server.URL+"/budget", budget, http.StatusSeeOther)
	staleBudget.Set("budget", "32 000")
	conflict = request(t, first, "POST", server.URL+"/budget", staleBudget, http.StatusConflict)
	contains(t, conflict, `class="notice" role="alert" tabindex="-1" autofocus`)
	if got := formFrom(t, conflict, "/budget").Get("budget"); got != "31 000" {
		t.Fatalf("budget after conflict = %q, want current budget of 31 000", got)
	}
	page = request(t, first, "GET", server.URL, nil, http.StatusOK)
	contains(t, page, "Ниже бюджета на 1 000 ₽", "Ниже бюджета на 2 000 ₽")

	otherPage := request(t, second, "GET", server.URL, nil, http.StatusOK)
	offerCount(t, otherPage, 0)
	otherBudget := formFrom(t, otherPage, "/budget")
	otherBudget.Set("budget", "10 000")
	request(t, second, "POST", server.URL+"/budget", otherBudget, http.StatusSeeOther)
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
	page = request(t, reopened, "GET", restarted.URL, nil, http.StatusOK)
	contains(t, page, "Lenovo IdeaPad", "HP Victus 15", `value="31 000"`, `value="29 000"`, `value="30 000"`)
	offerCount(t, page, 2)
	reopened.Jar.SetCookies(restartAddress, []*http.Cookie{{Name: cookieName, Path: "/", MaxAge: -1}})
	cleared := request(t, reopened, "GET", restarted.URL, nil, http.StatusOK)
	offerCount(t, cleared, 0)
	if formFrom(t, cleared, "/budget").Get("budget") != "" {
		t.Fatal("cleared client still sees a budget")
	}
}

func TestSessionCookieAndFormProtection(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "test.sqlite"), true)
	browser := server.browser(t)
	response, err := browser.Get(server.URL)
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
	budget := formFrom(t, string(body), "/budget")
	budget.Set("budget", "30000")
	req, err := http.NewRequest("POST", server.URL+"/budget", strings.NewReader(budget.Encode()))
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
	request(t, browser, "POST", server.URL+"/budget", budget, http.StatusForbidden)

	page := request(t, browser, "GET", server.URL, nil, http.StatusOK)
	offer := formFrom(t, page, "/offers")
	offer.Set("title", "Ноутбук с кавычками \"Pro\"")
	offer.Set("price", "1.5")
	offer.Set("condition", "used")
	page = request(t, browser, "POST", server.URL+"/offers", offer, http.StatusUnprocessableEntity)
	contains(t, page, moneyError, `value="used" required checked`,
		`autofocus aria-invalid="true" aria-describedby="add-price-error"`)
	returned := formFrom(t, page, "/offers")
	if returned.Get("title") != offer.Get("title") || returned.Get("price") != "1.5" ||
		returned.Get("create_key") != offer.Get("create_key") {
		t.Fatal("the validation response did not preserve the add form")
	}
}

func TestOfferFormSize(t *testing.T) {
	server, _ := openServer(t, filepath.Join(t.TempDir(), "comparison.sqlite"), false)
	browser := server.browser(t)
	page := request(t, browser, "GET", server.URL, nil, http.StatusOK)
	offer := formFrom(t, page, "/offers")
	offer.Set("title", strings.Repeat("💻", 160))
	offer.Set("extra_note", strings.Repeat("🔋", 160))
	offer.Set("source_url", "https://example.test/"+strings.Repeat("💻", 506))
	offer.Set("price", "29000")
	offer.Set("condition", "used")
	if len(offer.Encode()) <= 8192 {
		t.Fatal("test form does not exceed the previous request limit")
	}
	request(t, browser, "POST", server.URL+"/offers", offer, http.StatusSeeOther, "/#offer-1")

	page = request(t, browser, "GET", server.URL, nil, http.StatusOK)
	saved := formFrom(t, page, "/offers/1/edit")
	for _, field := range []string{"title", "extra_note", "source_url"} {
		if saved.Get(field) != offer.Get(field) {
			t.Errorf("%s was not saved in full", field)
		}
	}
	offer.Set("title", strings.Repeat("💻", 2000))
	request(t, browser, "POST", server.URL+"/offers", offer, http.StatusRequestEntityTooLarge)
}

func TestPurchaseDecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "comparison.sqlite")
	site, stop := openServer(t, path, false)
	browser := site.browser(t)
	page := request(t, browser, "GET", site.URL, nil, http.StatusOK)
	budget := formFrom(t, page, "/budget")
	budget.Set("budget", "30 000")
	request(t, browser, "POST", site.URL+"/budget", budget, http.StatusSeeOther)

	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	add := formFrom(t, page, "/offers")
	add.Set("title", "HP Victus 15")
	add.Set("condition", "used")
	add.Set("price", "29 000")
	add.Set("source_url", "https://example.test/offer?a=1&b=2")
	request(t, browser, "POST", site.URL+"/offers", add, http.StatusSeeOther, "/#offer-1")
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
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
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/#offer-1")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/#offer-1")
	conflict := request(t, browser, "POST", site.URL+deletePath, oldDelete, http.StatusConflict)
	contains(t, conflict, "<details open>", `class="notice" role="alert" tabindex="-1" autofocus`, "Вариант уже изменился")

	stop()
	site, _ = openServer(t, path, false)
	browser.Transport = site
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, page, "HP Victus 15 обновлённый", "Замена батареи", "Итого 31 500 ₽", "Выше бюджета на 1 500 ₽",
		"Максимум для торга — 27 500 ₽", `href="https://example.test/updated"`)
	other := site.browser(t)
	otherPage := request(t, other, "GET", site.URL, nil, http.StatusOK)
	foreign := formFrom(t, page, editPath)
	foreign.Set("condition", "used")
	foreign.Set("csrf", formFrom(t, otherPage, "/budget").Get("csrf"))
	request(t, other, "POST", site.URL+editPath, foreign, http.StatusNotFound)
	request(t, other, "POST", site.URL+deletePath, foreign, http.StatusNotFound)

	edit = formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("extra_cost", "30 000")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/#offer-1")
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, page, "Доплаты исчерпывают бюджет.")
	if strings.Contains(page, "Максимум для торга") {
		t.Fatal("an offer with extras exhausting the budget has a seller limit")
	}

	edit = formFrom(t, page, editPath)
	edit.Set("condition", "used")
	edit.Set("extra_cost", "0")
	edit.Set("source_url", "")
	edit.Set("extra_note", "")
	request(t, browser, "POST", site.URL+editPath, edit, http.StatusSeeOther, "/#offer-1")
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	contains(t, page, "Доплат нет", "Итого 29 000 ₽", "Максимум для торга — 30 000 ₽")
	if strings.Contains(page, "Открыть объявление") {
		t.Fatal("the cleared link is still shown")
	}

	remove := formFrom(t, page, deletePath)
	request(t, browser, "POST", site.URL+deletePath, remove, http.StatusSeeOther, "/#offers-heading")
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	offerCount(t, page, 0)
	add = formFrom(t, page, "/offers")
	add.Set("title", "Lenovo IdeaPad")
	add.Set("condition", "new")
	add.Set("price", "30000")
	request(t, browser, "POST", site.URL+"/offers", add, http.StatusSeeOther, "/#offer-2")
	request(t, browser, "POST", site.URL+deletePath, remove, http.StatusNotFound)
	page = request(t, browser, "GET", site.URL, nil, http.StatusOK)
	offerCount(t, page, 1)
	contains(t, page, "Lenovo IdeaPad")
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
		want := "/"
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

var pricePathPattern = regexp.MustCompile(`/offers/[0-9]+/price`)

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
