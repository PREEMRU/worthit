package web

import (
	"fmt"
	"net/url"
	"strings"

	"worthbuying/internal/compare"
)

type pcPart struct {
	Title, Main, Model, Price string
	Optional                  bool
}

var pcParts = [...]pcPart{
	{Title: "Процессор", Main: "cpu", Price: "cpu_price"},
	{Title: "Материнская плата", Main: "motherboard", Price: "motherboard_price"},
	{Title: "Оперативная память", Main: "ram_gb", Model: "ram_model", Price: "ram_price"},
	{Title: "Накопители", Main: "storage_gb", Model: "storage_model", Price: "storage_price"},
	{Title: "Видеокарта", Main: "gpu", Price: "gpu_price", Optional: true},
	{Title: "Блок питания", Main: "psu", Price: "psu_price"},
	{Title: "Корпус", Main: "pc_case", Price: "case_price"},
	{Title: "Охлаждение", Main: "cooler", Price: "cooler_price", Optional: true},
}

func pcSpecGroups() [2][]string {
	return [2][]string{
		{"cpu", "gpu", "ram_gb", "storage_gb"},
		{"motherboard", "ram_model", "storage_model", "psu", "pc_case", "cooler",
			"cpu_price", "motherboard_price", "ram_price", "storage_price", "gpu_price", "psu_price", "case_price", "cooler_price"},
	}
}

func (f *offerFields) readPCSpecs(raw map[string]string) *compare.PCSpecs {
	text := func(name string) string {
		value, ok := compare.ParseSpecText(raw[name])
		if !ok {
			f.Errors[name] = "Введите модель длиной до 100 символов, без управляющих символов."
		}
		return value
	}
	integer := func(name string, max int64) *int64 {
		number, ok := compare.ParseSpecInteger(raw[name], 1, max)
		if !ok {
			f.Errors[name] = fmt.Sprintf("Введите целое число от 1 до %d.", max)
		}
		return number
	}
	return &compare.PCSpecs{
		Build: f.Build, CPU: text("cpu"), GPU: text("gpu"),
		Motherboard: text("motherboard"), PSU: text("psu"), Case: text("pc_case"), Cooler: text("cooler"),
		RAMGB: integer("ram_gb", 2048), StorageGB: integer("storage_gb", 131072),
		RAMModel: text("ram_model"), StorageModel: text("storage_model"),
	}
}

func (f *offerFields) readBuild(values url.Values) *compare.PCSpecs {
	var offer compare.Offer
	f.readSpecs(values, &offer)
	if offer.PC == nil {
		f.Errors["offerPrice"] = "Укажите комплектующие и их цены."
		return nil
	}
	var total int64
	for i, part := range pcParts {
		hasPart := strings.TrimSpace(f.SpecValues[part.Main]) != ""
		cost, valid := compare.ParseExtraCost(f.SpecValues[part.Price])
		if !hasPart && (!part.Optional || cost != nil || !valid || (part.Model != "" && strings.TrimSpace(f.SpecValues[part.Model]) != "")) {
			f.Errors[part.Main] = "Укажите комплектующую или её объём в ГБ."
		}
		if (hasPart && cost == nil) || !valid {
			f.Errors[part.Price] = "Укажите цену в рублях. Если деталь уже есть, введите 0."
		}
		offer.PC.Prices[i] = cost
		if cost != nil {
			total += *cost
		}
	}
	f.Price = compare.Rubles(total)
	f.Condition = "new"
	f.SourceURL = ""
	return offer.PC
}

type buildPartFields struct {
	Title              string
	Main, Model, Price specInput
}

func (f offerFields) BuildParts() []buildPartFields {
	parts := make([]buildPartFields, 0, len(pcParts))
	for _, p := range pcParts {
		label, mode := "Модель", "text"
		if p.Model != "" {
			label, mode = "Общий объём, ГБ", "numeric"
		}
		part := buildPartFields{
			Title: p.Title, Main: f.SpecInput(p.Main, label, mode, ""),
			Price: f.SpecInput(p.Price, "Цена, ₽", "numeric", ""),
		}
		if p.Optional {
			part.Title += " (необязательно)"
		}
		if p.Model != "" {
			part.Model = f.SpecInput(p.Model, "Модель (необязательно)", "text", "")
		}
		parts = append(parts, part)
	}
	return parts
}
