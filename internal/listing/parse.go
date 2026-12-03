package listing

import (
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"worthbuying/internal/compare"
)

type Draft struct {
	Title, Price, Condition, Description string
	Specs                                map[string]string
	PhotoURLs                            []string
}

func (d Draft) HasData() bool {
	return d.Title != "" || d.Price != "" || d.Condition != "" || d.Description != "" || len(d.Specs) != 0
}

func fromHTML(reader io.Reader, host string) Draft {
	root, err := html.Parse(reader)
	if err != nil {
		return Draft{}
	}
	var products []map[string]any
	for node := range root.Descendants() {
		if node.Type != html.ElementNode || node.Data != "script" ||
			!strings.EqualFold(strings.TrimSpace(attr(node, "type")), "application/ld+json") {
			continue
		}
		var graph any
		decoder := json.NewDecoder(strings.NewReader(nodeText(node)))
		decoder.UseNumber()
		if decoder.Decode(&graph) == nil {
			products = append(products, nodes(graph, "Product")...)
		}
	}
	if len(products) == 0 {
		products = microdataProducts(root)
	}
	if len(products) != 1 {
		return Draft{}
	}
	product := products[0]
	draft := Draft{Specs: make(map[string]string)}
	draft.Title = normalize("title", asText(product["name"]))
	draft.Description = description(html.UnescapeString(asText(product["description"])))
	draft.PhotoURLs = photos(product["image"])
	offers := nodes(product["offers"], "Offer")
	if len(offers) == 1 {
		offer := offers[0]
		if strings.EqualFold(asText(offer["priceCurrency"]), "RUB") && priceAvailable(asText(offer["availability"])) {
			draft.Price = rubles(asText(offer["price"]))
		}
		draft.Condition = condition(asText(offer["itemCondition"]))
	}
	if draft.Condition == "" && len(offers) <= 1 {
		draft.Condition = condition(asText(product["itemCondition"]))
	}
	values := newValues()
	for _, prop := range nodes(product["additionalProperty"], "PropertyValue") {
		value := asText(prop["value"])
		if unit := asText(prop["unitText"]); unit != "" {
			value += " " + unit
		}
		values.add(asText(prop["name"]), value)
	}
	switch host {
	case "www.farpost.ru", "farpost.ru":
		if fullDescription := farpostFields(root, values); fullDescription != "" {
			draft.Description = description(fullDescription)
		}
	case "www.kns.ru", "kns.ru":
		knsFields(root, values)
	}
	draft.Specs = values.specs()
	// Explicit labels in the description can fill missing specs.
	for name, value := range FromText(draft.Description).Specs {
		if !values.seen[name] {
			draft.Specs[name] = value
		}
	}
	return draft
}

// Only traverse arrays and JSON-LD graph roots, so related products do not
// become candidates for the current page.
func nodes(root any, kind string) []map[string]any {
	var result []map[string]any
	switch item := root.(type) {
	case []any:
		for _, child := range item {
			result = append(result, nodes(child, kind)...)
		}
	case map[string]any:
		types, many := item["@type"].([]any)
		if !many {
			types = []any{item["@type"]}
		}
		for _, t := range types {
			if schemaTerm(asText(t)) == strings.ToLower(kind) {
				result = append(result, item)
				break
			}
		}
		result = append(result, nodes(item["@graph"], kind)...)
	}
	return result
}

func schemaTerm(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, prefix := range []string{"https://schema.org/", "http://schema.org/", "schema:"} {
		value = strings.TrimPrefix(value, prefix)
	}
	return value
}

func photos(raw any) []string {
	var urls []string
	items, many := raw.([]any)
	if !many {
		items = []any{raw}
	}
	for _, item := range items {
		address := asText(item)
		if object, ok := item.(map[string]any); ok {
			address = asText(object["contentUrl"])
			if address == "" {
				address = asText(object["url"])
			}
		}
		if validURL(address) && !slices.Contains(urls, address) {
			urls = append(urls, address)
			if len(urls) == 12 {
				break
			}
		}
	}
	return urls
}

