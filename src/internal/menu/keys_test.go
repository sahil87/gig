package menu

import "testing"

func TestDecodeKey(t *testing.T) {
	for _, tc := range []struct {
		input   string
		expired bool
		key     Key
		n       int
	}{
		{"\x1b", false, 0, 0},
		{"\x1b", true, KeyEscape, 1},
		{"\x1b[", false, 0, 0},
		{"\x1b[A", false, KeyUp, 3},
		{"\x1bOB", false, KeyDown, 3},
		{"\x1b[C", false, KeyRight, 3},
		{"\x1b[D", false, KeyLeft, 3},
		{"\x1b[1;5D", false, KeyLeft, 6},
		{"\x1b[3~q", false, 0, 4},
		{"\x1bq", false, KeyEscape, 1},
		{"\x03", false, KeyInterrupt, 1},
		{"\r", false, KeyEnter, 1},
		{"\n", false, KeyEnter, 1},
		{"\x08", false, KeyBackspace, 1},
		{"\x7f", false, KeyBackspace, 1},
		{"\xc3", false, 0, 0},
		{"é", false, 'é', 2},
		{"q", false, 'q', 1},
	} {
		if key, n := decodeKey([]byte(tc.input), tc.expired); key != tc.key || n != tc.n {
			t.Errorf("%q expired=%v: (%d, %d), want (%d, %d)", tc.input, tc.expired, key, n, tc.key, tc.n)
		}
	}
}
