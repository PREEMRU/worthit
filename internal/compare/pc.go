package compare

type PCSpecs struct {
	Build                                    bool
	CPU, GPU, Motherboard, PSU, Case, Cooler string
	RAMModel, StorageModel                   string
	RAMGB, StorageGB                         *int64
	Prices                                   [8]*int64
}

func (o Offer) IsBuild() bool {
	return o.PC != nil && o.PC.Build
}

func (o Offer) ConditionLabel() string {
	if o.IsBuild() {
		return "Своя сборка"
	}
	if o.Condition == "new" {
		return "Новый"
	}
	return "Б/у"
}

func (c Category) Label() string {
	switch c {
	case Phone:
		return "Смартфоны"
	case PC:
		return "ПК"
	default:
		return "Ноутбуки"
	}
}

func (c Category) Genitive() string {
	switch c {
	case Phone:
		return "смартфонов"
	case PC:
		return "ПК"
	default:
		return "ноутбуков"
	}
}

func (c Category) Device() string {
	switch c {
	case Phone:
		return "смартфон"
	case PC:
		return "ПК"
	default:
		return "ноутбук"
	}
}