func asText(value any) string {
	switch item := value.(type) {
	case string:
		return strings.TrimSpace(item)
	case json.Number:
		return item.String()
	case bool:
		return strconv.FormatBool(item)
	default:
		return ""
	}
}

func description(value string) string {
	// Keep the preview bounded. The HTML template escapes the text.
	runes := []rune(value)
	if len(runes) > 4000 {
		return string(runes[:4000]) + "…"
	}
	return value
}

func priceAvailable(value string) bool {
	switch schemaTerm(value) {
	case "outofstock", "soldout", "discontinued":
		return false
	default:
		return true
	}
}

func rubles(value string) string {
	value = strings.TrimSpace(value)
	if before, after, found := strings.Cut(value, "."); found && after != "" && strings.Trim(after, "0") == "" {
		value = before
	}
	if amount, ok := compare.ParseRubles(value); ok {
		return compare.Rubles(amount)
	}
	return ""
}

func condition(value string) string {
	switch schemaTerm(value) {
	case "newcondition", "новый", "новое", "новая":
		return "new"
	case "usedcondition", "б/у", "б/у устройство", "бывший в употреблении", "подержанный":
		return "used"
	default:
		return ""
	}
}

var rubleLine = regexp.MustCompile(`(?i)^([0-9][0-9 \x{00a0}\x{202f}]*)\s*(?:₽|руб\.?|rub)$`)

func FromText(body string) Draft {
	values := newValues()
	lines := strings.Split(body, "\n")
	var unlabelledPrice, copiedDescription string
	for i, line := range lines {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "•·"))
		if label, value, _ := strings.Cut(line, ":"); strings.EqualFold(strings.TrimSpace(label), "Описание") && copiedDescription == "" {
			copiedDescription = description(strings.TrimSpace(strings.Join(append([]string{value}, lines[i+1:]...), "\n")))
		}
		if label, value, ok := strings.Cut(line, ":"); ok {
			values.add(label, value)
		} else if fieldFor(line) != "" && i+1 < len(lines) && fieldFor(lines[i+1]) == "" && !strings.Contains(lines[i+1], ":") {
			values.add(line, lines[i+1])
		}
		if match := rubleLine.FindStringSubmatch(line); match != nil {
			price := rubles(match[1])
			if price != "" && unlabelledPrice == "" {
				unlabelledPrice = price
			} else if price != "" && price != unlabelledPrice {
				unlabelledPrice = "?"
			}
		}
	}
	firsts := make([]string, 0, 2)
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			firsts = append(firsts, line)
		}
		if len(firsts) == 2 {
			break
		}
	}
	// Recognize the common copied heading followed immediately by the price.
	if len(firsts) == 2 && !strings.Contains(firsts[0], ":") && fieldFor(firsts[0]) == "" &&
		rubleLine.MatchString(firsts[1]) && unlabelledPrice != "?" {
		if !values.seen["title"] {
			values.add("название", firsts[0])
		}
		if !values.seen["price"] {
			values.add("цена", firsts[1])
		}
	}
	return Draft{Title: values.data["title"], Price: values.data["price"], Condition: values.data["condition"], Description: copiedDescription, Specs: values.specs()}
}

type fields struct {
	data map[string]string
	seen map[string]bool
}

func newValues() fields {
	return fields{data: make(map[string]string), seen: make(map[string]bool)}
}

func (f fields) add(label, value string) {
	name := fieldFor(label)
	value = normalize(name, strings.TrimSpace(value))
	if value == "" {
		return
	}
	if f.seen[name] && f.data[name] != value {
		delete(f.data, name)
	} else {
		f.data[name] = value
	}
	f.seen[name] = true
}

func (f fields) specs() map[string]string {
	result := make(map[string]string)
	for name, value := range f.data {
		switch name {
		case "title", "price", "condition":
		default:
			result[name] = value
		}
	}
	return result
}

