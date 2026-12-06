// Package aliases holds the words that expand to a role in the root shorthand
// `gig <word>`. It ships three defaults and overlays the user's aliases.yaml.
package aliases

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/roles"
)

// Source labels `gig alias ls` shows for an entry.
const (
	SourceShipped  = "shipped"
	SourceUser     = "user"
	SourceDisabled = "disabled"
	SourceShadowed = "shadowed"
)

const (
	fileName   = "aliases.yaml"
	keyAliases = "aliases"
)

// shipped are the aliases built into the binary.
var shipped = []Entry{
	{Name: "quick", Role: roles.Fast},
	{Name: "research", Role: roles.Session},
	{Name: "think", Role: roles.Session},
}

// Entry is one alias as `gig alias ls` shows it.
type Entry struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Source string `json:"source"`
}

// Roles is what the alias package asks about role names: whether a name is
// known, and the names a diagnostic lists, in order.
type Roles struct {
	Known func(string) bool
	Names []string
}

// Set is the effective alias set: the shipped defaults overlaid by the user
// file. Warnings are the file's skipped parts, without "warning:".
type Set struct {
	Warnings []string

	listed    []Entry
	effective map[string]string // alias -> role
}

// Load reads <root>/aliases.yaml over the shipped defaults. Reading is
// fail-open (Constitution III): a file that cannot be read, parsed or shaped
// as an aliases mapping is skipped whole with a warning, and a bad entry is
// skipped alone. A missing file or an empty root means the defaults only.
// Ineffective shipped defaults are dropped silently; the user file's
// ineffective entries warn.
func Load(root string, known Roles, reserved map[string]struct{}) *Set {
	set := &Set{effective: map[string]string{}}
	entries, warnings, err := read(Path(root))
	if err != nil {
		set.warn("skipping %s: %v", Path(root), err)
	}
	set.Warnings = append(set.Warnings, warnings...)

	rows := map[string]Entry{}
	for _, e := range shipped {
		if why := ineffective(e.Name, e.Role, known, reserved); why != "" {
			rows[e.Name] = Entry{e.Name, e.Role, SourceShadowed}
			continue
		}
		rows[e.Name] = Entry{e.Name, e.Role, SourceShipped}
		set.effective[e.Name] = e.Role
	}

	for _, name := range sortedKeys(entries) {
		role := entries[name]
		if role == nil {
			if e, ok := shippedAlias(name); ok {
				rows[name] = Entry{name, e.Role, SourceDisabled}
				delete(set.effective, name)
			}
			continue
		}
		if why := ineffective(name, *role, known, reserved); why != "" {
			set.warn("%s: %s; ignored", fileName, why)
			continue
		}
		rows[name] = Entry{name, *role, SourceUser}
		set.effective[name] = *role
	}

	for _, name := range sortedKeys(rows) {
		set.listed = append(set.listed, rows[name])
	}
	return set
}

func (s *Set) warn(format string, args ...any) {
	s.Warnings = append(s.Warnings, fmt.Sprintf(format, args...))
}

// Lookup returns the role name expands to and whether it expands at all.
func (s *Set) Lookup(name string) (string, bool) {
	role, ok := s.effective[name]
	return role, ok
}

// Effective returns a copy of the alias -> role map.
func (s *Set) Effective() map[string]string {
	out := make(map[string]string, len(s.effective))
	for name, role := range s.effective {
		out[name] = role
	}
	return out
}

// EffectiveNames returns the effective alias names, sorted.
func (s *Set) EffectiveNames() []string { return sortedKeys(s.effective) }

