package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/config"
)

// CacheTTL is how long a cache entry stays fresh.
const CacheTTL = 24 * time.Hour

const (
	cacheSchema = 1
	stateName   = "gig"
	modelsDir   = "models"
	entryExt    = ".json"
)

// StateDir is where gig keeps droppable state: $XDG_STATE_HOME/gig when that
// variable is set to an absolute path, else $HOME/.local/state/gig. This is
// the one XDG variable gig reads, and only for the model cache, which can be
// deleted at any time at the cost of one re-discovery (toolkit config-home
// standard). The config root is not affected.
func StateDir() (string, error) {
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, stateName), nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("$HOME is not set; cannot locate the model cache (~/.local/state/gig)")
	}
	return filepath.Join(home, ".local", "state", stateName), nil
}

// entryPath is the cache file of one CLI under the state dir.
func entryPath(stateDir, cli string) string {
	return filepath.Join(stateDir, modelsDir, cli+entryExt)
}

// Known returns the definition's models and any cached models for its current
// discover spec. It uses entries of any age without refreshing them.
func Known(def *clis.Definition) []Row {
	if def.Discover.Configured() {
		if dir, err := StateDir(); err == nil {
			entry, err := readEntry(entryPath(dir, def.Name))
			if err == nil && entry != nil && entry.sameSpec(*def.Discover) {
				return Merge(entry.found(), def)
			}
		}
	}
	return Merge(Found{}, def)
}

// KnownEfforts returns the efforts Known lists for model without running discovery.
func KnownEfforts(def *clis.Definition, model string) []string {
	for _, row := range Known(def) {
		if row.ID == model {
			return row.Efforts
		}
	}
	return nil
}

// Entry is one CLI's cache file: what discovery returned (before the merge
// with the definition's models, so definition edits show at once), when, and
// for which discover spec.
type Entry struct {
	Schema    int           `json:"schema"`
	CLI       string        `json:"cli"`
	FetchedAt time.Time     `json:"fetched_at"`
	Discover  clis.Discover `json:"discover"`
	Default   string        `json:"default"`
	Models    []Row         `json:"models"`
}

// sameSpec reports whether the entry was written for spec.
func (e *Entry) sameSpec(spec clis.Discover) bool {
	return e.Discover.Reader == spec.Reader && slices.Equal(e.Discover.Argv, spec.Argv)
}

// fresh reports whether the entry can be served without discovering: it was
// written for spec, less than CacheTTL ago, and not in the future.
func (e *Entry) fresh(spec clis.Discover, now time.Time) bool {
	age := now.Sub(e.FetchedAt)
	return e.sameSpec(spec) && age >= 0 && age < CacheTTL
}

// found is the entry's content as discovery returned it.
func (e *Entry) found() Found { return Found{Default: e.Default, Models: e.Models} }

// readEntry reads the entry at path: nil with no error when there is none, an
// error naming the file when it cannot be used.
func readEntry(path string) (*Entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the model cache entry %s: %w", path, err)
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("ignoring the corrupt model cache entry %s: %w", path, err)
	}
	if e.Schema != cacheSchema || e.FetchedAt.IsZero() {
		return nil, fmt.Errorf("ignoring the model cache entry %s: not a schema-%d entry", path, cacheSchema)
	}
	return &e, nil
}

// writeEntry replaces the entry at path atomically.
func writeEntry(path string, e Entry) error {
	e.Schema = cacheSchema
	e.FetchedAt = e.FetchedAt.UTC().Truncate(time.Second)
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return config.AtomicWrite(path, append(data, '\n'))
}