func fieldFor(label string) string {
	label = strings.Join(strings.Fields(strings.ToLower(label)), " ")
	switch label {
	case "название", "заголовок", "модель", "title", "name":
		return "title"
	case "цена", "цена объявления", "price":
		return "price"
	case "состояние", "состояние товара", "condition":
		return "condition"
	case "процессор", "модель процессора", "cpu", "processor":
		return "cpu"
	case "видеокарта", "модель видеокарты", "графический процессор", "gpu", "graphics card":
		return "gpu"
	case "оперативная память", "объём оперативной памяти", "объем оперативной памяти", "объем оперативной памяти (ram)", "объём оперативной памяти (ram)", "озу", "ram":
		return "ram_gb"
	case "память", "встроенная память", "объём ssd", "объем ssd", "объём встроенной памяти", "объем встроенной памяти", "объем постоянной памяти (rom)", "объём постоянной памяти (rom)", "объём накопителя", "объем накопителя", "объём жесткого диска", "объем жесткого диска", "накопитель", "ssd", "storage", "internal storage":
		return "storage_gb"
	case "диагональ", "диагональ экрана", "экран", "screen size", "display size":
		return "screen_hundredths"
	case "частота обновления", "частота обновления экрана", "refresh rate":
		return "refresh_hz"
	case "вес", "масса", "weight":
		return "weight_g"
	case "операционная система", "ос", "os", "operating system":
		return "os"
	case "ёмкость аккумулятора", "емкость аккумулятора", "ёмкость батареи", "емкость батареи", "battery capacity":
		return "battery_mah"
	case "состояние аккумулятора", "здоровье аккумулятора", "максимальная ёмкость аккумулятора", "максимальная емкость аккумулятора", "battery health":
		return "battery_health_pct"
	case "esim", "поддержка esim":
		return "esim"
	default:
		return ""
	}
}

var measurement = regexp.MustCompile(`^([0-9]+(?:[.,][0-9]{1,3})?)\s*(.*)$`)

func normalize(name, value string) string {
	switch name {
	case "title":
		if title, ok := compare.ParseTitle(value); ok {
			return title
		}
		return ""
	case "condition":
		return condition(value)
	case "price":
		if match := rubleLine.FindStringSubmatch(value); match != nil {
			value = match[1]
		}
		return rubles(value)
	case "cpu", "gpu":
		return value
	case "os":
		value = strings.ToLower(value)
		for _, os := range []string{"ios", "android"} {
			if value == os || strings.HasPrefix(value, os+" ") {
				return os
			}
		}
		return ""
	case "esim":
		switch strings.ToLower(value) {
		case "да", "есть", "true", "yes", "поддерживается":
			return "1"
		case "нет", "false", "no", "не поддерживается":
			return "0"
		}
		return ""
	case "":
		return ""
	}

	value = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return unicode.ToLower(r)
	}, value)
	match := measurement.FindStringSubmatch(value)
	if match == nil {
		return ""
	}
	number, unit := strings.ReplaceAll(match[1], ",", "."), strings.TrimSpace(match[2])
	scale := float64(1)
	switch name {
	case "ram_gb", "storage_gb":
		switch unit {
		case "", "гб", "gb":
		case "тб", "tb":
			scale = 1000
		case "мб", "mb":
			scale = 1.0 / 1024
		default:
			return ""
		}
	case "screen_hundredths":
		unit, _, _ = strings.Cut(unit, " (")
		if slices.Contains([]string{"", `"`, "″", "”", "дюйм", "дюйма", "дюймов", "in", "inch", "inches"}, unit) {
			return number
		}
		return ""
	case "weight_g":
		switch unit {
		case "", "г", "g":
		case "кг", "kg":
			scale = 1000
		default:
			return ""
		}
	case "refresh_hz":
		if unit != "" && unit != "гц" && unit != "hz" {
			return ""
		}
	case "battery_mah":
		if unit != "" && unit != "мач" && unit != "ма·ч" && unit != "mah" && unit != "ма⋅ч" {
			return ""
		}
	case "battery_health_pct":
		if unit != "" && unit != "%" {
			return ""
		}
	}
	amount, err := strconv.ParseFloat(number, 64)
	amount *= scale
	if err != nil || amount > 1e7 || float64(int64(amount)) != amount {
		return ""
	}
	return strconv.FormatInt(int64(amount), 10)
}
