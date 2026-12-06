package web

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"worthbuying/internal/compare"
	"worthbuying/internal/listing"
	"worthbuying/internal/store"
)

//go:embed templates/*.html static/style.css static/seller-question.js static/pc-build.js
var assets embed.FS

var pageTemplate = template.Must(template.New("compare.html").Funcs(template.FuncMap{
	"negotiationOptions": compare.NegotiationOptions,
	"rubles":             compare.Rubles,
	"status":             compare.BudgetStatus,
	"inches":             compare.ScreenInches,
	"sellerQuestion":     compare.SellerQuestion,
}).ParseFS(assets, "templates/*.html"))

const (
	cookieName = "worth_buying"
	moneyError = "Введите целую сумму от 1 до 10 000 000 ₽."

	// URL encoding can triple every byte of the link, model and note.
	maxFormBytes = 16 * 1024
)

type app struct {
	store         *store.Store
	secureCookie  bool
	importListing func(context.Context, string) (listing.Draft, error)
}

type offerFields struct {
	Prefix, Title, Price, Condition, SourceURL, ExtraCost, ExtraNote string
	Errors                                                           map[string]string
	Category                                                         compare.Category
	SpecValues                                                       map[string]string
	ExpandSpecs, Build                                               bool
}

func (f offerFields) FirstError() string {
	for _, field := range []string{"title", "offerPrice", "condition", "sourceURL", "extraCost", "extraNote"} {
		if f.Errors[field] != "" {
			return field
		}
	}
	for _, group := range specGroups(f.Category) {
		for _, field := range group {
			if f.Errors[field] != "" {
				return field
			}
		}
	}
	if f.Build {
		for _, name := range []string{"cpu_socket", "board_socket", "ram_type", "board_ram_type"} {
			if f.Errors[name] != "" {
				return name
			}
		}
	}
	return ""
}

type form struct {
	offerFields
	Budget, CreateKey, EditPrice, Version                   string
	EditID, DetailsID                                       int64
	SpecsID                                                 int64
	ConflictTarget, ConflictMessage                         string
	ConflictID                                              int64
	PairChoice                                              map[int64]bool
	PairError                                               bool
	ImportURL, ImportText, ImportMessage, ImportDescription string
	ImportFailed                                            bool
	ImportPhotoURLs                                         []string
	NegotiationID                                           int64
	InspectionID                                            int64
	InspectionNote                                          string
}

type page struct {
	store.Comparison
	Category               compare.Category
	CSRF, NewKey, BuildKey string
	Form                   form
}

func (p page) CategoryPath() string {
	return categoryPath(p.Category)
}

func (p page) AddFields() offerFields {
	if p.Form.CreateKey != "" && !p.Form.Build {
		return p.Form.offerFields
	}
	return offerFields{Prefix: "add", Category: p.Category}
}

func (p page) BuildFields() offerFields {
	if p.Form.CreateKey != "" && p.Form.Build {
		return p.Form.offerFields
	}
	return offerFields{Prefix: "build", Category: compare.PC, Build: true, ExtraCost: "0"}
}

func (p page) EditFields(offer compare.Offer) offerFields {
	if p.Form.DetailsID == offer.ID {
		fields := p.Form.offerFields
		if fields.SpecValues == nil {
			fields.SpecValues = savedSpecValues(offer)
		}
		return fields
	}
	fields := offerFields{
		Prefix: "edit-" + strconv.FormatInt(offer.ID, 10), Title: offer.Title,
		Price: compare.Rubles(offer.Price), Condition: offer.Condition,
		SourceURL: offer.SourceURL, ExtraNote: offer.ExtraNote,
		Category: p.Category, SpecValues: savedSpecValues(offer),
		ExpandSpecs: p.Form.SpecsID == offer.ID, Build: offer.IsBuild(),
	}
	if offer.ExtraCost != nil {
		fields.ExtraCost = compare.Rubles(*offer.ExtraCost)
	}
	return fields
}

type action int

const (
	setBudget action = iota
	addOffer
	setPrice
	setNegotiationStatus
	setFinalist
	setInspectionNote
	editOffer
	deleteOffer
)

func New(db *store.Store, secureCookie bool) http.Handler {
	return newHandler(db, secureCookie, listing.NewClient().Fetch)
}

