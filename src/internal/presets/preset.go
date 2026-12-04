// Package presets loads, flattens, validates and writes presets: the only
// saved configuration gig has. A preset assigns an agent CLI, model and effort
// to roles; a scope (the machine's config.yaml, a repo's gig.yaml) stores just
// a preset name.
package presets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/roles"
)

// Where a preset is defined.
const (
	SourceShipped = "shipped"
	SourceUser    = "user"
	SourceRepo    = "repo"
)

// Limits on what a preset may hold.
const (
	MaxChain    = 5   // longest `extends` chain, counting the preset itself
	MaxModelLen = 128 // longest model name, in characters
)

// Field names a preset's role entry may set.
const (
	FieldCLI    = "cli"
	FieldModel  = "model"
	FieldEffort = "effort"
)

// RolePick is what a preset sets for one role. Empty means not set.
type RolePick struct {
	CLI    string `yaml:"cli,omitempty" json:"cli,omitempty"`
	Model  string `yaml:"model,omitempty" json:"model,omitempty"`
	Effort string `yaml:"effort,omitempty" json:"effort,omitempty"`
}

func (p RolePick) empty() bool { return p == RolePick{} }

// overlay returns p with every field q sets replacing p's.
func (p RolePick) overlay(q RolePick) RolePick {
	if q.CLI != "" {
		p.CLI = q.CLI
	}
	if q.Model != "" {
		p.Model = q.Model
	}
	if q.Effort != "" {
		p.Effort = q.Effort
	}
	return p
}

// Preset is one preset as written: before `extends` is flattened.
type Preset struct {
	Description string              `yaml:"description,omitempty" json:"description,omitempty"`
	Extends     string              `yaml:"extends,omitempty" json:"extends,omitempty"`
	Roles       map[string]RolePick `yaml:"roles,omitempty" json:"roles,omitempty"`
}

// clone returns a copy that shares no map with p.
func (p Preset) clone() Preset {
	roles := make(map[string]RolePick, len(p.Roles))
	for r, pick := range p.Roles {
		roles[r] = pick
	}
	p.Roles = roles
	return p
}

// normalize drops roles that set nothing.
func (p *Preset) normalize() {
	for r, pick := range p.Roles {
		if pick.empty() {
			delete(p.Roles, r)
		}
	}
}

// decodeYAML parses one preset strictly: unknown keys and wrong types are
// errors, and structural problems (bad names) are reported.
func decodeYAML(data []byte) (Preset, error) {
	var p Preset
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return Preset{}, fmt.Errorf("invalid YAML: %s", friendly(err))
	}
	return p, p.checkStructure()
}

var (
	unknownKeyRE = regexp.MustCompile(`field (\S+) not found in type \S+`)
	typeNames    = strings.NewReplacer(
		"map[string]presets.RolePick", "the roles map",
		"presets.RolePick", "a role entry",
		"presets.Preset", "a preset",
		"yaml: unmarshal errors:; ", "",
	)
)

// friendly renders a YAML decode error without Go type names: an unknown key
// reads `unknown key "colour"`.
func friendly(err error) string {
	msg := unknownKeyRE.ReplaceAllString(oneLine(err.Error()), `unknown key "$1"`)
	return typeNames.Replace(msg)
}

// ParseJSON parses the preset `gig preset put` reads from stdin: one JSON
// object with the preset's keys. Empty input, malformed JSON, an unknown key or
// a wrong type is a usage error.
func ParseJSON(data []byte) (Preset, error) {
	if !utf8.Valid(data) {
		return Preset{}, envelope.Usage("invalid preset JSON: input contains invalid UTF-8")
	}
	data = bytes.Trim(data, " \t\n\r")
	if len(data) == 0 {
		return Preset{}, envelope.Usage("no preset on stdin: expected one JSON object")
	}
	if data[0] != '{' {
		return Preset{}, envelope.Usage("stdin must be one JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Preset
	if err := dec.Decode(&p); err != nil {
		return Preset{}, envelope.Usage("invalid preset JSON: %v", err)
	}
	// The input is trimmed, so the decoded object must end at its last byte.
	if dec.InputOffset() != int64(len(data)) {
		return Preset{}, envelope.Usage("invalid preset JSON: unexpected data after the object")
	}
	return p, nil
}

// checkStructure is the part of validation that needs no other preset or CLI:
// the names a preset holds must follow the name rule.
func (p Preset) checkStructure() error {
	if p.Extends != "" && !roles.ValidName(p.Extends) {
		return envelope.FieldError(envelope.CodeUsage, fieldExtends, "extends %q is not a valid preset name", p.Extends)
	}
	for _, r := range roleNames(p.Roles) {
		if !roles.ValidName(r) {
			return envelope.FieldError(envelope.CodeUsage, roleFieldPrefix+r, "roles: %q is not a valid role name", r)
		}
	}
	return nil
}

// roleNames lists the roles of m in display order: the shipped roles first, in
// their order, then every other role alphabetically.
func roleNames(m map[string]RolePick) []string {
	var names []string
	for _, r := range roles.Shipped {
		if _, ok := m[r]; ok {
			names = append(names, r)
		}
	}
	var others []string
	for r := range m {
		if !roles.IsShipped(r) {
			others = append(others, r)
		}
	}
	slices.Sort(others)
	return append(names, others...)
}

// Marshal renders p as YAML in the stable key order: description, extends,
// roles (shipped roles first, then alphabetical), and cli, model, effort
// within a role. An empty preset is `{}`.
func Marshal(p Preset) ([]byte, error) {
	root := mapping()
	if p.Description != "" {
		addPair(root, "description", str(p.Description))
	}
	if p.Extends != "" {
		addPair(root, "extends", str(p.Extends))
	}
	if len(p.Roles) > 0 {
		rolesNode := mapping()
		for _, r := range roleNames(p.Roles) {
			addPair(rolesNode, r, pickNode(p.Roles[r]))
		}
		addPair(root, "roles", rolesNode)
	}
	if len(root.Content) == 0 {
		root.Style = yaml.FlowStyle
	}
	var b strings.Builder
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

func pickNode(p RolePick) *yaml.Node {
	n := mapping()
	for _, f := range []struct{ key, value string }{{FieldCLI, p.CLI}, {FieldModel, p.Model}, {FieldEffort, p.Effort}} {
		if f.value != "" {
			addPair(n, f.key, str(f.value))
		}
	}
	return n
}

func mapping() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }

func str(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func addPair(m *yaml.Node, key string, value *yaml.Node) {
	m.Content = append(m.Content, str(key), value)
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}
