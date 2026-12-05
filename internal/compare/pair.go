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
	Values      []Value
	Mark        string
}

func DealRows(budget int64, offers ...Offer) []PairRow {
	fields := []struct {
		label string
		value func(Offer) Value
	}{
		{"Цена объявления", price},
		{"Обязательные доплаты", extras},
		{"Итого", dealTotal},
		{"Остаток бюджета", func(offer Offer) Value { return remaining(budget, offer) }},
		{"Предел цены продавцу", func(offer Offer) Value { return sellerLimit(budget, offer) }},
	}
	for _, offer := range offers {
		if offer.IsBuild() {
			fields[0].label = "Цена варианта"
			break
		}
	}
	rows := make([]PairRow, 0, len(fields))
	for _, field := range fields {
		row := PairRow{Label: field.label, Values: make([]Value, 0, len(offers))}
		for _, offer := range offers {
			row.Values = append(row.Values, field.value(offer))
		}
		rows = append(rows, row)
	}
	return rows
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
	case offer.IsBuild():
		return Value{Text: "Своя сборка"}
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

type specification struct {
	label, hint, value string
}

func SpecificationRows(category Category, differencesOnly bool, offers ...Offer) []PairRow {
	var rows []PairRow
	for i, offer := range offers {
		var specs []specification
		switch category {
		case Phone:
			specs = phoneSpecifications(offer.Phone)
		case PC:
			specs = pcSpecifications(offer.PC)
		default:
			specs = laptopSpecifications(offer.Laptop)
		}
		for j, spec := range specs {
			if i == 0 {
				rows = append(rows, PairRow{Label: spec.label, Hint: spec.hint, Values: make([]Value, 0, len(offers))})
			}
			rows[j].Values = append(rows[j].Values, Value{Text: strings.Join(strings.Fields(spec.value), " ")})
		}
	}
	filtered := rows[:0]
	for _, row := range rows {
		var known string
		var missing bool
		for _, value := range row.Values {
			switch {
			case value.Text == "":
				missing = true
			case known == "":
				known = value.Text
			case !strings.EqualFold(known, value.Text):
				row.Mark = "Различаются"
			}
		}
		if row.Mark == "" && missing && known != "" {
			row.Mark = "Уточнить"
		}
		if !differencesOnly || row.Mark != "" {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func laptopSpecifications(specs *LaptopSpecs) []specification {
	if specs == nil {
		specs = &LaptopSpecs{}
	}
	return []specification{
		{"Процессор", "", specs.CPU},
		{"Видеокарта", "Для игр полезно уточнить точную модель видеокарты.", specs.GPU},
		{"Оперативная память", "", units(specs.RAMGB, " ГБ")},
		{"Объём накопителей", "", units(specs.StorageGB, " ГБ")},
		{"Диагональ", "", diagonal(specs.ScreenHundredths)},
		{"Частота экрана", "", units(specs.RefreshHz, " Гц")},
		{"Масса ноутбука", "Ноутбук меньшей массы удобнее носить каждый день.", units(specs.WeightG, " г")},
	}
}

func phoneSpecifications(specs *PhoneSpecs) []specification {
	if specs == nil {
		specs = &PhoneSpecs{}
	}
	return []specification{
		{"Встроенная память", "Для офлайн-видео важен объём встроенной памяти.", units(specs.StorageGB, " ГБ")},
		{"Оперативная память", "", units(specs.RAMGB, " ГБ")},
		{"Состояние аккумулятора", "Показание в процентах от исходной ёмкости.", units(specs.BatteryHealthPct, "%")},
		{"Диагональ", "", diagonal(specs.ScreenHundredths)},
		{"Операционная система", "", osName(specs.OS)},
		{"Ёмкость аккумулятора по спецификации", "", units(specs.BatteryMAh, " мА·ч")},
		{"Частота экрана", "", units(specs.RefreshHz, " Гц")},
		{"Поддержка eSIM", "", yesNo(specs.ESIM)},
	}
}

func pcSpecifications(s *PCSpecs) []specification {
	if s == nil {
		s = &PCSpecs{}
	}
	return []specification{
		{"Процессор", "", s.CPU},
		{"Видеокарта", "", s.GPU},
		{"Оперативная память", "", units(s.RAMGB, " ГБ")},
		{"Модель памяти", "", s.RAMModel},
		{"Объём накопителей", "", units(s.StorageGB, " ГБ")},
		{"Модель накопителя", "", s.StorageModel},
		{"Материнская плата", "", s.Motherboard},
		{"Блок питания", "", s.PSU},
		{"Корпус", "", s.Case},
		{"Охлаждение", "", s.Cooler},
	}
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
