package compare

type NegotiationStatus string

type NegotiationOption struct {
	Value NegotiationStatus
	Label string
}

func NegotiationOptions() [5]NegotiationOption {
	return [5]NegotiationOption{
		{"", "Без статуса"},
		{"waiting", "Жду ответа"},
		{"replied", "Продавец ответил"},
		{"agreed", "Договорились"},
		{"closed", "Переговоры завершены"},
	}
}

func (s NegotiationStatus) Label() string {
	for _, option := range NegotiationOptions() {
		if option.Value == s {
			return option.Label
		}
	}
	return ""
}
