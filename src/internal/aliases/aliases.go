// Package aliases holds the words that expand to a role in the root shorthand
// `gig <word>`. It ships three defaults and overlays the user's aliases.yaml.
package aliases

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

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

	for _, name := range slices.Sorted(maps.Keys(entries)) {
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

	for _, name := range slices.Sorted(maps.Keys(rows)) {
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

// EffectiveNames returns the effective alias names, sorted.
func (s *Set) EffectiveNames() []string { return slices.Sorted(maps.Keys(s.effective)) }

// ByRole returns the effective aliases that target role, sorted.
func (s *Set) ByRole(role string) []string {
	var names []string
	for name, target := range s.effective {
		if target == role {
			names = append(names, name)
		}
	}
	slices.Sort(names)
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

// lockSuffix names the sibling file whose flock serializes writers.
const lockSuffix = ".lock"

// lock holds an exclusive cross-process flock for the whole read-modify-write
// of aliases.yaml, so simultaneous adds and removes cannot overwrite each
// other. The lock file is opened without following links, so a planted symlink
// cannot make gig lock a file outside the config root.
func lock(root string) (func(), error) {
	path := Path(root) + lockSuffix
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("cannot create %s: %w", root, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("alias lock %s is not a regular file — refusing to use it", path)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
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
	// The read-only checks come first, so a no-op never needs the lock and
	// creates no directory, lock file or aliases file.
	entries, err := readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	if !addChange(entries, name, role) {
		return nil
	}
	unlock, err := lock(root)
	if err != nil {
		return err
	}
	defer unlock()
	// Another writer may have changed the file while we waited.
	entries, err = readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	if !addChange(entries, name, role) {
		return nil
	}
	if shipped, ok := shippedAlias(name); ok && shipped.Role == role {
		delete(entries, name)
	} else {
		value := role
		entries[name] = &value
	}
	return write(Path(root), entries)
}

// addChange reports whether adding name=role changes the file. Adding a
// shipped alias with its shipped role removes the user entry instead.
func addChange(entries map[string]*string, name, role string) bool {
	if shipped, ok := shippedAlias(name); ok && shipped.Role == role {
		_, present := entries[name]
		return present
	}
	current, ok := entries[name]
	return !(ok && current != nil && *current == role)
}

// Remove makes name stop expanding. A user-only alias loses its entry; a
// shipped alias, repointed or not, is disabled with null. An already-disabled
// shipped alias is left alone. A name that is neither is refused.
func Remove(root, name string, known Roles, reserved map[string]struct{}) error {
	if Path(root) == "" {
		return fmt.Errorf("$HOME is not set; cannot locate config (~/.config/gig)")
	}
	// The read-only checks come first: an already-disabled alias or an
	// unknown name needs no lock and no write.
	entries, err := readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	change, err := removeOutcome(entries, name)
	if err != nil || !change {
		return err
	}
	unlock, err := lock(root)
	if err != nil {
		return err
	}
	defer unlock()
	// Another writer may have changed the file while we waited, so apply the
	// same outcome rules again: a user-only alias it removed meanwhile is now
	// "not an alias", while an already-disabled shipped alias is still a no-op.
	entries, err = readForUpdate(root, known, reserved)
	if err != nil {
		return err
	}
	change, err = removeOutcome(entries, name)
	if err != nil || !change {
		return err
	}
	if _, shipped := shippedAlias(name); shipped {
		entries[name] = nil
	} else {
		delete(entries, name)
	}
	return write(Path(root), entries)
}

// removeOutcome says what removing name does to entries: change the file, or
// not (an already-disabled shipped alias), or refuse because the name is
// neither a shipped alias nor a user entry. Both the pre-lock and under-lock
// checks use it, so they cannot drift.
func removeOutcome(entries map[string]*string, name string) (change bool, err error) {
	if _, ok := shippedAlias(name); ok {
		current, present := entries[name]
		return !(present && current == nil), nil
	}
	if _, present := entries[name]; !present {
		return false, fmt.Errorf("%q is not an alias", name)
	}
	return true, nil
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
// error. A file that does not parse, has more than one YAML document, or is
// not a mapping with a mapping under `aliases`, is an error the caller reports
// as a whole-file skip.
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
	doc, err := singleDocument(data)
	if err != nil {
		return nil, nil, err
	}
	if doc == nil || len(doc.Content) == 0 {
		return entries, nil, nil
	}
	root := doc.Content[0]
	if !plainMapping(root) {
		return nil, nil, fmt.Errorf("expected a plain mapping with the key %q", keyAliases)
	}
	var warnings []string
	seen := map[string]bool{}
	found := false
	pairs := root.Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i], pairs[i+1]
		if !plainString(key) {
			return nil, nil, fmt.Errorf("key %q is not a plain string", key.Value)
		}
		name := key.Value
		if seen[name] {
			warnings = append(warnings, fmt.Sprintf("%s: key %q repeated; ignored", fileName, name))
			continue
		}
		seen[name] = true
		if name != keyAliases {
			warnings = append(warnings, fmt.Sprintf("%s: key %q ignored", fileName, name))
			continue
		}
		found = true
		switch {
		case plainMapping(value):
			warnings = append(warnings, readAliases(value, entries)...)
		case !isNull(value):
			return nil, nil, fmt.Errorf("the key %q must hold a plain mapping of alias names", keyAliases)
		}
	}
	if !found {
		return nil, nil, fmt.Errorf("expected a mapping with the key %q", keyAliases)
	}
	return entries, warnings, nil
}

// plainMapping reports a plain, unanchored, untagged YAML mapping.
func plainMapping(node *yaml.Node) bool {
	return node.Kind == yaml.MappingNode && node.Tag == "!!map" && node.Anchor == ""
}

// singleDocument decodes the file's one YAML document. A second document is an
// error rather than a silent drop a later rewrite would erase.
func singleDocument(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) { // an empty file aliases nothing
			return nil, nil
		}
		line, _, _ := strings.Cut(err.Error(), "\n")
		return nil, fmt.Errorf("invalid YAML: %s", line)
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case errors.Is(err, io.EOF):
		return &doc, nil
	case err != nil:
		line, _, _ := strings.Cut(err.Error(), "\n")
		return nil, fmt.Errorf("invalid YAML: %s", line)
	}
	return nil, fmt.Errorf("multiple YAML documents")
}

