package roles

import (
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	for _, ok := range []string{"a", "A9", "_x", "review", "a-b_c", strings.Repeat("a", 64)} {
		if !ValidName(ok) {
			t.Errorf("ValidName(%q) = false", ok)
		}
	}
	for _, bad := range []string{"", "-x", ".x", "a b", "a/b", strings.Repeat("a", 65)} {
		if ValidName(bad) {
			t.Errorf("ValidName(%q) = true", bad)
		}
	}
}

func TestIsShipped(t *testing.T) {
	for _, r := range []string{"session", "orchestrator", "worker", "review", "quick"} {
		if !IsShipped(r) {
			t.Errorf("IsShipped(%q) = false", r)
		}
	}
	if IsShipped("foo") || IsShipped("") {
		t.Error("unknown names must not be shipped")
	}
}
