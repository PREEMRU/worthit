package listing

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var labelGroups = map[string][]string{
	"title":              {"название", "заголовок", "модель", "модель смартфона", "модель ноутбука", "title", "name"},
	"price":              {"цена", "цена объявления", "price"},
	"condition":          {"состояние", "состояние товара", "condition"},
	"cpu":                {"процессор", "модель процессора", "cpu", "processor"},
	"gpu":                {"видеокарта", "модель видеокарты", "графический процессор", "видеочип", "gpu", "graphics card"},
	"ram_gb":             {"оперативная память", "оперативной памяти", "объем оперативной памяти", "объем оперативной памяти (ram)", "оперативная память (озу)", "оперативная память (ram)", "объем озу", "размер озу", "озу", "ram", "ram size", "объем ram"},
	"storage_gb":         {"пзу", "rom", "объем пзу", "размер пзу", "память", "встроенная память", "встроенная память (пзу)", "встроенной памяти", "внутренняя память", "постоянная память", "постоянной памяти", "объем памяти", "объем встроенной памяти", "объем внутренней памяти", "объем постоянной памяти", "объем постоянной памяти (rom)", "объем накопителя", "объем накопителей", "общий объем накопителей", "общий объем накопителей ssd", "объем ssd", "объем hdd", "объем жесткого диска", "накопитель", "ssd", "hdd", "диск", "жесткий диск", "storage", "internal storage"},
	"motherboard":        {"материнская плата", "системная плата", "motherboard"},
	"psu":                {"блок питания", "бп", "psu", "power supply"},
	"pc_case":            {"корпус", "корпус пк", "pc case"},
	"cooler":             {"охлаждение", "кулер", "охлаждение процессора", "cpu cooler"},
	"ram_model":          {"модель озу", "модель оперативной памяти"},
	"storage_model":      {"модель накопителя", "модель ssd"},
	"screen_hundredths":  {"диагональ", "диагональ экрана", "размер экрана", "экран", "дисплей", "screen size", "display size"},
	"refresh_hz":         {"герцовка", "частота экрана", "частота обновления", "частота обновления экрана", "refresh rate"},
	"weight_g":           {"вес", "масса", "weight"},
	"os":                 {"операционная система", "ос", "версия ос", "os", "operating system"},
	"battery_mah":        {"аккумулятор", "батарея", "емкость аккумулятора", "емкость батареи", "battery capacity"},
	"battery_health_pct": {"состояние аккумулятора", "состояние батареи", "здоровье аккумулятора", "максимальная емкость аккумулятора", "остаточная емкость аккумулятора", "battery health", "акб"},
	"esim":               {"esim", "e-sim", "поддержка esim", "поддержка e-sim"},
}

var labels = func() map[string]string {
	result := make(map[string]string)
	for name, group := range labelGroups {
		for _, label := range group {
			result[label] = name
		}
	}
	return result
}()

func normalizeLabel(label string) string {
	label = strings.ReplaceAll(strings.ToLower(label), "ё", "е")
	return strings.Join(strings.Fields(label), " ")
}

const memoryLabelUnit = `(?: *\((?:гб|gb)\)|, *(?:гб|gb))`

var memoryLabelUnitSuffix = regexp.MustCompile(memoryLabelUnit + "$")

func fieldFor(label string) string {
	label = normalizeLabel(label)
	if name := labels[label]; name != "" {
		return name
	}
	return labels[memoryLabelUnitSuffix.ReplaceAllString(label, "")]
}

var leadingField = func() *regexp.Regexp {
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, regexp.QuoteMeta(name))
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return regexp.MustCompile(`(?i)^(` + strings.ReplaceAll(strings.Join(names, "|"), "е", "[её]") + `)` + memoryLabelUnit + `?(?: *[:：=—–] *| +- +| +|$)(.*)$`)
}()

var (
	rowSeparator       = regexp.MustCompile(`[,;|•▪●/+\t]`)
	compactMemoryLabel = regexp.MustCompile(`(?i)^(озу|ram|пзу|rom|storage) *(?:[/+&]| и ) *(озу|ram|пзу|rom|storage)(?: *[:：=—–-] *| +|$)(.*)$`)
	memoryPair         = regexp.MustCompile(`(?i)^([0-9]+(?:[.,][0-9]{1,3})?) *(гб|gb|тб|tb)? *[/+] *([0-9]+(?:[.,][0-9]{1,3})?) *(гб|gb|тб|tb)?$`)
	inlineMemoryLabel  = regexp.MustCompile(`(?i)[ /]+(?:озу|ram|пзу|rom|ssd|hdd) *(?:[:：=—–-] *| +)[0-9]`)
	suffixMemory       = regexp.MustCompile(`(?i)(?:^|[ (,:;/])([0-9]+(?:[.,][0-9]{1,3})? *(?:гб|gb|тб|tb|мб|mb)) *(озу|ram|пзу|rom|оперативной памяти|встроенной памяти|постоянной памяти|ssd|hdd)(?:$|[ ,;)/+!.])`)
	leadingMarks       = "•·∙▪●-–— \t"
)