func newHandler(db *store.Store, secureCookie bool, importer func(context.Context, string) (listing.Draft, error)) http.Handler {
	a := &app{store: db, secureCookie: secureCookie, importListing: importer}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.chooseCategory)
	mux.HandleFunc("GET /c/{category}", a.index)
	mux.HandleFunc("GET /c/{category}/compare", a.comparePair)
	mux.HandleFunc("POST /c/{category}/compare", a.comparePair)
	mux.HandleFunc("POST /c/{category}/import", a.importOffer)
	mux.HandleFunc("POST /c/{category}/offers/{id}/negotiation", a.post(setNegotiationStatus))
	mux.HandleFunc("POST /c/{category}/offers/{id}/finalist", a.post(setFinalist))
	mux.HandleFunc("POST /c/{category}/offers/{id}/inspection", a.post(setInspectionNote))
	mux.HandleFunc("GET /c/{category}/offers/{id}/history", a.priceHistory)
	mux.HandleFunc("POST /c/{category}/share", a.sharePair)
	mux.HandleFunc("GET /s/{token}", a.viewSharedPair)
	mux.HandleFunc("GET /transfer", a.transferStart)
	mux.HandleFunc("POST /transfer", a.transferStart)
	mux.HandleFunc("GET /transfer/{token}", a.transferFinish)
	mux.HandleFunc("POST /transfer/{token}", a.transferFinish)
	mux.Handle("GET /static/style.css", http.FileServerFS(assets))
	mux.Handle("GET /static/seller-question.js", http.FileServerFS(assets))
	mux.Handle("GET /static/pc-build.js", http.FileServerFS(assets))
	for _, route := range []struct {
		path      string
		operation action
	}{
		{"/budget", setBudget},
		{"/offers", addOffer},
		{"/offers/{id}/price", setPrice},
		{"/offers/{id}/edit", editOffer},
		{"/offers/{id}/delete", deleteOffer},
	} {
		handle := a.post(route.operation)
		mux.HandleFunc("POST "+route.path, handle)
		mux.HandleFunc("POST /c/{category}"+route.path, handle)
	}
	return http.NewCrossOriginProtection().Handler(mux)
}

func categoryForRequest(r *http.Request) (compare.Category, bool) {
	switch compare.Category(r.PathValue("category")) {
	case "", compare.Laptop:
		return compare.Laptop, true
	case compare.Phone:
		return compare.Phone, true
	case compare.PC:
		return compare.PC, true
	default:
		return "", false
	}
}

func categoryPath(category compare.Category) string {
	return "/c/" + string(category)
}

func randomKey(size int) string {
	value := make([]byte, size)
	rand.Read(value)
	return base64.RawURLEncoding.EncodeToString(value)
}

func decodeKey(value string, size int) []byte {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(decoded) != size {
		return nil
	}
	return decoded
}

func sessionKey(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil || decodeKey(cookie.Value, 32) == nil {
		return ""
	}
	return cookie.Value
}

func ownerHash(key string) [32]byte {
	return sha256.Sum256(decodeKey(key, 32))
}

