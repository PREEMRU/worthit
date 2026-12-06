package compare

type PCSpecs struct {
	Build                                         bool
	CPU, GPU, Motherboard, PSU, Case, Cooler      string
	RAMModel, StorageModel                        string
	RAMGB, StorageGB                              *int64
	Prices                                        [8]*int64
	CPUSocket, BoardSocket, RAMType, BoardRAMType string
	CompatibilityPresent                          bool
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

type PCCompatibilityCheck struct {
	Title, Left, Right, State string
}

func (s PCSpecs) CompatibilityChecks() []PCCompatibilityCheck {
	if !s.Build {
		return nil
	}
	checks := []PCCompatibilityCheck{
		{Title: "Сокет процессора и платы", Left: s.CPUSocket, Right: s.BoardSocket},
		{Title: "Тип памяти и платы", Left: s.RAMType, Right: s.BoardRAMType},
	}
	for i := range checks {
		check := &checks[i]
		switch {
		case check.Left == "" || check.Right == "":
			check.State = "unknown"
		case check.Left != check.Right:
			check.State = "mismatch"
		default:
			check.State = "match"
		}
	}
	return checks
}
