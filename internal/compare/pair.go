package compare

import (
	"strconv"
	"strings"
)

type Value struct {
	Text string
	Note string
}

type PairRow struct {
	Label, Hint string
	A, B        Value
	Mark        string
}

func DealRows(budget int64, a, b Offer) []PairRow {
	return []PairRow{
		{Label: "Цена объявления", A: price(a), B: price(b)},
		{Label: "Обязательные доплаты", A: extras(a), B: extras(b)},
		{Label: "Итого", A: dealTotal(a), B: dealTotal(b)},
		{Label: "Остаток бюджета", A: remaining(budget, a), B: remaining(budget, b)},
		{Label: "Предел цены продавцу", A: sellerLimit(budget, a), B: sellerLimit(budget, b)},
	}
}

func money(amount int64) string {
	if amount < 0 {
		return "−" + Rubles(-amount) + " ₽"
	}
	return Rubles(amount) + " ₽"
}

func price(offer Offer) Value {
	value := Value{Text: money(offer.Price)}
	if offer.ExtraCost == nil {
		value.Note = "Предварительная цена"
	}
	return value
}

func extras(offer Offer) Value {
	if offer.ExtraCost == nil {
		return Value{Text: "Не указаны", Note: offer.ExtraNote}
	}
	return Value{Text: money(*offer.ExtraCost), Note: offer.ExtraNote}
}

func dealTotal(offer Offer) Value {
	if offer.ExtraCost == nil {
		return Value{Text: "Уточнить доплаты"}
	}
	return Value{Text: money(offer.Total())}
}

func remaining(budget int64, offer Offer) Value {
	switch {
	case budget == 0:
		return Value{Text: "Бюджет не задан"}
	case offer.ExtraCost == nil:
		return Value{Text: "Уточнить доплаты"}
	default:
		return Value{Text: money(budget - offer.Total())}
	}
}

func sellerLimit(budget int64, offer Offer) Value {
	switch {
	case budget == 0:
		return Value{Text: "Бюджет не задан"}
	case offer.ExtraCost == nil:
		return Value{Text: "Уточнить доплаты"}
	case offer.SellerLimit(budget) <= 0:
		return Value{Text: "Доплаты исчерпывают бюджет"}
	default:
		return Value{Text: money(offer.SellerLimit(budget))}
	}
}

func SpecificationRows(category Category, a, b Offer, differencesOnly bool) []PairRow {
	var rows []PairRow
	if category == Phone {
		rows = phoneRows(a.Phone, b.Phone)
	} else {
		rows = laptopRows(a.Laptop, b.Laptop)
	}
	if differencesOnly {
		differences := rows[:0]
		for _, row := range rows {
			if row.Mark != "" {
				differences = append(differences, row)
			}
		}
		return differences
	}
	return rows
}

func laptopRows(a, b *LaptopSpecs) []PairRow {
	if a == nil {
		a = &LaptopSpecs{}
	}
	if b == nil {
		b = &LaptopSpecs{}
	}
	return []PairRow{
		specRow("Процессор", "", a.CPU, b.CPU),
		specRow("Видеокарта", "Для игр полезно уточнить точную модель видеокарты.", a.GPU, b.GPU),
		specRow("Оперативная память", "", units(a.RAMGB, " ГБ"), units(b.RAMGB, " ГБ")),
		specRow("Объём накопителей", "", units(a.StorageGB, " ГБ"), units(b.StorageGB, " ГБ")),
		specRow("Диагональ", "", diagonal(a.ScreenHundredths), diagonal(b.ScreenHundredths)),
		specRow("Частота экрана", "", units(a.RefreshHz, " Гц"), units(b.RefreshHz, " Гц")),
		specRow("Масса ноутбука", "Ноутбук меньшей массы удобнее носить каждый день.", units(a.WeightG, " г"), units(b.WeightG, " г")),
	}
}

func phoneRows(a, b *PhoneSpecs) []PairRow {
	if a == nil {
		a = &PhoneSpecs{}
	}
	if b == nil {
		b = &PhoneSpecs{}
	}
	return []PairRow{
		specRow("Встроенная память", "Для офлайн-видео важен объём встроенной памяти.", units(a.StorageGB, " ГБ"), units(b.StorageGB, " ГБ")),
		specRow("Оперативная память", "", units(a.RAMGB, " ГБ"), units(b.RAMGB, " ГБ")),
		specRow("Состояние аккумулятора", "Показание в процентах от исходной ёмкости.", units(a.BatteryHealthPct, "%"), units(b.BatteryHealthPct, "%")),
		specRow("Диагональ", "", diagonal(a.ScreenHundredths), diagonal(b.ScreenHundredths)),
		specRow("Операционная система", "", osName(a.OS), osName(b.OS)),
		specRow("Ёмкость аккумулятора по спецификации", "", units(a.BatteryMAh, " мА·ч"), units(b.BatteryMAh, " мА·ч")),
		specRow("Частота экрана", "", units(a.RefreshHz, " Гц"), units(b.RefreshHz, " Гц")),
		specRow("Поддержка eSIM", "", yesNo(a.ESIM), yesNo(b.ESIM)),
	}
}

func specRow(label, hint, a, b string) PairRow {
	first := strings.Join(strings.Fields(a), " ")
	second := strings.Join(strings.Fields(b), " ")
	row := PairRow{Label: label, Hint: hint, A: Value{Text: first}, B: Value{Text: second}}
	switch {
	case (first == "") != (second == ""):
		row.Mark = "Уточнить"
	case !strings.EqualFold(first, second):
		row.Mark = "Различаются"
	}
	return row
}

func units(value *int64, unit string) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10) + unit
}

func diagonal(value *int64) string {
	if value == nil {
		return ""
	}
	return ScreenInches(*value) + "″"
}

func osName(value string) string {
	switch value {
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "other":
		return "Другая"
	default:
		return ""
	}
}

func yesNo(value *bool) string {
	switch {
	case value == nil:
		return ""
	case *value:
		return "Да"
	default:
		return "Нет"
	}
}
