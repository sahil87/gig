// Package config locates gig's config root.
package config

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrHomeNotSet is returned when $HOME is unset or empty. The message follows
// the toolkit's hop style so it names both the variable and the location.
var ErrHomeNotSet = errors.New("$HOME is not set; cannot locate config (~/.config/gig)")

// Root returns the config root, $HOME/.config/gig. The location is fixed on
// purpose (toolkit config-home standard): $XDG_CONFIG_HOME is never read and
// os.UserConfigDir is never used.
func Root() (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", ErrHomeNotSet
	}
	return filepath.Join(home, ".config", "gig"), nil
}
