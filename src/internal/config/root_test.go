package config

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestRoot_IsUnderHomeAndIgnoresXDG(t *testing.T) {
	t.Setenv("HOME", "/tmp/h")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/x")
	got, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/tmp/h", ".config", "gig"); got != want {
		t.Errorf("Root() = %q, want %q", got, want)
	}
}

func TestRoot_UnsetHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/x")
	if _, err := Root(); !errors.Is(err, ErrHomeNotSet) {
		t.Errorf("err = %v, want ErrHomeNotSet", err)
	}
}