func cleanLine(line string) string {
	return strings.TrimLeft(strings.TrimSpace(line), leadingMarks)
}

// Split only in front of known labels. This keeps decimal commas, Б/у,
// and punctuation in model names and values together.
func labelledChunks(line string) []string {
	var chunks []string
	start := 0
	for _, sep := range rowSeparator.FindAllStringIndex(line, -1) {
		next := strings.ReplaceAll(cleanLine(line[sep[1]:]), "\t", " ")
		firstLabel := fieldFor(strings.TrimSpace(line[start:sep[0]]))
		if (line[sep[0]] == '/' || line[sep[0]] == '+') && (firstLabel == "ram_gb" || firstLabel == "storage_gb") &&
			compactMemoryLabel.MatchString(cleanLine(line[start:])) {
			continue
		}
		if leadingField.MatchString(next) || compactMemoryLabel.MatchString(next) {
			if prior := strings.TrimSpace(line[start:sep[0]]); prior != "" {
				chunks = append(chunks, prior)
			}
			start = sep[1]
		}
	}
	if chunk := cleanLine(line[start:]); chunk != "" {
		chunks = append(chunks, chunk)
	}
	return chunks
}

func FromText(body string) Draft {
	values := newValues()
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var unlabelledPrice, copiedDescription, pending string
	firsts := make([]string, 0, 2)
	for i, raw := range lines {
		line := cleanLine(raw)
		if line == "" {
			continue
		}
		line = strings.ReplaceAll(strings.ReplaceAll(line, "\u00a0", " "), "\u202f", " ")
		if len(firsts) < 2 {
			firsts = append(firsts, line)
		}
		if label, value, _ := strings.Cut(line, ":"); strings.EqualFold(strings.TrimSpace(label), "Описание") {
			copiedDescription = description(strings.TrimSpace(value + "\n" + strings.Join(lines[i+1:], "\n")))
			pending = ""
			continue
		}
		for _, chunk := range labelledChunks(line) {
			chunk = strings.ReplaceAll(chunk, "\t", " ")
			if pending != "" && !leadingField.MatchString(chunk) && !compactMemoryLabel.MatchString(chunk) {
				if compactMemoryLabel.MatchString(pending) {
					values.readChunk(pending + " " + chunk)
					pending = ""
					continue
				}
				if values.addText(pending, chunk) {
					pending = ""
					continue
				}
			}
			pending = values.readChunk(chunk)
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

	if !values.seen["price"] && unlabelledPrice != "?" && unlabelledPrice != "" {
		values.add("цена", unlabelledPrice)
	}
	if len(firsts) == 2 && !values.seen["title"] && !leadingField.MatchString(firsts[0]) &&
		!rubleLine.MatchString(firsts[0]) && !strings.Contains(firsts[0], ":") {
		priceRow := leadingField.FindStringSubmatch(firsts[1])
		if (unlabelledPrice != "?" && rubleLine.MatchString(firsts[1])) ||
			(priceRow != nil && fieldFor(priceRow[1]) == "price" && normalize("price", priceRow[2]) != "") {
			values.add("название", firsts[0])
		}
	}
	return Draft{Title: values.data["title"], Price: values.data["price"], Condition: values.data["condition"], Description: copiedDescription, Specs: values.specs()}
}

func (f fields) readChunk(chunk string) string {
	if label := compactMemoryLabel.FindStringSubmatch(chunk); label != nil {
		if fieldFor(label[1]) == fieldFor(label[2]) {
			return ""
		}
		if label[3] == "" {
			return chunk
		}
		if pair := memoryPair.FindStringSubmatch(strings.TrimSpace(label[3])); pair != nil {
			f.add(label[1], pair[1]+pair[2])
			f.add(label[2], pair[3]+pair[4])
		}
		return ""
	}
	match := leadingField.FindStringSubmatch(chunk)
	if match == nil {
		f.readSuffixMemory(chunk)
		return ""
	}
	label, value := match[1], strings.TrimSpace(match[2])
	if value == "" {
		return label
	}
	switch fieldFor(label) {
	case "ram_gb", "storage_gb":
		if next := inlineMemoryLabel.FindStringIndex(value); next != nil &&
			f.addText(label, value[:next[0]]) {
			return f.readChunk(cleanLine(strings.TrimLeft(value[next[0]:], " /")))
		}
	}
	if !f.addText(label, value) && fieldFor(label) == "storage_gb" {
		f.readSuffixMemory(value)
	}
	return ""
}

func (f fields) readSuffixMemory(text string) {
	for {
		part := suffixMemory.FindStringSubmatchIndex(text)
		if part == nil {
			return
		}
		f.add(text[part[4]:part[5]], text[part[2]:part[3]])
		text = text[part[5]:]
	}
}

func (f fields) addText(label, value string) bool {
	value = strings.TrimSpace(strings.TrimRight(value, ".;"))
	if fieldFor(label) == "screen_hundredths" {
		if match := displayRefresh.FindStringSubmatch(value); match != nil {
			f.add(label, match[1])
			return f.add("частота экрана", match[2])
		}
	}
	// A generic battery label can contain a capacity, a percentage, or both.
	switch normalizeLabel(label) {
	case "аккумулятор", "батарея", "акб":
		if match := batteryCapacityAndHealth.FindStringSubmatch(value); match != nil && regexpBatteryUnit.MatchString(match[1]) {
			f.add("емкость аккумулятора", match[1])
			return f.add("состояние аккумулятора", match[2])
		}
		switch {
		case strings.HasSuffix(value, "%"):
			label = "состояние аккумулятора"
		case regexpBatteryUnit.MatchString(value):
			label = "емкость аккумулятора"
		default:
			return false
		}
	}
	return f.add(label, value)
}

var displayRefresh = regexp.MustCompile(`(?i)^(.*?)(?:[, /]+|^)([0-9]+ *(?:гц|hz))$`)
var batteryCapacityAndHealth = regexp.MustCompile(`^(.*?) *\(([0-9]{1,3} *%)\)$`)
var regexpBatteryUnit = regexp.MustCompile(`(?i)(?:м *а[ ·⋅*×•-]*ч|m *a[ ·⋅*×•-]*h)$`)

const (
	memoryUnit  = `гигабайт(?:а|ов)?|терабайт(?:а|ов)?|мегабайт(?:а|ов)?|гиб|gib|гбайт|gb|гб|tb|тб|mb|мб`
	ramKind     = `(?:lp)?ddr[2-5]x?(?:[- ]?[0-9]{3,5}(?: *мгц| *mhz| *mt/s)?)?`
	storageKind = `(?:ssd(?: *nvme)?|nvme(?: *ssd)?|hdd|emmc|ufs(?: *[0-9](?:\.[0-9])?)?)`
)

var memoryParts = map[string]*regexp.Regexp{
	"ram_gb":     regexp.MustCompile(`^(?:` + ramKind + ` +)?([0-9]{1,3}(?: [0-9]{3})+|[0-9]+(?:[.,][0-9]{1,3})?) *(` + memoryUnit + `)?(?: +` + ramKind + `| *\(` + ramKind + `\)| *\(\+ *[0-9]+ *(?:` + memoryUnit + `) +виртуальн(?:ой|ых)(?: +памяти)?\))?$`),
	"storage_gb": regexp.MustCompile(`^(?:` + storageKind + ` +)?([0-9]{1,3}(?: [0-9]{3})+|[0-9]+(?:[.,][0-9]{1,3})?) *(` + memoryUnit + `)?(?: +` + storageKind + `| *\(` + storageKind + `\))?$`),
}

func memoryGB(name, value string) string {
	value = normalizeLabel(value)
	match := memoryParts[name].FindStringSubmatch(value)
	if match == nil {
		return ""
	}
	number, unit := strings.ReplaceAll(strings.ReplaceAll(match[1], " ", ""), ",", "."), match[2]
	whole, fraction, _ := strings.Cut(number, ".")
	milli, err := strconv.ParseInt(whole+(fraction + "000")[:3], 10, 64)
	if err != nil || milli > 1e10 {
		return ""
	}
	divisor := int64(1000)
	switch {
	case unit == "тб" || unit == "tb" || strings.HasPrefix(unit, "терабайт"):
		divisor = 1
	case unit == "мб" || unit == "mb" || strings.HasPrefix(unit, "мегабайт"):
		divisor = 1024000
	}
	if milli == 0 || milli%divisor != 0 {
		return ""
	}
	return strconv.FormatInt(milli/divisor, 10)
}
