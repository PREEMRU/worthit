package web

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"worthbuying/internal/listing"
	"worthbuying/internal/store"
)

func TestListingImportPopulatesDraftBeforeSave(t *testing.T) {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "comparison.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const source = "https://www.example.org/phone"
	calls := 0
	site := testSite{URL: "http://comparison.test", handler: newHandler(db, false, func(_ context.Context, address string) (listing.Draft, error) {
		calls++
		if address != source {
			t.Fatalf("unexpected fetch URL %q", address)
		}
		return listing.Draft{
			Title: "Pixel 8", Price: "24 000", Condition: "used", Description: "<script>description</script>",
			Specs: map[string]string{"storage_gb": "128", "battery_health_pct": "999", "cpu": "irrelevant"},
		}, nil
	})}
	browser := site.browser(t)
	const category = "/c/phone"
	initial := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	form := formFrom(t, initial, category+"/import")
	form.Set("listing_url", source)
	request(t, site.browser(t), "POST", site.URL+category+"/import", form, http.StatusForbidden)

	preview := request(t, browser, "POST", site.URL+category+"/import", form, http.StatusOK)
	if calls != 1 {
		t.Fatalf("fetch called %d times", calls)
	}
	offerCount(t, preview, 0)
	contains(t, preview, "Черновик заполнен", "&lt;script&gt;description&lt;/script&gt;")
	offer := formFrom(t, preview, category+"/offers")
	for name, want := range map[string]string{"title": "Pixel 8", "price": "24 000", "source_url": source, "storage_gb": "128", "battery_health_pct": "", "cpu": ""} {
		if got := offer.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	offer.Set("condition", "used")
	request(t, browser, "POST", site.URL+category+"/offers", offer, http.StatusSeeOther, category+"#offer-1")
	page := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	offerCount(t, page, 1)
	contains(t, page, "Pixel 8", "128 ГБ")
}

func TestListingImportFallbackKeepsSource(t *testing.T) {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "comparison.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	site := testSite{URL: "http://comparison.test", handler: newHandler(db, false, func(context.Context, string) (listing.Draft, error) {
		return listing.Draft{}, listing.ErrBlocked
	})}
	browser := site.browser(t)
	const category = "/c/laptop"
	const source = "https://www.example.org/laptop"
	initial := request(t, browser, "GET", site.URL+category, nil, http.StatusOK)
	form := formFrom(t, initial, category+"/import")
	form.Set("listing_url", source)
	failed := request(t, browser, "POST", site.URL+category+"/import", form, http.StatusUnprocessableEntity)
	contains(t, failed, "Площадка ограничила доступ")
	if got := formFrom(t, failed, category+"/offers").Get("source_url"); got != source {
		t.Fatalf("source after failed import is %q", got)
	}
	form.Set("listing_text", "Название: ThinkPad T480\nЦена: 25000 ₽\nСостояние: Б/у\nОЗУ — 16 ГБ; ПЗУ — 512 ГБ SSD")
	preview := request(t, browser, "POST", site.URL+category+"/import", form, http.StatusOK)
	offer := formFrom(t, preview, category+"/offers")
	if offer.Get("source_url") != source || offer.Get("ram_gb") != "16" || offer.Get("storage_gb") != "512" || offer.Get("title") != "ThinkPad T480" {
		t.Fatal("pasted listing did not populate the draft")
	}
	offerCount(t, preview, 0)

	phonePage := request(t, browser, "GET", site.URL+"/c/phone", nil, http.StatusOK)
	phoneForm := formFrom(t, phonePage, "/c/phone/import")
	phoneForm.Set("listing_text", "Pixel 8\n25 000 ₽\nСостояние: Б/у\nОЗУ/ПЗУ: 8/128 ГБ")
	phonePreview := request(t, browser, "POST", site.URL+"/c/phone/import", phoneForm, http.StatusOK)
	phoneOffer := formFrom(t, phonePreview, "/c/phone/offers")
	if phoneOffer.Get("ram_gb") != "8" || phoneOffer.Get("storage_gb") != "128" {
		t.Fatal("paired capacities did not populate both phone fields")
	}
	offerCount(t, phonePreview, 0)
}