func csrfToken(key string) string {
	mac := hmac.New(sha256.New, decodeKey(key, 32))
	mac.Write([]byte("worthbuying/form"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *app) issueCookie(w http.ResponseWriter, r *http.Request, key string, now time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: key, Path: "/",
		HttpOnly: true, Secure: a.secureCookie || r.TLS != nil,
		SameSite: http.SameSiteLaxMode, Expires: now.Add(store.SessionLifetime).UTC(),
		MaxAge: int(store.SessionLifetime / time.Second),
	})
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	category, ok := categoryForRequest(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		return
	}
	now := time.Now()
	var input form
	query := r.URL.Query()
	if query.Has("a") || query.Has("b") || query.Has("c") {
		input.PairChoice = selectedOffers([]string{query.Get("a"), query.Get("b"), query.Get("c")})
	}
	if raw := query.Get("specs"); raw != "" {
		id, ok := offerID(raw)
		if !ok {
			http.NotFound(w, r)
			return
		}
		input.SpecsID = id
	}
	key := sessionKey(r)
	var comparison store.Comparison
	err := store.ErrSession
	if key != "" {
		comparison, err = a.store.Load(r.Context(), ownerHash(key), now, category)
	}
	if errors.Is(err, store.ErrSession) {
		if input.SpecsID != 0 {
			http.NotFound(w, r)
			return
		}
		key = randomKey(32)
		err = a.store.Create(r.Context(), ownerHash(key), now)
		if err == nil {
			comparison = store.Comparison{Version: 1}
			a.issueCookie(w, r, key, now)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	if _, found := findOffer(comparison, input.SpecsID); input.SpecsID != 0 && !found {
		http.NotFound(w, r)
		return
	}
	render(w, http.StatusOK, category, comparison, key, input)
}

func (a *app) post(operation action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		category, ok := categoryForRequest(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
		if err := r.ParseForm(); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "Форма слишком большая.", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "Не удалось прочитать форму.", http.StatusBadRequest)
			}
			return
		}
		key := sessionKey(r)
		if key == "" || !hmac.Equal([]byte(r.PostForm.Get("csrf")), []byte(csrfToken(key))) {
			http.Error(w, "Обновите страницу и повторите действие.", http.StatusForbidden)
			return
		}

		now := time.Now()
		hash := ownerHash(key)
		var input form
		var amount, version int64
		var offer compare.Offer
		var negotiation compare.NegotiationStatus
		var id, previousFinalist int64
		var finalist bool
		value := r.PostForm.Get
		input.Errors = make(map[string]string)
		if operation == addOffer {
			input.CreateKey = value("create_key")
			if decodeKey(input.CreateKey, 16) == nil {
				http.Error(w, "Обновите страницу и повторите действие.", http.StatusBadRequest)
				return
			}
		}
		if operation != addOffer {
			input.Version = value("version")
			var err error
			version, err = strconv.ParseInt(input.Version, 10, 64)
			if operation != setFinalist && (err != nil || version < 1) {
				http.Error(w, "Обновите страницу и повторите действие.", http.StatusBadRequest)
				return
			}
			if operation != setBudget {
				var ok bool
				id, ok = offerID(r.PathValue("id"))
				if !ok {
					http.NotFound(w, r)
					return
				}
			}
		}
		switch operation {
		case addOffer, editOffer:
			input.Category = category
			input.Prefix = "add"
			if operation == editOffer {
				input.Prefix = "edit-" + strconv.FormatInt(id, 10)
				input.DetailsID = id
			}
			input.Title, input.Price, input.Condition = value("title"), value("price"), value("condition")
			input.SourceURL, input.ExtraCost, input.ExtraNote = value("source_url"), value("extra_cost"), value("extra_note")
			input.Build = category == compare.PC && value("own_build") == "1"
			if input.Build {
				if operation == addOffer {
					input.Prefix = "build"
				}
				build := input.readBuild(r.PostForm)
				offer = parseOffer(input.offerFields)
				offer.PC = build
			} else {
				offer = parseOffer(input.offerFields)
				input.readSpecs(r.PostForm, &offer)
			}
			offer.ID, offer.Version = id, version
		case setFinalist:
			previous, err := strconv.ParseInt(value("previous_finalist"), 10, 64)
			selected := value("finalist")
			if err != nil || previous < 0 || (selected != "1" && selected != "0") {
				http.Error(w, "Обновите страницу и повторите действие.", http.StatusBadRequest)
				return
			}
			previousFinalist, finalist = previous, selected == "1"
		case setInspectionNote:
			input.InspectionID = id
			note, valid := parseInspectionNote(value("inspection_note"))
			input.InspectionNote = note
			if !valid || !r.PostForm.Has("inspection_note") {
				input.Errors["inspection_note"] = "Введите до 1000 символов обычного текста."
			}
		case setNegotiationStatus:
			negotiation = compare.NegotiationStatus(value("negotiation_status"))
			if !r.PostForm.Has("negotiation_status") || negotiation.Label() == "" {
				input.NegotiationID = id
				input.Errors["negotiation_status"] = "Выберите статус переговоров из списка."
			}
		case setBudget, setPrice:
			field := "budget"
			if operation == setPrice {
				field = "price"
				input.EditID, input.EditPrice = id, value(field)
			} else {
				input.Budget = value(field)
			}
			var valid bool
			amount, valid = compare.ParseRubles(value(field))
			if !valid {
				input.Errors[field] = moneyError
			}
		}

		if len(input.Errors) > 0 {
			a.rerender(w, r, key, now, category, id, http.StatusUnprocessableEntity, input)
			return
		}
		var err error
		switch operation {
		case setBudget:
			err = a.store.SetBudget(r.Context(), hash, now, category, amount, version)
		case addOffer:
			id, err = a.store.AddOffer(r.Context(), hash, now, category, offer, input.CreateKey)
		case setPrice:
			err = a.store.SetPrice(r.Context(), hash, now, category, id, amount, version)
		case setFinalist:
			err = a.store.SetFinalist(r.Context(), hash, now, category, id, previousFinalist, finalist)
		case setInspectionNote:
			err = a.store.SetInspectionNote(r.Context(), hash, now, category, id, input.InspectionNote, version)
		case setNegotiationStatus:
			err = a.store.SetNegotiationStatus(r.Context(), hash, now, category, id, negotiation, version)
		case editOffer:
			err = a.store.EditOffer(r.Context(), hash, now, category, offer)
		case deleteOffer:
			err = a.store.DeleteOffer(r.Context(), hash, now, category, id, version)
		}
		switch {
		case err == nil:
			a.issueCookie(w, r, key, now)
			destination := categoryPath(category)
			switch operation {
			case addOffer, setPrice, editOffer, setNegotiationStatus, setFinalist, setInspectionNote:
				destination += "#offer-" + strconv.FormatInt(id, 10)
			case deleteOffer:
				destination += "#offers-heading"
			}
			http.Redirect(w, r, destination, http.StatusSeeOther)
		case errors.Is(err, store.ErrStale):
			conflict := form{
				ConflictID:      id,
				ConflictMessage: "Сумма уже изменилась в другой вкладке. Проверьте сохранённое значение и повторите правку.",
			}
			switch operation {
			case setBudget:
				conflict.ConflictTarget = "budget"
			case setPrice:
				conflict.ConflictTarget = "price"
			case setFinalist:
				conflict.ConflictTarget = "finalist"
				conflict.ConflictMessage = "Финалист уже изменился в другой вкладке. Проверьте текущую отметку."
			case setInspectionNote:
				conflict.ConflictTarget = "inspection"
				conflict.ConflictMessage = "Вариант уже изменился в другой вкладке. Сверьте сохранённую заметку со своим черновиком."
				conflict.InspectionID, conflict.InspectionNote = id, input.InspectionNote
			case setNegotiationStatus:
				conflict.ConflictTarget = "negotiation"
				conflict.ConflictMessage = "Вариант уже изменился в другой вкладке. Проверьте текущий статус и повторите действие."
			case editOffer, deleteOffer:
				conflict.ConflictTarget = "details"
				conflict.ConflictMessage = "Вариант уже изменился в другой вкладке. Проверьте сохранённые данные и повторите действие."
			}
			a.rerender(w, r, key, now, category, id, http.StatusConflict, conflict)
		default:
			handlePostError(w, r, err)
		}
	}
}