// ByRole returns the effective aliases that target role, sorted.
func (s *Set) ByRole(role string) []string {
	var names []string
	for name, target := range s.effective {
		if target == role {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// List returns every shipped and user row, sorted by alias name: effective
// shipped aliases, user entries, and shipped aliases that are disabled or
// shadowed. Ignored user entries are not listed; they appear as warnings.
func (s *Set) List() []Entry {
	return append([]Entry{}, s.listed...)
}

// Path is where the user's aliases live under root, or "" when root is "".
func Path(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, fileName)
}

// Add makes name expand to role in <root>/aliases.yaml, writing atomically
// with the keys sorted. It is idempotent. Adding a shipped alias with its
// shipped target removes the user entry, re-enabling it, and the file is
// deleted when no entry remains. Every refusal writes nothing.
func Add(root, name, role string, known Roles, reserved map[string]struct{}) error {
	if Path(root) == "" {
		return fmt.Errorf("$HOME is not set; cannot locate config (~/.config/gig)")
	}
	if !roles.ValidName(name) {
		return fmt.Errorf("invalid alias name %q", name)
	}
	if !roles.ValidName(role) {
		return fmt.Errorf("invalid role name %q", role)
	}
	if _, isReserved := reserved[name]; isReserved {
		return fmt.Errorf("%q is a gig command and cannot be an alias", name)
	}
	if known.Known(name) {
		return fmt.Errorf("%q is a role and cannot be an alias", name)
	}
	if !known.Known(role) {
		return fmt.Errorf("%q is not a known role (known: %s)", role, strings.Join(known.Names, ", "))
	}
	entries, err := readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	if shipped, ok := shippedAlias(name); ok && shipped.Role == role {
		if _, present := entries[name]; !present {
			return nil
		}
		delete(entries, name)
	} else {
		if current, ok := entries[name]; ok && current != nil && *current == role {
			return nil
		}
		value := role
		entries[name] = &value
	}
	return write(Path(root), entries)
}

// Remove makes name stop expanding. A user-only alias loses its entry; a
// shipped alias, repointed or not, is disabled with null. An already-disabled
// shipped alias is left alone. A name that is neither is refused.
func Remove(root, name string, known Roles, reserved map[string]struct{}) error {
	if Path(root) == "" {
		return fmt.Errorf("$HOME is not set; cannot locate config (~/.config/gig)")
	}
	entries, err := readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	if _, ok := shippedAlias(name); ok {
		if current, present := entries[name]; present && current == nil {
			return nil
		}
		entries[name] = nil
	} else if _, ok := entries[name]; ok {
		delete(entries, name)
	} else {
		return fmt.Errorf("%q is not an alias", name)
	}
	return write(Path(root), entries)
}

// ineffective says why an alias does not expand, or "" when it does.
// Precedence is command > known role > alias, and no alias points at another.
func ineffective(name, role string, known Roles, reserved map[string]struct{}) string {
	if _, isReserved := reserved[name]; isReserved {
		return fmt.Sprintf("%q is a gig command", name)
	}
	if known.Known(name) {
		return fmt.Sprintf("%q is a role", name)
	}
	if !known.Known(role) {
		return fmt.Sprintf("%q points at %q, which is not a known role", name, role)
	}
	return ""
}

func shippedAlias(name string) (Entry, bool) {
	for _, e := range shipped {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

// fileYAML gives the file its stable shape: keys sorted by name, a disabled
// shipped alias as null.
type fileYAML struct {
	Aliases map[string]*string `yaml:"aliases"`
}

// read parses the alias file. A missing file or empty root is empty with no
// error. A file that does not parse, or that is not a mapping with a mapping
// under `aliases`, is an error the caller reports as a whole-file skip.
func read(path string) (map[string]*string, []string, error) {
	entries := map[string]*string{}
	if path == "" {
		return entries, nil, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return entries, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) { // an empty file aliases nothing
			return entries, nil, nil
		}
		return nil, nil, fmt.Errorf("invalid YAML: %s", firstLine(err.Error()))
	}
	if len(doc.Content) == 0 {
		return entries, nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("expected a mapping with the key %q", keyAliases)
	}
	var warnings []string
	found := false
	pairs := root.Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i].Value, pairs[i+1]
		if key != keyAliases {
			warnings = append(warnings, fmt.Sprintf("%s: key %q ignored", fileName, key))
			continue
		}
		found = true
		if !isMapping(value) {
			return nil, nil, fmt.Errorf("the key %q must hold a mapping of alias names", keyAliases)
		}
		warnings = append(warnings, readAliases(value, entries)...)
	}
	if !found {
		return nil, nil, fmt.Errorf("expected a mapping with the key %q", keyAliases)
	}
	return entries, warnings, nil
}

func isMapping(node *yaml.Node) bool {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return true // `aliases:` with nothing under it
	}
	return node.Kind == yaml.MappingNode
}

// readAliases reads the `aliases` mapping into entries and returns warnings
// for the entries it ignored.
func readAliases(node *yaml.Node, entries map[string]*string) []string {
	var warnings []string
	pairs := node.Content
	for i := 0; i+1 < len(pairs); i += 2 {
		name, value := pairs[i].Value, pairs[i+1]
		switch {
		case !roles.ValidName(name):
			warnings = append(warnings, fmt.Sprintf("%s: %q is not a valid alias name; ignored", fileName, name))
		case value.Kind == yaml.ScalarNode && value.Tag == "!!null":
			entries[name] = nil
		case value.Kind == yaml.ScalarNode && roles.ValidName(value.Value):
			role := value.Value
			entries[name] = &role
		case value.Kind == yaml.ScalarNode:
			warnings = append(warnings, fmt.Sprintf("%s: %q must name a role; %q is not a valid role name; ignored", fileName, name, value.Value))
		default:
			warnings = append(warnings, fmt.Sprintf("%s: %q must be a role name or null; ignored", fileName, name))
		}
	}
	return warnings
}

// readForUpdate reads the file as the base of a rewrite and refuses when it
// cannot be parsed or the reader skipped parts of it, so a rewrite never
// discards what the reader did not keep.
func readForUpdate(root string, known Roles, reserved map[string]struct{}) (map[string]*string, error) {
	path := Path(root)
	entries, warnings, err := read(path)
	switch {
	case err != nil:
		return nil, refuseUpdate(path, err.Error())
	case len(warnings) > 0:
		return nil, refuseUpdate(path, warnings[0])
	}
	// Effectiveness is a read-time judgement too: an ignored entry blocks a
	// rewrite just as a bad name does.
	for _, name := range sortedKeys(entries) {
		if role := entries[name]; role != nil {
			if why := ineffective(name, *role, known, reserved); why != "" {
				return nil, refuseUpdate(path, fmt.Sprintf("%s: %s; ignored", fileName, why))
			}
		}
	}
	return entries, nil
}

func refuseUpdate(path, why string) error {
	return fmt.Errorf("cannot update %s: %s; fix or remove the file first", path, why)
}

// write stores entries atomically, deleting the file when nothing remains.
func write(path string, entries map[string]*string) error {
	if len(entries) == 0 {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cannot remove %s: %w", path, err)
		}
		return nil
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(fileYAML{Aliases: entries}); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	if err := config.AtomicWrite(path, buf.Bytes()); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
