package listing

import (
	"maps"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestStructuredListing(t *testing.T) {
	const page = `<script type="application/ld+json">
{"@graph":[{"@type":"BreadcrumbList"},{"@type":"Product","name":"Pixel 8","description":"Состояние аккумулятора: 91%",
"offers":{"@type":"Offer","price":"30000.00","priceCurrency":"RUB","itemCondition":"https://schema.org/UsedCondition"},
"additionalProperty":[{"@type":"PropertyValue","name":"Встроенная память","value":256,"unitText":"Гб"},
{"@type":"PropertyValue","name":"Диагональ","value":"6,2″"},{"@type":"PropertyValue","name":"eSIM","value":false}]}]}
</script>`
	draft := fromHTML(strings.NewReader(page), "")
	if draft.Title != "Pixel 8" || draft.Price != "30 000" || draft.Condition != "used" ||
		draft.Description != "Состояние аккумулятора: 91%" ||
		!maps.Equal(draft.Specs, map[string]string{"storage_gb": "256", "screen_hundredths": "6.2", "esim": "0", "battery_health_pct": "91"}) {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	draft = fromHTML(strings.NewReader(strings.Replace(page, "RUB", "USD", 1)), "")
	if draft.Price != "" {
		t.Fatalf("a non-RUB price was used: %+v", draft)
	}
	draft = fromHTML(strings.NewReader(page+page), "")
	if draft.HasData() {
		t.Fatalf("ambiguous product was used: %+v", draft)
	}
}

func TestMicrodataListing(t *testing.T) {
	const page = `<div itemscope itemtype="http://schema.org/Product">
	<h1 itemprop="name">Notebook T</h1>
	<div itemscope itemtype="http://schema.org/Brand"><span itemprop="name">A brand</span></div>
	<div itemprop="offers" itemscope itemtype="https://schema.org/Offer">
		<meta itemprop="price" content="39990"><meta itemprop="priceCurrency" content="RUB">
		<link itemprop="itemCondition" href="https://schema.org/NewCondition">
	</div>
	<div itemprop="additionalProperty" itemscope itemtype="https://schema.org/PropertyValue">
		<span itemprop="name">Вес</span><span itemprop="value">1,7</span><span itemprop="unitText">кг</span>
	</div>
	</div>`
	draft := fromHTML(strings.NewReader(page), "example.com")
	if draft.Title != "Notebook T" || draft.Price != "39 990" || draft.Condition != "new" || draft.Specs["weight_g"] != "1700" {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}

func TestCopiedListingDoesNotGuessSpecs(t *testing.T) {
	const page = "Lenovo ThinkPad\n32 500 ₽\nСостояние: Б/у\nПроцессор: Intel Core i5\nОперативная память\n16 ГБ\nОЗУ: 8 ГБ\nОЗУ: 16 ГБ\nНакопитель: 1 ТБ\n• Частота обновления экрана: 60 Гц\nГород: Москва"
	draft := FromText(page)
	if draft.Title != "Lenovo ThinkPad" || draft.Price != "32 500" || draft.Condition != "used" ||
		!maps.Equal(draft.Specs, map[string]string{"cpu": "Intel Core i5", "storage_gb": "1000", "refresh_hz": "60"}) {
		t.Fatalf("unexpected draft: %+v", draft)
	}
}

func TestImportPublicHTTPSOnly(t *testing.T) {
	if !validURL("https://www.example.org/item") {
		t.Fatal("public HTTPS URL should pass syntax validation")
	}
	for _, address := range []string{
		"http://example.org/item", "https://example.org:8080/item", "https://example.org@somewhere.org/",
		"https://127.0.0.1/", "https://[::1]/", "https://localhost/", "https://host.local/",
	} {
		if validURL(address) {
			t.Errorf("accepted URL %q", address)
		}
	}
	for _, ip := range []string{
		"127.0.0.1", "169.254.169.254", "10.0.0.1", "192.168.122.185",
		"100.64.0.1", "::ffff:192.168.1.1", "::1", "fe80::1", "fd00::1", "64:ff9b::a00:1",
	} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Errorf("accepted special address %s", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		if !publicIP(netip.MustParseAddr(ip)) {
			t.Errorf("rejected public address %s", ip)
		}
	}
	req, err := http.NewRequest(http.MethodGet, "http://example.org/item", nil)
	if err != nil {
		t.Fatal(err)
	}
	if checkRedirect(req, nil) == nil {
		t.Fatal("accepted a redirect to HTTP")
	}
}