// readAliases reads the `aliases` mapping into entries and returns warnings
// for the entries it ignored. Keys must be plain strings, and values plain
// strings or null: an alias, anchor, bool or other typed node is skipped, so
// YAML syntax can never create or repoint an alias by accident.
func readAliases(node *yaml.Node, entries map[string]*string) []string {
	var warnings []string
	seen := map[string]bool{}
	pairs := node.Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i], pairs[i+1]
		if !plainString(key) {
			warnings = append(warnings, fmt.Sprintf("%s: a key must be a plain string; ignored", fileName))
			continue
		}
		name := key.Value
		if !roles.ValidName(name) {
			warnings = append(warnings, fmt.Sprintf("%s: %q is not a valid alias name; ignored", fileName, name))
			continue
		}
		if seen[name] {
			warnings = append(warnings, fmt.Sprintf("%s: duplicate alias %q; ignored", fileName, name))
			continue
		}
		seen[name] = true
		switch {
		case isNull(value):
			entries[name] = nil
		case plainString(value) && roles.ValidName(value.Value):
			role := value.Value
			entries[name] = &role
		case plainString(value):
			warnings = append(warnings, fmt.Sprintf("%s: %q must name a role; %q is not a valid role name; ignored", fileName, name, value.Value))
		default:
			warnings = append(warnings, fmt.Sprintf("%s: %q must be a role name or null; ignored", fileName, name))
		}
	}
	return warnings
}

// plainString reports a plain, unanchored string scalar.
func plainString(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Tag == "!!str" && node.Anchor == ""
}

// isNull reports a plain null scalar.
func isNull(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Tag == "!!null" && node.Anchor == ""
}

// readForUpdate reads the file as the base of a rewrite and refuses when it
// cannot be parsed or the reader skipped parts of it, so a rewrite never
// discards what the reader did not keep.
func readForUpdate(root string, known Roles, reserved map[string]struct{}) (map[string]*string, error) {
	path := Path(root)
	entries, warnings, err := read(path)
	switch {
	case err != nil:
		// The refusal names the same text `gig alias ls` warns with.
		return nil, refuseUpdate(path, fmt.Sprintf("skipping %s: %v", path, err))
	case len(warnings) > 0:
		return nil, refuseUpdate(path, warnings[0])
	}
	// Effectiveness is a read-time judgement too: an ignored entry blocks a
	// rewrite just as a bad name does.
	for _, name := range slices.Sorted(maps.Keys(entries)) {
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
