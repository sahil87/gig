package clis

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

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

func checkPrompt(p string) error {
	switch {
	case p == "", p == PromptStdin, p == PromptArgument, flagPromptRE.MatchString(p):
		return nil
	}
	return fmt.Errorf("prompt %q must be stdin, argument or flag:<name>", p)
}
