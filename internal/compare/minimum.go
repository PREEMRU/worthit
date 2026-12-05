package compare

import "strconv"

type Requirement struct {
	Metric string
	Value  int64
}

type Metric struct {
	Key, Label, Unit string
	Min, Max         int64
}

func RequirementMetrics(category Category) []Metric {
	if category == PC {
		return []Metric{
			{"ram", "Оперативная память", "ГБ", 1, 2048},
			{"storage", "Объём накопителей", "ГБ", 1, 131072},
		}
	}
	common := []Metric{{"screen", "Диагональ", "дюймы", 5, 30}, {"refresh", "Частота экрана", "Гц", 1, 1000}}
	if category == Phone {
		common[0].Min, common[0].Max = 2, 15
		return append([]Metric{
			{"storage", "Встроенная память", "ГБ", 1, 16384},
			{"ram", "Оперативная память", "ГБ", 1, 128},
			{"battery_health", "Состояние аккумулятора", "%", 1, 100},
			{"battery_capacity", "Ёмкость аккумулятора", "мА·ч", 100, 50000},
		}, common...)
	}
	return append([]Metric{
		{"ram", "Оперативная память", "ГБ", 1, 2048},
		{"storage", "Объём накопителей", "ГБ", 1, 131072},
		{"weight", "Масса ноутбука", "г", 100, 15000},
	}, common...)
}

func (m Metric) Direction() string {
	if m.Key == "weight" {
		return "до"
	}
	return "от"
}

func (m Metric) Parse(input string) (*int64, bool) {
	if m.Key == "screen" {
		return ParseScreen(input, m.Min, m.Max)
	}
	return ParseSpecInteger(input, m.Min, m.Max)
}

func (m Metric) Format(value int64) string {
	if m.Key == "screen" {
		return ScreenInches(value)
	}
	return strconv.FormatInt(value, 10)
}

type Suitability struct {
	Status, Class, Value string
}

func (m Metric) Evaluate(target int64, offer Offer) Suitability {
	value := m.offerValue(offer)
	if value == nil {
		return Suitability{Status: "Уточнить", Class: "unknown"}
	}
	display := m.Format(*value) + " " + m.Unit
	if (m.Key == "weight" && *value > target) || (m.Key != "weight" && *value < target) {
		return Suitability{Status: "Не подходит", Class: "rejected", Value: display}
	}
	return Suitability{Status: "Подходит", Class: "accepted", Value: display}
}

func (m Metric) offerValue(offer Offer) *int64 {
	if s := offer.Laptop; s != nil {
		switch m.Key {
		case "ram":
			return s.RAMGB
		case "storage":
			return s.StorageGB
		case "weight":
			return s.WeightG
		case "screen":
			return s.ScreenHundredths
		case "refresh":
			return s.RefreshHz
		}
	}
	if s := offer.PC; s != nil {
		switch m.Key {
		case "ram":
			return s.RAMGB
		case "storage":
			return s.StorageGB
		}
	}
	if s := offer.Phone; s != nil {
		switch m.Key {
		case "ram":
			return s.RAMGB
		case "storage":
			return s.StorageGB
		case "screen":
			return s.ScreenHundredths
		case "refresh":
			return s.RefreshHz
		case "battery_health":
			return s.BatteryHealthPct
		case "battery_capacity":
			return s.BatteryMAh
		}
	}
	return nil
}
