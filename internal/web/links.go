package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"worthbuying/internal/compare"
	"worthbuying/internal/store"
)

func linkHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}

func linkForm(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
		return "", false
	}
	key := sessionKey(r)
	if key == "" || !hmac.Equal([]byte(r.PostForm.Get("csrf")), []byte(csrfToken(key))) {
		http.Error(w, "Обновите страницу и повторите действие.", http.StatusForbidden)
		return "", false
	}
	return key, true
}

func (a *app) absoluteLink(r *http.Request, path string) string {
	scheme := "http"
	if a.secureCookie || r.TLS != nil {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: r.Host, Path: path}).String()
}

func privateLinkKey(key, context string) string {
	mac := hmac.New(sha256.New, decodeKey(key, 32))
	mac.Write([]byte(context))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

type issuedLink struct {
	Title, Instructions, URL, Back string
}

func (a *app) sharePair(w http.ResponseWriter, r *http.Request) {
	linkHeaders(w)
	category, categoryOK := categoryForRequest(r)
	if !categoryOK {
		http.NotFound(w, r)
		return
	}
	key, ok := linkForm(w, r)
	if !ok {
		return
	}
	first, firstOK := offerID(r.PostForm.Get("a"))
	second, secondOK := offerID(r.PostForm.Get("b"))
	action := r.PostForm.Get("action")
	if !firstOK || !secondOK || first == second || (action != "create" && action != "revoke") {
		http.Error(w, "Выберите два разных варианта.", http.StatusBadRequest)
		return
	}
	create := action == "create"
	nonce := r.PostForm.Get("share_key")
	if create && decodeKey(nonce, 16) == nil {
		http.Error(w, "Обновите страницу и повторите действие.", http.StatusBadRequest)
		return
	}
	token := privateLinkKey(key, fmt.Sprintf("worthbuying/share/%d/%d/%s", first, second, nonce))
	now := time.Now()
	err := a.store.SetPairShare(r.Context(), ownerHash(key), ownerHash(token), now, category, first, second, create)
	if err != nil {
		handlePostError(w, r, err)
		return
	}
	a.issueCookie(w, r, key, now)
	back := fmt.Sprintf("%s/compare?a=%d&b=%d", categoryPath(category), first, second)
	if !create {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	renderTemplate(w, http.StatusOK, "issued-link.html", issuedLink{
		Title: "Ссылка на сравнение", Back: back, URL: a.absoluteLink(r, "/s/"+token),
		Instructions: "Ссылка действует 7 дней. Получатель увидит цены и характеристики этой пары. Отозвать ссылку можно в сравнении.",
	})
}

func (a *app) viewSharedPair(w http.ResponseWriter, r *http.Request) {
	linkHeaders(w)
	token := r.PathValue("token")
	if decodeKey(token, 32) == nil {
		http.NotFound(w, r)
		return
	}
	category, offers, err := a.store.SharedPair(r.Context(), ownerHash(token), time.Now())
	if errors.Is(err, store.ErrLink) {
		http.Error(w, "Ссылка на сравнение недоступна.", http.StatusNotFound)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	// The recipient sees the selected pair, with private fields excluded from
	// the view data even if the template is extended later.
	first, second := offers[0], offers[1]
	first.ExtraNote, second.ExtraNote = "", ""
	renderTemplate(w, http.StatusOK, "shared-pair.html", struct {
		Category               compare.Category
		TitleA, TitleB         string
		ConditionA, ConditionB string
		Deal, Specs            []compare.PairRow
	}{
		category, first.Title, second.Title, first.ConditionLabel(), second.ConditionLabel(),
		compare.DealRows(0, first, second)[:3],
		compare.SpecificationRows(category, false, first, second),
	})
}

type transferPage struct {
	CSRF, Redeem, Error, Nonce string
}

func (a *app) transferStart(w http.ResponseWriter, r *http.Request) {
	linkHeaders(w)
	if r.Method == http.MethodGet {
		key := sessionKey(r)
		if key == "" {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		renderTemplate(w, http.StatusOK, "transfer.html", transferPage{CSRF: csrfToken(key), Nonce: randomKey(16)})
		return
	}
	key, ok := linkForm(w, r)
	if !ok {
		return
	}
	nonce := r.PostForm.Get("transfer_key")
	if decodeKey(nonce, 16) == nil {
		http.Error(w, "Обновите страницу и повторите действие.", http.StatusBadRequest)
		return
	}
	token := privateLinkKey(key, "worthbuying/start-transfer/"+nonce)
	err := a.store.StartTransfer(r.Context(), ownerHash(key), ownerHash(token), time.Now())
	if errors.Is(err, store.ErrTransferEmpty) {
		renderTemplate(w, http.StatusUnprocessableEntity, "transfer.html", transferPage{
			CSRF: csrfToken(key), Nonce: nonce, Error: "Сохраните бюджет или добавьте вариант, чтобы перенести подборки.",
		})
		return
	}
	if err != nil {
		handlePostError(w, r, err)
		return
	}
	renderTemplate(w, http.StatusOK, "issued-link.html", issuedLink{
		Title: "Ссылка для переноса", Back: "/",
		URL:          a.absoluteLink(r, "/transfer/"+token),
		Instructions: "Откройте ссылку на другом устройстве в браузере с пустой подборкой и подтвердите перенос в течение 10 минут.",
	})
}

func (a *app) transferFinish(w http.ResponseWriter, r *http.Request) {
	linkHeaders(w)
	token := r.PathValue("token")
	if decodeKey(token, 32) == nil {
		http.NotFound(w, r)
		return
	}
	now := time.Now()
	if r.Method == http.MethodGet {
		a.transferPreview(w, r, token, now)
		return
	}
	key, ok := linkForm(w, r)
	if !ok {
		return
	}
	// A repeated POST with the original recipient cookie derives the same key
	// if the previous response was lost after the database commit.
	replacement := privateLinkKey(key, "worthbuying/transfer/"+token)
	err := a.store.FinishTransfer(r.Context(), ownerHash(key), ownerHash(replacement), ownerHash(token), now)
	switch {
	case errors.Is(err, store.ErrLink):
		http.Error(w, "Ссылка для переноса уже использована или срок её действия истёк.", http.StatusNotFound)
	case errors.Is(err, store.ErrTransferDestination):
		renderTemplate(w, http.StatusConflict, "transfer.html", transferPage{
			CSRF: csrfToken(key), Redeem: r.URL.Path, Error: "Откройте ссылку в браузере с пустой подборкой.",
		})
	case err != nil:
		handlePostError(w, r, err)
	default:
		a.issueCookie(w, r, replacement, now)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (a *app) transferPreview(w http.ResponseWriter, r *http.Request, token string, now time.Time) {
	available, err := a.store.TransferAvailable(r.Context(), ownerHash(token), now)
	if err != nil {
		fail(w, err)
		return
	}
	if !available {
		http.Error(w, "Ссылка для переноса уже использована или срок её действия истёк.", http.StatusNotFound)
		return
	}
	key := sessionKey(r)
	err = store.ErrSession
	if key != "" {
		_, err = a.store.Load(r.Context(), ownerHash(key), now, compare.Laptop)
	}
	if errors.Is(err, store.ErrSession) {
		key = randomKey(32)
		err = a.store.Create(r.Context(), ownerHash(key), now)
		if err == nil {
			a.issueCookie(w, r, key, now)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	renderTemplate(w, http.StatusOK, "transfer.html", transferPage{CSRF: csrfToken(key), Redeem: r.URL.Path})
}
