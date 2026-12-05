package doctor

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"0.9.9", "1.0.0", -1},
		{"01.002", "1.2", 0},
		{"1.10", "1.9", 1},
		// Segments larger than an int must not saturate to equal values.
		{"100000000000000000000.1", "99999999999999999999.1", 1},
		{"99999999999999999999.1", "100000000000000000000.1", -1},
		{"18446744073709551616", "18446744073709551615", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
