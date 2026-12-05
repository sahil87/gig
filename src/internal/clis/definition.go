// Package clis loads and validates agent CLI definitions: one YAML file per
// CLI, shipped inside the binary or supplied by the user.
package clis

import "github.com/sahil87/gig/internal/roles"

// Source says where a definition came from.
const (
	SourceShipped = "shipped"
	SourceUser    = "user"
)

// Prompt delivery modes (the `prompt` key).
const (
	PromptStdin    = "stdin"
	PromptArgument = "argument"
	PromptFlagPref = "flag:"
)

// RoleEntry is a CLI's default model and effort for one role. Empty means the
// CLI's own default applies.
type RoleEntry struct {
	Model  string `yaml:"model,omitempty" json:"model,omitempty"`
	Effort string `yaml:"effort,omitempty" json:"effort,omitempty"`
}

// Can describes what a CLI supports.
type Can struct {
	Run    bool     `yaml:"run" json:"run"`
	Effort []string `yaml:"effort,omitempty" json:"effort,omitempty"`
	Resume bool     `yaml:"resume" json:"resume"`
	Native bool     `yaml:"native" json:"native"`
}

// Discover says how a CLI's models are discovered: by one of the built-in
// readers (Reader) or by running a command (Argv). Exactly one is set.
type Discover struct {
	Reader string   `yaml:"reader,omitempty" json:"reader,omitempty"`
	Argv   []string `yaml:"argv,omitempty" json:"argv,omitempty"`
}

// Configured reports whether d specifies a discovery reader or command.
func (d *Discover) Configured() bool {
	return d != nil && (d.Reader != "" || d.Argv != nil)
}

// Process describes the executable a CLI runs as. Comm and Version carry
// their defaults ([binary] and [binary, --version]) once flattened.
type Process struct {
	Binary  string   `yaml:"binary" json:"binary"`
	Comm    []string `yaml:"comm,omitempty" json:"comm,omitempty"`
	Host    string   `yaml:"host,omitempty" json:"host,omitempty"`
	Version []string `yaml:"version,omitempty" json:"version,omitempty"`
}

// Definition is one agent CLI definition after `extends` has been flattened.
type Definition struct {
	Name        string
	Source      string
	Path        string // user definitions only
	Description string
	Extends     string
	Start       []string
	Run         []string // empty when the CLI has no headless form
	Prompt      string
	Roles       map[string]RoleEntry
	Can         Can
	Env         map[string]string // $NAME references, never values
	SkillPrefix string
	Discover    *Discover // nil when the CLI has no model discovery
	Process     *Process  // nil when the definition carries no process facts
}

// RoleEntry returns the role's entry, or its parent's when the role has no entry.
func (d *Definition) RoleEntry(role string) RoleEntry {
	if entry, ok := d.Roles[role]; ok {
		return entry
	}
	if parent := roles.Parent(role); parent != "" {
		return d.Roles[parent]
	}
	return RoleEntry{}
}

// Summary is the one-line view `gig clis` lists: enough to pick a CLI.
type Summary struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description"`
	Extends     string `json:"extends,omitempty"`
	Can         Can    `json:"can"`
	Installed   bool   `json:"installed"`
}

// Summary returns the list view of d.
func (d *Definition) Summary() Summary {
	return Summary{Name: d.Name, Source: d.Source, Path: d.Path, Description: d.Description, Extends: d.Extends, Can: d.Can}
}

// Full is the `gig clis show` view: the flattened definition with its
// placeholders left unsubstituted.
type Full struct {
	Name        string               `json:"name"`
	Source      string               `json:"source"`
	Path        string               `json:"path,omitempty"`
	Description string               `json:"description"`
	Extends     string               `json:"extends,omitempty"`
	Start       []string             `json:"start"`
	Run         []string             `json:"run,omitempty"`
	Prompt      string               `json:"prompt"`
	Roles       map[string]RoleEntry `json:"roles"`
	Can         Can                  `json:"can"`
	Env         map[string]string    `json:"env"`
	SkillPrefix string               `json:"skill_prefix"`
	Discover    *Discover            `json:"discover,omitempty"`
	Process     *Process             `json:"process,omitempty"`
	Installed   bool                 `json:"installed"`
}

// Full returns the show view of d.
func (d *Definition) Full() Full {
	return Full{
		Name: d.Name, Source: d.Source, Path: d.Path, Description: d.Description,
		Extends: d.Extends, Start: d.Start, Run: d.Run, Prompt: d.Prompt,
		Roles: d.Roles, Can: d.Can, Env: d.Env, SkillPrefix: d.SkillPrefix,
		Discover: d.Discover, Process: d.Process,
	}
}

// YAMLView is the flattened definition as the human `clis show` prints it
// (the name and source go in a comment line above it).
type YAMLView struct {
	Description string               `yaml:"description"`
	Extends     string               `yaml:"extends,omitempty"`
	Start       []string             `yaml:"start"`
	Run         []string             `yaml:"run,omitempty"`
	Prompt      string               `yaml:"prompt"`
	Roles       map[string]RoleEntry `yaml:"roles,omitempty"`
	Can         Can                  `yaml:"can"`
	Env         map[string]string    `yaml:"env,omitempty"`
	SkillPrefix string               `yaml:"skill_prefix"`
	Discover    *Discover            `yaml:"discover,omitempty"`
	Process     *Process             `yaml:"process,omitempty"`
}

// YAMLView returns the printable form of d.
func (d *Definition) YAMLView() YAMLView {
	return YAMLView{
		Description: d.Description, Extends: d.Extends, Start: d.Start, Run: d.Run,
		Prompt: d.Prompt, Roles: d.Roles, Can: d.Can, Env: d.Env,
		SkillPrefix: d.SkillPrefix, Discover: d.Discover, Process: d.Process,
	}
}
