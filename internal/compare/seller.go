package compare

import "strings"

type SellerPrompt struct {
	Missing string
	Text    string
}

func SellerQuestion(category Category, offer Offer) SellerPrompt {
	type characteristic struct {
		known          bool
		name, question string
	}
	var fields []characteristic
	switch category {
	case Laptop, PC:
		if offer.IsBuild() {
			return SellerPrompt{}
		}
		var specs LaptopSpecs
		if offer.Laptop != nil {
			specs = *offer.Laptop
		}
		if pc := offer.PC; pc != nil {
			specs = LaptopSpecs{CPU: pc.CPU, GPU: pc.GPU, RAMGB: pc.RAMGB, StorageGB: pc.StorageGB}
		}
		fields = []characteristic{
			{specs.CPU != "", "модель процессора", "Какая точная модель процессора?"},
			{specs.GPU != "", "видеокарту", "Какая видеокарта установлена? Если известна модель, напишите её, пожалуйста."},
			{specs.RAMGB != nil, "объём оперативной памяти", "Сколько ГБ оперативной памяти?"},
			{specs.StorageGB != nil, "объём накопителей", "Какой общий объём накопителей в ГБ?"},
		}
	case Phone:
		var specs PhoneSpecs
		if offer.Phone != nil {
			specs = *offer.Phone
		}
		fields = []characteristic{
			{specs.StorageGB != nil, "объём встроенной памяти", "Сколько ГБ встроенной памяти без карты памяти?"},
			{specs.RAMGB != nil, "объём оперативной памяти", "Сколько ГБ физической оперативной памяти?"},
			{specs.BatteryHealthPct != nil, "состояние аккумулятора", "Какое состояние аккумулятора показывает смартфон в процентах, если это значение доступно?"},
			{specs.ScreenHundredths != nil, "диагональ экрана", "Какая диагональ экрана в дюймах?"},
		}
	}

	var missing, questions []string
	for _, field := range fields {
		if !field.known {
			missing = append(missing, field.name)
			questions = append(questions, field.question)
		}
	}
	if len(missing) == 0 {
		return SellerPrompt{}
	}
	return SellerPrompt{
		Missing: strings.Join(missing, ", "),
		Text:    "Здравствуйте! Помогите, пожалуйста, уточнить характеристики устройства из объявления.\n\n" + strings.Join(questions, "\n"),
	}
}
