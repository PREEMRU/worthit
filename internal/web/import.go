package web

import (
	"crypto/hmac"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"worthbuying/internal/compare"
	"worthbuying/internal/listing"
)

const maxImportText = 12000

func (a *app) importOffer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	category, ok := categoryForRequest(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// The body contains URL-encoded Unicode plus the source URL and CSRF token.
	r.Body = http.MaxBytesReader(w, r.Body, 160<<10)
	if err := r.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Текст объявления слишком большой.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
		return
	}
	key := sessionKey(r)
	if key == "" || !hmac.Equal([]byte(r.PostForm.Get("csrf")), []byte(csrfToken(key))) {
		http.Error(w, "Обновите страницу и повторите действие.", http.StatusForbidden)
		return
	}
	now := time.Now()
	comparison, err := a.store.Load(r.Context(), ownerHash(key), now, category)
	if err != nil {
		handlePostError(w, r, err)
		return
	}

	input := form{
		CreateKey:   randomKey(16),
		offerFields: offerFields{Category: category, Prefix: "add"},
	}
	address := strings.TrimSpace(r.PostForm.Get("listing_url"))
	source, valid := compare.ParseSourceURL(address)
	text := strings.TrimSpace(r.PostForm.Get("listing_text"))
	method := r.PostForm.Get("method")
	if method == "url" {
		text = ""
	}
	input.ImportURL = address
	if valid {
		input.SourceURL = source
	}
	var draft listing.Draft
	switch {
	case !valid:
		err = listing.ErrLink
	case utf8.RuneCountInString(text) > maxImportText:
		input.ImportMessage = "Скопируйте только заголовок, цену, состояние и характеристики. Текст объявления слишком большой."
	case text != "":
		input.ImportText = text
		draft = listing.FromText(text)
	case method == "text":
		input.ImportMessage = "Вставьте текст объявления, чтобы заполнить черновик."
	case address == "":
		err = listing.ErrLink
	default:
		draft, err = a.importListing(r.Context(), address)
	}
	if input.ImportMessage == "" {
		switch {
		case errors.Is(err, listing.ErrBlocked):
			input.ImportMessage = "Площадка ограничила доступ. Откройте объявление в своей вкладке и вставьте его текст ниже."
		case errors.Is(err, listing.ErrLink):
			input.ImportMessage = "Для импорта по ссылке нужен полный HTTPS-адрес публичного объявления."
		case errors.Is(err, listing.ErrBusy):
			input.ImportMessage = "Импорт занят. Повторите попытку через несколько секунд или вставьте текст объявления."
		case err != nil && !errors.Is(err, listing.ErrNoData):
			input.ImportMessage = "Страница недоступна. Проверьте ссылку или вставьте текст объявления."
		default:
			input.offerFields = importedFields(input.offerFields, draft)
			input.ImportDescription = draft.Description
			input.ImportPhotoURLs = draft.PhotoURLs
			if input.Title != "" || input.Price != "" || input.Condition != "" || len(input.SpecValues) > 0 {
				input.ImportMessage = "Черновик заполнен. Проверьте данные, дополните пустые поля и добавьте вариант в сравнение."
				render(w, http.StatusOK, category, comparison, key, input)
				return
			}
			input.ImportMessage = "Не удалось распознать поля этой категории. Вставьте заголовок, цену, состояние и характеристики или заполните форму."
		}
	}

	input.ImportFailed = true
	render(w, http.StatusUnprocessableEntity, category, comparison, key, input)
}

func importedFields(fields offerFields, draft listing.Draft) offerFields {
	fields.Title, fields.Price, fields.Condition = draft.Title, draft.Price, draft.Condition
	values := make(url.Values)
	for _, group := range specGroups(fields.Category) {
		for _, name := range group {
			if value := draft.Specs[name]; value != "" {
				values.Set(name, value)
			}
		}
	}
	if len(values) == 0 {
		return fields
	}
	fields.Errors = make(map[string]string)
	var offer compare.Offer
	fields.readSpecs(values, &offer)
	fields.SpecValues = savedSpecValues(offer)
	for name, value := range fields.SpecValues {
		if value == "" {
			delete(fields.SpecValues, name)
		}
	}
	fields.Errors = nil
	fields.ExpandSpecs = len(fields.SpecValues) > 0
	return fields
}
