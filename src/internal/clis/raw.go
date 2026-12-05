package clis

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/roles"
)

// raw is one definition file as written, before `extends` is flattened. Fields
// are optional here because a child may inherit them; validate checks what a
// single file can be checked for on its own.
type raw struct {
	Description string               `yaml:"description"`
	Extends     string               `yaml:"extends"`
	Start       []string             `yaml:"start"`
	Run         []string             `yaml:"run"`
	Prompt      string               `yaml:"prompt"`
	Roles       map[string]RoleEntry `yaml:"roles"`
	Can         rawCan               `yaml:"can"`
	Env         map[string]string    `yaml:"env"`
	SkillPrefix string               `yaml:"skill_prefix"`
	Discover    *Discover            `yaml:"discover"`
	Process     *Process             `yaml:"process"`
}

// rawCan keeps "unset" apart from "false" so `can` merges per field.
type rawCan struct {
	Run    *bool    `yaml:"run"`
	Effort []string `yaml:"effort"`
	Resume *bool    `yaml:"resume"`
	Native *bool    `yaml:"native"`
}

// The placeholders a `start` or `run` argument may carry.
const (
	PlaceholderModel  = "{model}"
	PlaceholderEffort = "{effort}"
	PlaceholderDir    = "{dir}"
	PlaceholderRole   = "{role}"
)

var (
	placeholderRE = regexp.MustCompile(`\{[^{}]*\}`)
	envRefRE      = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)
	flagPromptRE  = regexp.MustCompile("^" + regexp.QuoteMeta(PromptFlagPref) + `\S+$`)
)

func knownPlaceholder(p string) bool {
	switch p {
	case PlaceholderModel, PlaceholderEffort, PlaceholderDir, PlaceholderRole:
		return true
	}
	return false
}

// decode parses one definition file strictly: unknown keys are errors.
func decode(data []byte) (raw, error) {
	var r raw
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil && !errors.Is(err, io.EOF) {
		return raw{}, fmt.Errorf("invalid YAML: %s", oneLine(err.Error()))
	}
	return r, nil
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}

// validate checks everything a single file can be checked for on its own.
// start is only required here when the file extends nothing; flatten checks
// the merged result.
func (r raw) validate() error {
	if r.Extends != "" && !roles.ValidName(r.Extends) {
		return fmt.Errorf("extends %q is not a valid CLI name", r.Extends)
	}
	if r.Extends == "" && len(r.Start) == 0 {
		return errors.New("start is required and must not be empty")
	}
	if err := checkPlaceholders("start", r.Start); err != nil {
		return err
	}
	if err := checkPlaceholders("run", r.Run); err != nil {
		return err
	}
	if err := checkPrompt(r.Prompt); err != nil {
		return err
	}
	if err := checkDiscover(r.Discover); err != nil {
		return err
	}
	if err := checkProcess(r.Process); err != nil {
		return err
	}
	for role := range r.Roles {
		if !roles.ValidName(role) {
			return fmt.Errorf("roles: %q is not a valid role name", role)
		}
	}
	// A literal value may be a secret, so only the key is ever named.
	for key, val := range r.Env {
		if !envRefRE.MatchString(val) {
			return fmt.Errorf("env %q must be a $NAME reference, not a literal value", key)
		}
	}
	return nil
}

func checkPlaceholders(field string, argv []string) error {
	for _, a := range argv {
		for _, p := range placeholderRE.FindAllString(a, -1) {
			if !knownPlaceholder(p) {
				return fmt.Errorf("%s: unknown placeholder %s (allowed: {model}, {effort}, {dir}, {role})", field, p)
			}
		}
	}
	return nil
}

// checkProcess validates the process facts a definition may carry: the PATH
// executable, the names the running process reports, the interpreter it runs
// under as a script, and the argv that prints its version.
func checkProcess(p *Process) error {
	if p == nil {
		return nil
	}
	if p.Binary == "" || strings.Contains(p.Binary, "/") {
		return errors.New("process.binary is required and must be a bare executable name with no slash")
	}
	for _, comm := range p.Comm {
		if !validProcessName(comm) {
			return fmt.Errorf("process.comm %q must be a non-empty name with no slash or whitespace", comm)
		}
	}
	if p.Host != "" && !validProcessName(p.Host) {
		return fmt.Errorf("process.host %q must be a non-empty name with no slash or whitespace", p.Host)
	}
	if p.Version != nil {
		if len(p.Version) == 0 || p.Version[0] == "" {
			return errors.New("process.version must be a command: a non-empty list whose first element is not empty")
		}
		for _, a := range p.Version {
			if ph := placeholderRE.FindString(a); ph != "" {
				return fmt.Errorf("process.version: %s is not allowed (process.version takes no placeholders)", ph)
			}
		}
	}
	return nil
}

// validProcessName accepts a single process name: no slash, no whitespace.
func validProcessName(name string) bool {
	return name != "" && !strings.Contains(name, "/") && strings.IndexFunc(name, unicode.IsSpace) < 0
}

func checkPrompt(p string) error {
	switch {
	case p == "", p == PromptStdin, p == PromptArgument, flagPromptRE.MatchString(p):
		return nil
	}
	return fmt.Errorf("prompt %q must be stdin, argument or flag:<name>", p)
}

// The built-in discovery readers a definition's `discover.reader` may name.
const (
	ReaderClaude = "claude"
	ReaderCodex  = "codex"
	ReaderKimi   = "kimi"
)

// Readers lists the known readers, in the order error messages name them.
var Readers = []string{ReaderClaude, ReaderCodex, ReaderKimi}

// checkDiscover validates one `discover` value: exactly one of a known reader
// or a command, with no placeholders in the command. An empty value (`{}`) is
// valid and means no discovery.
func checkDiscover(d *Discover) error {
	if d == nil {
		return nil
	}
	if d.Reader != "" && d.Argv != nil {
		return errors.New("discover must set reader or argv, not both")
	}
	if d.Reader != "" && !slices.Contains(Readers, d.Reader) {
		return fmt.Errorf("discover.reader %q is not a known reader (known: %s)", d.Reader, strings.Join(Readers, ", "))
	}
	if d.Argv == nil {
		return nil
	}
	if len(d.Argv) == 0 || d.Argv[0] == "" {
		return errors.New("discover.argv must be a command: a non-empty list whose first element is not empty")
	}
	for _, a := range d.Argv {
		if p := placeholderRE.FindString(a); p != "" {
			return fmt.Errorf("discover.argv: %s is not allowed (discover.argv takes no placeholders)", p)
		}
	}
	return nil
}
