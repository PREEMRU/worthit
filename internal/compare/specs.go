package compare

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type LaptopSpecs struct {
	CPU, GPU         string
	RAMGB, StorageGB *int64
	ScreenHundredths *int64
	RefreshHz        *int64
	WeightG          *int64
}

type PhoneSpecs struct {
	StorageGB, RAMGB *int64
	BatteryHealthPct *int64
	ScreenHundredths *int64
	OS               string
	BatteryMAh       *int64
	RefreshHz        *int64
	ESIM             *bool
}

var specInteger = regexp.MustCompile(`^[0-9]+$`)

func ParseSpecText(input string) (string, bool) {
	value := strings.TrimSpace(input)
	return value, utf8.ValidString(value) && utf8.RuneCountInString(value) <= 100 &&
		strings.IndexFunc(input, unicode.IsControl) == -1
}

func ParseSpecInteger(input string, min, max int64) (*int64, bool) {
	value := strings.TrimSpace(input)
	if value == "" {
		return nil, true
	}
	if !specInteger.MatchString(value) {
		return nil, false
	}
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil || number < min || number > max {
		return nil, false
	}
	return &number, true
}

func ParseScreen(input string, minInches, maxInches int64) (*int64, bool) {
	value := strings.TrimSpace(input)
	if value == "" {
		return nil, true
	}
	whole, fraction, hasSeparator := strings.Cut(strings.ReplaceAll(value, ",", "."), ".")
	inches, ok := ParseSpecInteger(whole, minInches, maxInches)
	if !ok || inches == nil || !specInteger.MatchString(whole) {
		return nil, false
	}
	result := *inches * 100
	if hasSeparator {
		if len(fraction) > 2 || !specInteger.MatchString(fraction) {
			return nil, false
		}
		// The digits have already been checked and padded to hundredths.
		decimal, _ := strconv.ParseInt((fraction + "0")[:2], 10, 64)
		result += decimal
	}
	if result > maxInches*100 {
		return nil, false
	}
	return &result, true
}

func ScreenInches(hundredths int64) string {
	if hundredths%100 == 0 {
		return strconv.FormatInt(hundredths/100, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d,%02d", hundredths/100, hundredths%100), "0")
}