func parseOffer(input offerFields) compare.Offer {
	fieldErrors := input.Errors
	title, titleOK := compare.ParseTitle(input.Title)
	if !titleOK {
		fieldErrors["title"] = "Введите название модели длиной от 1 до 160 символов."
	}
	price, priceOK := compare.ParseRubles(input.Price)
	if !priceOK {
		fieldErrors["offerPrice"] = moneyError
	}
	if input.Condition != "new" && input.Condition != "used" {
		fieldErrors["condition"] = "Выберите состояние устройства."
	}
	sourceURL, urlOK := compare.ParseSourceURL(input.SourceURL)
	if !urlOK {
		fieldErrors["sourceURL"] = "Введите полную ссылку, начинающуюся с http:// или https://."
	}
	extraCost, costOK := compare.ParseExtraCost(input.ExtraCost)
	if !costOK {
		fieldErrors["extraCost"] = "Введите целую сумму от 0 до 10 000 000 ₽ или оставьте поле пустым."
	}
	extraNote, noteOK := compare.ParseExtraNote(input.ExtraNote)
	if !noteOK {
		fieldErrors["extraNote"] = "Введите пояснение длиной до 160 символов."
	}
	return compare.Offer{Title: title, Price: price, Condition: input.Condition,
		SourceURL: sourceURL, ExtraCost: extraCost, ExtraNote: extraNote}
}

func (a *app) rerender(w http.ResponseWriter, r *http.Request, key string, now time.Time, category compare.Category, id int64, status int, input form) {
	comparison, err := a.store.Load(r.Context(), ownerHash(key), now, category)
	if err != nil {
		handlePostError(w, r, err)
		return
	}
	if _, found := findOffer(comparison, id); id != 0 && !found {
		http.NotFound(w, r)
		return
	}
	render(w, status, category, comparison, key, input)
}

func findOffer(comparison store.Comparison, id int64) (compare.Offer, bool) {
	for _, offer := range comparison.Offers {
		if offer.ID == id {
			return offer, true
		}
	}
	return compare.Offer{}, false
}

func handlePostError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrOffer):
		http.NotFound(w, r)
	case errors.Is(err, store.ErrSession):
		http.Error(w, "Срок доступа истёк. Откройте главную страницу.", http.StatusForbidden)
	default:
		fail(w, err)
	}
}

func fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "Не удалось обработать запрос. Попробуйте ещё раз.", http.StatusInternalServerError)
}

func render(w http.ResponseWriter, status int, category compare.Category, comparison store.Comparison, key string, input form) {
	addKey := input.CreateKey
	if addKey == "" {
		addKey = randomKey(16)
	}
	var output bytes.Buffer
	data := page{Comparison: comparison, Category: category, CSRF: csrfToken(key), NewKey: addKey, Form: input}
	if category == compare.PC {
		data.BuildKey = randomKey(16)
		if input.Build && input.CreateKey != "" {
			data.BuildKey, data.NewKey = input.CreateKey, randomKey(16)
		}
	}
	if err := pageTemplate.Execute(&output, data); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(output.Bytes())
}
