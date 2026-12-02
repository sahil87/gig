package resolve

import (
	"fmt"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/roles"
)

// Where the selected preset was named, for the human display.
const (
	OriginFlag    = "flag"
	OriginHook    = "hook"
	OriginConfig  = "config"
	OriginRepo    = "repo"
	OriginBuiltin = "built-in"
)

// selection is the preset step 2 picked.
type selection struct {
	name   string
	origin string // an Origin* constant
	path   string // the gig.yaml, when origin is OriginRepo
	hook   string // the hook that answered, when origin is OriginHook
	detail string // that hook's source text
	flat   presets.Flat
}

// selectPreset implements resolver step 2: the first of --preset, a hook's
// answer, config.yaml's preset, the nearest gig.yaml's preset, and the shipped
// claude. A name in config.yaml or gig.yaml that is not defined (or not usable)
// is skipped with a warning and the next source is tried; an undefined --preset
// is an error. hook is what the hook stage found; it is empty with --preset,
// which starts no hook.
func selectPreset(flag string, ps *presets.Set, hook hooks.Outcome) (selection, []string, error) {
	if flag != "" {
		if !roles.ValidName(flag) {
			return selection{}, nil, envelope.Usage("invalid preset name %q (letters, digits, _ and -; at most 64 characters, not starting with -)", flag)
		}
		flat, ok := ps.Lookup(flag)
		if !ok {
			return selection{}, nil, ps.UnknownError(flag)
		}
		return selection{name: flag, origin: OriginFlag, flat: flat}, nil, nil
	}
	warnings := append([]string(nil), hook.Warnings...)
	if w := hook.Winner; w != nil {
		if flat, ok := ps.Lookup(w.Preset); ok {
			return selection{name: w.Preset, origin: OriginHook, hook: w.Hook, detail: w.Source, flat: flat}, warnings, nil
		}
	}
	if name := ps.Machine.Preset; name != "" {
		if flat, ok := ps.Lookup(name); ok {
			return selection{name: name, origin: OriginConfig, flat: flat}, warnings, nil
		}
		warnings = append(warnings, skipped("config.yaml", name))
	}
	if name := ps.Repo.Preset; name != "" {
		if flat, ok := ps.Lookup(name); ok {
			return selection{name: name, origin: OriginRepo, path: ps.Repo.Path, flat: flat}, warnings, nil
		}
		warnings = append(warnings, skipped(ps.Repo.Path, name))
	}
	flat, ok := ps.Lookup(presets.Default)
	if !ok { // the shipped claude cannot be redefined, so this is a build defect
		return selection{}, nil, fmt.Errorf("the shipped preset %q is missing", presets.Default)
	}
	return selection{name: presets.Default, origin: OriginBuiltin, flat: flat}, warnings, nil
}

func skipped(source, name string) string {
	return fmt.Sprintf("%s names preset %q, which is not defined; skipped", source, name)
}
