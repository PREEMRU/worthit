package compare

import (
	"strings"
	"testing"
)

func TestSpecificationInput(t *testing.T) {
	for _, test := range []struct {
		input string
		want  int64
		ok    bool
	}{
		{"", 0, true}, {" 6,4 ", 640, true}, {"6.04", 604, true}, {"2", 200, true},
		{"15,00", 1500, true}, {"15,01", 0, false}, {"1.99", 0, false},
		{"6,444", 0, false}, {"6.", 0, false}, {"6..1", 0, false}, {"1e1", 0, false},
	} {
		got, ok := ParseScreen(test.input, 2, 15)
		if ok != test.ok || (test.want == 0 && got != nil) || (test.want != 0 && (got == nil || *got != test.want)) {
			t.Errorf("ParseScreen(%q) = %v, %t; want %d, %t", test.input, got, ok, test.want, test.ok)
		}
	}
	for _, input := range []string{"0", "129", "1.5", "-8", "999999999999999999999"} {
		if _, ok := ParseSpecInteger(input, 1, 128); ok {
			t.Errorf("accepted invalid integer %q", input)
		}
	}
	for _, input := range []string{"1", " 128 "} {
		if value, ok := ParseSpecInteger(input, 1, 128); value == nil || !ok {
			t.Errorf("rejected valid integer %q", input)
		}
	}
	if value, ok := ParseSpecInteger(" ", 1, 128); value != nil || !ok {
		t.Fatal("empty integer should be unknown")
	}
	if value, ok := ParseSpecText("  Ryzen 5  "); value != "Ryzen 5" || !ok {
		t.Fatal("model should be trimmed")
	}
	for _, text := range []string{"A\nB", "\tA", strings.Repeat("Ш", 101)} {
		if _, ok := ParseSpecText(text); ok {
			t.Errorf("accepted invalid model %q", text)
		}
	}
	if got := ScreenInches(640); got != "6,4" {
		t.Errorf("ScreenInches(640) = %q", got)
	}
}
