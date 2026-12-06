package web

import (
	"fmt"
	"net/url"
	"strconv"

	"worthbuying/internal/compare"
)

var laptopSpecGroups = [2][]string{
	{"cpu", "gpu", "ram_gb", "storage_gb"},
	{"screen_hundredths", "refresh_hz", "weight_g"},
}
var phoneSpecGroups = [2][]string{
	{"storage_gb", "ram_gb", "battery_health_pct", "screen_hundredths"},
	{"os", "battery_mah", "refresh_hz", "esim"},
}

func specGroups(category compare.Category) [2][]string {
	if category == compare.PC {
		return pcSpecGroups()
	}
	if category == compare.Phone {
		return phoneSpecGroups
	}
	return laptopSpecGroups
}

func (f *offerFields) readSpecs(values url.Values, offer *compare.Offer) {
	raw := make(map[string]string)
	present := f.Build || values.Has("specs_present")
	for _, group := range specGroups(f.Category) {
		for _, name := range group {
			raw[name] = values.Get(name)
			present = present || values.Has(name)
		}
	}
	if !present {
		return
	}
	f.SpecValues = raw
	if f.Category == compare.PC {
		offer.PC = f.readPCSpecs(raw)
		return
	}
	integer := func(name string, min, max int64) *int64 {
		value, ok := compare.ParseSpecInteger(raw[name], min, max)
		if !ok {
			f.Errors[name] = fmt.Sprintf("Введите целое число от %d до %d.", min, max)
		}
		return value
	}
	screen := func(min, max int64) *int64 {
		value, ok := compare.ParseScreen(raw["screen_hundredths"], min, max)
		if !ok {
			f.Errors["screen_hundredths"] = fmt.Sprintf("Введите диагональ от %d до %d дюймов, до двух знаков после запятой.", min, max)
		}
		return value
	}
	if f.Category == compare.Laptop {
		text := func(name string) string {
			value, ok := compare.ParseSpecText(raw[name])
			if !ok {
				f.Errors[name] = "Введите модель длиной до 100 символов, без управляющих символов."
			}
			return value
		}
		offer.Laptop = &compare.LaptopSpecs{
			CPU: text("cpu"), GPU: text("gpu"), RAMGB: integer("ram_gb", 1, 2048),
			StorageGB: integer("storage_gb", 1, 131072), ScreenHundredths: screen(5, 30),
			RefreshHz: integer("refresh_hz", 1, 1000), WeightG: integer("weight_g", 100, 15000),
		}
		return
	}
	specs := compare.PhoneSpecs{
		StorageGB: integer("storage_gb", 1, 16384), RAMGB: integer("ram_gb", 1, 128),
		BatteryHealthPct: integer("battery_health_pct", 1, 100), ScreenHundredths: screen(2, 15),
		BatteryMAh: integer("battery_mah", 100, 50000), RefreshHz: integer("refresh_hz", 1, 1000),
	}
	switch raw["os"] {
	case "", "android", "ios", "other":
		specs.OS = raw["os"]
	default:
		f.Errors["os"] = "Выберите операционную систему из списка."
	}
	switch raw["esim"] {
	case "":
	case "0", "1":
		supported := raw["esim"] == "1"
		specs.ESIM = &supported
	default:
		f.Errors["esim"] = "Выберите «Да», «Нет» или «Не указано»."
	}
	offer.Phone = &specs
}

func savedSpecValues(offer compare.Offer) map[string]string {
	values := make(map[string]string)
	integer := func(name string, value *int64) {
		if value != nil {
			values[name] = strconv.FormatInt(*value, 10)
		}
	}
	screen := func(value *int64) {
		if value != nil {
			values["screen_hundredths"] = compare.ScreenInches(*value)
		}
	}
	if specs := offer.Laptop; specs != nil {
		values["cpu"], values["gpu"] = specs.CPU, specs.GPU
		integer("ram_gb", specs.RAMGB)
		integer("storage_gb", specs.StorageGB)
		integer("refresh_hz", specs.RefreshHz)
		integer("weight_g", specs.WeightG)
		screen(specs.ScreenHundredths)
	}
	if specs := offer.Phone; specs != nil {
		values["os"] = specs.OS
		integer("ram_gb", specs.RAMGB)
		integer("storage_gb", specs.StorageGB)
		integer("refresh_hz", specs.RefreshHz)
		integer("battery_health_pct", specs.BatteryHealthPct)
		integer("battery_mah", specs.BatteryMAh)
		screen(specs.ScreenHundredths)
		if specs.ESIM != nil {
			values["esim"] = "0"
			if *specs.ESIM {
				values["esim"] = "1"
			}
		}
	}
	if specs := offer.PC; specs != nil {
		values["cpu"], values["gpu"] = specs.CPU, specs.GPU
		values["motherboard"], values["psu"], values["pc_case"], values["cooler"] = specs.Motherboard, specs.PSU, specs.Case, specs.Cooler
		values["ram_model"], values["storage_model"] = specs.RAMModel, specs.StorageModel
		values["cpu_socket"], values["board_socket"] = specs.CPUSocket, specs.BoardSocket
		values["ram_type"], values["board_ram_type"] = specs.RAMType, specs.BoardRAMType
		integer("ram_gb", specs.RAMGB)
		integer("storage_gb", specs.StorageGB)
		for i, part := range pcParts {
			if price := specs.Prices[i]; price != nil {
				values[part.Price] = compare.Rubles(*price)
			}
		}
	}
	return values
}

type specInput struct {
	ID, Name, Label, Mode, Value, Hint, Error string
	Autofocus                                 bool
}

func (f offerFields) SpecInput(name, label, mode, hint string) specInput {
	return specInput{
		ID: f.Prefix + "-" + name, Name: name, Label: label, Mode: mode, Hint: hint,
		Value: f.SpecValues[name], Error: f.Errors[name], Autofocus: name == f.FirstError(),
	}
}

func (f offerFields) OpenSpecs() bool {
	if f.ExpandSpecs {
		return true
	}
	for _, group := range specGroups(f.Category) {
		for _, name := range group {
			if f.Errors[name] != "" {
				return true
			}
		}
	}
	return false
}

func (f offerFields) OpenExtraSpecs() bool {
	for _, name := range specGroups(f.Category)[1] {
		if f.Errors[name] != "" || (f.ExpandSpecs && f.SpecValues[name] != "") {
			return true
		}
	}
	return false
}
