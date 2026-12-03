package compare

import "testing"

func TestParseRubles(t *testing.T) {
	for _, test := range []struct {
		input string
		want  int64
	}{
		{"1", 100}, {"30 000", 3_000_000}, {"36\u202f000", 3_600_000},
		{" 29\u00a0000 ", 2_900_000}, {"10 000 000", 1_000_000_000},
		{"", 0}, {"0", 0}, {"-1", 0}, {"1.5", 0}, {"3 00", 0}, {"10000001", 0},
	} {
		got, ok := ParseRubles(test.input)
		if got != test.want || ok != (test.want > 0) {
			t.Errorf("ParseRubles(%q) = %d, %t; want %d, %t", test.input, got, ok, test.want, test.want > 0)
		}
	}
}
