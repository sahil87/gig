// Package resolve answers "which CLI, model and effort plays this role here?".
//
// Until presets arrive every lookup uses one built-in assignment, which is
// exactly the shipped preset `claude`.
package resolve

import (
	"fmt"
	"path/filepath"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/roles"
)

// Layer names, in the order they take precedence.
const (
	LayerFlag   = "flag"
	LayerPreset = "preset"
	LayerCLI    = "cli"
	layerNone   = ""
)

// Field keys used in a source layer's `set`.
const (
	FieldCLI    = "cli"
	FieldModel  = "model"
	FieldEffort = "effort"
)

// BuiltinPreset is the name reported for the built-in assignment.
const BuiltinPreset = "claude"

// defaultCLI is the CLI used when neither a flag nor the preset names one.
const defaultCLI = "claude"

// RolePick is what a preset sets for one role.
type RolePick struct{ CLI, Model, Effort string }

// builtin is the shipped preset `claude`: session and worker on Claude Code.
var builtin = map[string]RolePick{
	roles.Session: {CLI: defaultCLI},
	roles.Worker:  {CLI: defaultCLI},
}

// Flags are the one-launch overrides. Empty means not given.
type Flags struct{ CLI, Model, Effort string }

// Command is the substituted argv for starting and running the agent.
type Command struct {
	Start  []string `json:"start"`
	Run    []string `json:"run,omitempty"` // absent when the CLI has no headless form
	Prompt string   `json:"prompt"`
}

// Origin records which layer supplied each field, for the human display.
type Origin struct{ CLI, Model, Effort string }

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
	Set   map[string]string `json:"set"`
}

// Outcome is a Decision with the evidence behind it.
type Outcome struct {
	Decision Decision
	Sources  []Source
	Warnings []string // without the "warning:" prefix
}

// Resolve implements resolution steps 1, 4, 5 and 6 on the built-in assignment.
// cwd supplies {dir}.
func Resolve(role string, flags Flags, defs *clis.Set, cwd string) (*Outcome, error) {
	var warnings []string
	registered := roles.IsShipped(role)
	if !registered {
		warnings = append(warnings, fmt.Sprintf("role %q is not registered; resolving it as a worker", role))
	}

	presetCLI := pick(builtin, role).CLI
	cliName, cliLayer := flags.CLI, LayerFlag
	switch {
	case cliName != "":
	case presetCLI != "":
		cliName, cliLayer = presetCLI, LayerPreset
	default:
		cliName, cliLayer = defaultCLI, layerNone
	}
	def, err := defs.Lookup(cliName)
	if err != nil {
		return nil, err
	}

	entry := roleEntry(def, role)
	// Preset model/effort apply unless --cli replaced the CLI the preset chose.
	replaced := flags.CLI != "" && flags.CLI != presetCLI
	model, modelLayer := choose(flags.Model, presetField(role, replaced, FieldModel), entry.Model)
	effort, effortLayer := choose(flags.Effort, presetField(role, replaced, FieldEffort), entry.Effort)

	hasEffort := clis.HasPlaceholder(def.Start, clis.PlaceholderEffort) || clis.HasPlaceholder(def.Run, clis.PlaceholderEffort)
	if flags.Effort != "" && !hasEffort {
		warnings = append(warnings, fmt.Sprintf("CLI %q takes no effort; --effort ignored", cliName))
		effort, effortLayer = "", layerNone
	}

	vars := clis.Vars{Model: model, Effort: effort, Dir: filepath.Base(cwd), Role: role}
	d := Decision{
		Role: role, Registered: registered, Preset: BuiltinPreset,
		CLI: cliName, Model: model, Effort: effort,
		Command:     Command{Start: clis.Substitute(def.Start, vars), Prompt: def.Prompt},
		Env:         copyEnv(def.Env),
		Can:         def.Can,
		SkillPrefix: def.SkillPrefix,
		Origin:      Origin{CLI: cliLayer, Model: modelLayer, Effort: effortLayer},
	}
	if len(def.Run) > 0 {
		d.Command.Run = clis.Substitute(def.Run, vars)
	}
	return &Outcome{Decision: d, Sources: sources(flags, presetCLI, cliName, entry), Warnings: warnings}, nil
}

// pick returns the preset's pick for role, falling back to worker's when the
// role is not session and has none of its own.
func pick(preset map[string]RolePick, role string) RolePick {
	if p, ok := preset[role]; ok {
		return p
	}
	if role != roles.Session {
		return preset[roles.Worker]
	}
	return RolePick{}
}

func presetField(role string, replaced bool, field string) string {
	if replaced {
		return ""
	}
	p := builtin[role] // a role the preset does not list takes nothing from it
	if field == FieldModel {
		return p.Model
	}
	return p.Effort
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

func sources(flags Flags, presetCLI, cliName string, entry clis.RoleEntry) []Source {
	return []Source{
		{Layer: LayerFlag, Set: nonEmpty(map[string]string{FieldCLI: flags.CLI, FieldModel: flags.Model, FieldEffort: flags.Effort})},
		{Layer: LayerPreset, Name: BuiltinPreset, Set: nonEmpty(map[string]string{FieldCLI: presetCLI})},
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
