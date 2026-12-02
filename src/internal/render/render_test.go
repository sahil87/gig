package render

import "testing"

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"codex":       "codex",
		"-m":          "-m",
		"a=b":         "a=b",
		"my model":    "'my model'",
		"it's":        `'it'\''s'`,
		"":            "''",
		"$HOME":       "'$HOME'",
		"gpt-5.6-sol": "gpt-5.6-sol",
		"{model}":     "'{model}'",
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
}
