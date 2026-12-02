// Package resolve answers "which CLI, model and effort plays this role here?".
//
// A lookup picks one preset (select.go), flattens it, and reads the role's CLI,
// model and effort from it, then from the CLI's own definition.
package resolve

import (
	"fmt"
	"path/filepath"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/roles"
)

// Layer names, in the order they take precedence.
const (
	LayerFlag   = "flag"
	LayerConfig = "config"
	LayerRepo   = "repo"
	LayerPreset = "preset"
	LayerCLI    = "cli"
	layerNone   = ""
)

// Field keys used in a source layer's `set`.
const (
	FieldCLI    = "cli"
	FieldModel  = "model"
	FieldEffort = "effort"
	FieldPreset = "preset"
)

// Flags are the one-launch overrides. Empty means not given.
type Flags struct{ CLI, Model, Effort, Preset string }

// Command is the substituted argv for starting and running the agent.
type Command struct {
	Start  []string `json:"start"`
	Run    []string `json:"run,omitempty"` // absent when the CLI has no headless form
	Prompt string   `json:"prompt"`
}

// Origin records which layer supplied each field, for the human display. Preset
// is where the selected preset was named (a Preset* constant) and PresetPath is
// the gig.yaml that named it when that is the repo.
type Origin struct{ CLI, Model, Effort, Preset, PresetPath string }

// Decision is the `result` of `gig who`.
type Decision struct {
	Role        string            `json:"role"`
	Registered  bool              `json:"registered"`
	Preset      string            `json:"preset"`
	CLI         string            `json:"cli"`
	Model       string            `json:"model"`
	Effort      string            `json:"effort"`
	Command     Command           `json:"command"`
	Env         map[string]string `json:"env"`
	Can         clis.Can          `json:"can"`
	SkillPrefix string            `json:"skill_prefix"`

	Origin Origin `json:"-"`
}

// Source is one layer that took part in the decision. Layers are listed in
// precedence order and a shadowed value stays visible.
type Source struct {
	Layer string            `json:"layer"`
	Name  string            `json:"name,omitempty"`
	Path  string            `json:"path,omitempty"`
	Set   map[string]string `json:"set"`
}

// Outcome is a Decision with the evidence behind it.
type Outcome struct {
	Decision Decision
	Sources  []Source
	Warnings []string // without the "warning:" prefix
}

// Resolve implements resolution steps 1 to 6. cwd supplies {dir}.
func Resolve(role string, flags Flags, defs *clis.Set, ps *presets.Set, cwd string) (*Outcome, error) {
	var warnings []string
	registered := roles.IsShipped(role)
	if !registered {
		warnings = append(warnings, fmt.Sprintf("role %q is not registered; resolving it as a worker", role))
	}
	sel, selWarnings, err := selectPreset(flags.Preset, ps)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, selWarnings...)

	presetCLI := sel.flat.CLIFor(role)
	cliName, cliLayer := flags.CLI, LayerFlag
	switch {
	case cliName != "":
	case presetCLI != "":
		cliName, cliLayer = presetCLI, LayerPreset
	default:
		cliName, cliLayer = presets.DefaultCLI, layerNone
	}
	def, err := defs.Lookup(cliName)
	if err != nil {
		return nil, err
	}

	entry := roleEntry(def, role)
	// The preset's own model/effort for the role apply unless --cli replaced
	// the CLI the preset chose. They come from roles.<role> only, never from
	// the worker's entry.
	replaced := flags.CLI != "" && flags.CLI != presetCLI
	own := sel.flat.Roles[role]
	model, modelLayer := choose(flags.Model, unlessReplaced(replaced, own.Model), entry.Model)
	effort, effortLayer := choose(flags.Effort, unlessReplaced(replaced, own.Effort), entry.Effort)

	hasEffort := clis.HasPlaceholder(def.Start, clis.PlaceholderEffort) || clis.HasPlaceholder(def.Run, clis.PlaceholderEffort)
	if flags.Effort != "" && !hasEffort {
		warnings = append(warnings, fmt.Sprintf("CLI %q takes no effort; --effort ignored", cliName))
		effort, effortLayer = "", layerNone
	}

	vars := clis.Vars{Model: model, Effort: effort, Dir: filepath.Base(cwd), Role: role}
	d := Decision{
		Role: role, Registered: registered, Preset: sel.name,
		CLI: cliName, Model: model, Effort: effort,
		Command:     Command{Start: clis.Substitute(def.Start, vars), Prompt: def.Prompt},
		Env:         copyEnv(def.Env),
		Can:         def.Can,
		SkillPrefix: def.SkillPrefix,
		Origin:      Origin{CLI: cliLayer, Model: modelLayer, Effort: effortLayer, Preset: sel.origin, PresetPath: sel.path},
	}
	if len(def.Run) > 0 {
		d.Command.Run = clis.Substitute(def.Run, vars)
	}
	layers := sources(flags, ps, sel, presetPick{presetCLI, own}, cliName, entry)
	return &Outcome{Decision: d, Sources: layers, Warnings: warnings}, nil
}

// unlessReplaced hides a preset value when --cli replaced the preset's CLI.
func unlessReplaced(replaced bool, value string) string {
	if replaced {
		return ""
	}
	return value
}

// roleEntry returns the CLI's own entry for role; a non-session role without
// one takes the worker's. A pinned worker value never reaches a role that has
// its own entry.
func roleEntry(def *clis.Definition, role string) clis.RoleEntry {
	if e, ok := def.Roles[role]; ok {
		return e
	}
	if role != roles.Session {
		return def.Roles[roles.Worker]
	}
	return clis.RoleEntry{}
}

// choose returns the first non-empty value and the layer that supplied it.
func choose(flag, preset, cli string) (string, string) {
	switch {
	case flag != "":
		return flag, LayerFlag
	case preset != "":
		return preset, LayerPreset
	case cli != "":
		return cli, LayerCLI
	}
	return "", layerNone
}

// presetPick is what the selected preset supplies for the role being resolved.
type presetPick struct {
	cli string
	own presets.RolePick // roles.<role> of the flattened preset
}

func sources(flags Flags, ps *presets.Set, sel selection, pick presetPick, cliName string, entry clis.RoleEntry) []Source {
	return []Source{
		{Layer: LayerFlag, Set: nonEmpty(map[string]string{
			FieldPreset: flags.Preset, FieldCLI: flags.CLI, FieldModel: flags.Model, FieldEffort: flags.Effort})},
		{Layer: LayerConfig, Set: nonEmpty(map[string]string{FieldPreset: ps.Machine.Preset})},
		{Layer: LayerRepo, Path: ps.Repo.Path, Set: nonEmpty(map[string]string{FieldPreset: ps.Repo.Preset})},
		{Layer: LayerPreset, Name: sel.name, Set: nonEmpty(map[string]string{
			FieldCLI: pick.cli, FieldModel: pick.own.Model, FieldEffort: pick.own.Effort})},
		{Layer: LayerCLI, Name: cliName, Set: nonEmpty(map[string]string{FieldModel: entry.Model, FieldEffort: entry.Effort})},
	}
}

func nonEmpty(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func copyEnv(env map[string]string) map[string]string {
	out := make(map[string]string, len(env))
	for k, v := range env {
		out[k] = v
	}
	return out
}
