package compare

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxRubles int64 = 10_000_000

var rublesPattern = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:[ \x{00a0}\x{202f}][0-9]{3})+)$`)

type Category string

const (
	Laptop Category = "laptop"
	Phone  Category = "phone"
	PC     Category = "pc"
)

type Offer struct {
	ID                int64
	Title             string
	Price             int64
	Condition         string
	SourceURL         string
	ExtraCost         *int64
	ExtraNote         string
	Version           int64
	Laptop            *LaptopSpecs
	Phone             *PhoneSpecs
	PC                *PCSpecs
	NegotiationStatus NegotiationStatus
	Finalist          bool
	InspectionNote    string
}

func ParseRubles(input string) (int64, bool) {
	return parseRubles(input, 1)
}

func ParseExtraCost(input string) (*int64, bool) {
	if strings.TrimSpace(input) == "" {
		return nil, true
	}
	amount, ok := parseRubles(input, 0)
	if !ok {
		return nil, false
	}
	return &amount, true
}

func parseRubles(input string, minimum int64) (int64, bool) {
	input = strings.TrimSpace(input)
	if !rublesPattern.MatchString(input) {
		return 0, false
	}
	digits := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, input)
	rubles, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || rubles < minimum || rubles > maxRubles {
		return 0, false
	}
	return rubles * 100, true
}

func ParseSourceURL(input string) (string, bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", true
	}
	if len(input) > 2048 || strings.IndexFunc(input, unicode.IsSpace) >= 0 {
		return "", false
	}
	link, err := url.Parse(input)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Hostname() == "" || link.User != nil {
		return "", false
	}
	return input, true
}

func ParseExtraNote(input string) (string, bool) {
	note := strings.TrimSpace(input)
	return note, utf8.ValidString(note) && utf8.RuneCountInString(note) <= 160 &&
		strings.IndexFunc(note, unicode.IsControl) == -1
}

func (o Offer) Total() int64 {
	if o.ExtraCost == nil {
		return o.Price
	}
	return o.Price + *o.ExtraCost
}

// SellerLimit is used when both the budget and the extra cost are known.
func (o Offer) SellerLimit(budget int64) int64 {
	return budget - *o.ExtraCost
}

func ParseTitle(input string) (string, bool) {
	title := strings.TrimSpace(input)
	return title, title != "" && utf8.ValidString(title) &&
		utf8.RuneCountInString(title) <= 160 && strings.IndexFunc(title, unicode.IsControl) == -1
}

func Rubles(kopecks int64) string {
	digits := strconv.FormatInt(kopecks/100, 10)
	var result strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			result.WriteByte(' ')
		}
		result.WriteRune(digit)
	}
	return result.String()
}

func BudgetStatus(budget, price int64) string {
	switch {
	case budget == 0:
		return ""
	case budget == price:
		return "Ровно в бюджете"
	case budget > price:
		return fmt.Sprintf("Ниже бюджета на %s ₽", Rubles(budget-price))
	default:
		return fmt.Sprintf("Выше бюджета на %s ₽", Rubles(price-budget))
	}
}
