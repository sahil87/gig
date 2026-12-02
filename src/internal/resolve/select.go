package resolve

import (
	"fmt"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/roles"
)

// Where the selected preset was named, for the human display.
const (
	OriginFlag    = "flag"
	OriginConfig  = "config"
	OriginRepo    = "repo"
	OriginBuiltin = "built-in"
)

// selection is the preset step 2 picked.
type selection struct {
	name   string
	origin string // an Origin* constant
	path   string // the gig.yaml, when origin is OriginRepo
	flat   presets.Flat
}

// selectPreset implements resolver step 2: the first of --preset, config.yaml's
// preset, the nearest gig.yaml's preset, and the shipped claude. A name in
// config.yaml or gig.yaml that is not defined (or not usable) is skipped with a
// warning and the next source is tried; an undefined --preset is an error.
func selectPreset(flag string, ps *presets.Set) (selection, []string, error) {
	if flag != "" {
		if !roles.ValidName(flag) {
			return selection{}, nil, envelope.Usage("invalid preset name %q (letters, digits, _ and -; at most 64 characters, not starting with -)", flag)
		}
		flat, ok := ps.Lookup(flag)
		if !ok {
			return selection{}, nil, ps.UnknownError(flag)
		}
		return selection{flag, OriginFlag, "", flat}, nil, nil
	}
	var warnings []string
	if name := ps.Machine.Preset; name != "" {
		if flat, ok := ps.Lookup(name); ok {
			return selection{name, OriginConfig, "", flat}, nil, nil
		}
		warnings = append(warnings, skipped("config.yaml", name))
	}
	if name := ps.Repo.Preset; name != "" {
		if flat, ok := ps.Lookup(name); ok {
			return selection{name, OriginRepo, ps.Repo.Path, flat}, warnings, nil
		}
		warnings = append(warnings, skipped(ps.Repo.Path, name))
	}
	flat, ok := ps.Lookup(presets.Default)
	if !ok { // the shipped claude cannot be redefined, so this is a build defect
		return selection{}, nil, fmt.Errorf("the shipped preset %q is missing", presets.Default)
	}
	return selection{presets.Default, OriginBuiltin, "", flat}, warnings, nil
}

func skipped(source, name string) string {
	return fmt.Sprintf("%s names preset %q, which is not defined; skipped", source, name)
}
