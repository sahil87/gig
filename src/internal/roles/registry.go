package roles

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
)

// Where a role comes from, and who owns the shipped ones.
const (
	SourceShipped    = "shipped"
	SourceRegistered = "registered"
	shippedOwner     = "gig"
)

// MaxAboutLen is the longest `about` text `gig role add` accepts, in characters.
const MaxAboutLen = 256

const (
	dirName  = "roles.d"
	fileExt  = ".yaml"
	keyRoles = "roles"
	keyAbout = "about"
)

// shippedAbout describes each shipped role in `gig role ls`.
var shippedAbout = map[string]string{
	Session:      "who you talk to",
	Orchestrator: "who coordinates the work",
	Worker:       "who does the work",
	Review:       "who checks the work",
	Quick:        "who does the small stuff",
}

// Entry is one role as `gig role ls` shows it.
type Entry struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	By     []string `json:"by"`
	About  string   `json:"about"`
}

// Registry is the roles gig knows: the shipped ones and those tools registered
// in <root>/roles.d/<tool>.yaml. A role stays registered until every tool that
// registered it has removed it.
type Registry struct {
	Warnings []string // problems found while loading, without "warning:"
	DirError error    // directory read failure, reported by doctor

	owners map[string]map[string]string // role -> tool -> about
}

// registration is a tool's file: role name -> about.
type registration map[string]string

// Load reads every file under <root>/roles.d. Reading is fail-open
// (Constitution III): a missing directory is empty, an unreadable or malformed
// file, or one whose name is not a valid tool name, is skipped whole with a
// warning, and an invalid or shipped role name skips just that entry.
func Load(root string) *Registry {
	r := &Registry{owners: map[string]map[string]string{}}
	dir := filepath.Join(root, dirName)
	files, err := config.ReadOptionalDir(dir)
	if err != nil {
		r.DirError = err
		return r
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), fileExt) || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		tool := strings.TrimSuffix(f.Name(), fileExt)
		path := filepath.Join(dir, f.Name())
		if !ValidName(tool) {
			r.warn("skipping %s: %q is not a valid tool name", path, tool)
			continue
		}
		reg, warnings, err := readRegistration(path)
		r.Warnings = append(r.Warnings, warnings...)
		if err != nil {
			r.warn("skipping %s: %v", path, err)
			continue
		}
		for role, about := range reg {
			if r.owners[role] == nil {
				r.owners[role] = map[string]string{}
			}
			r.owners[role][tool] = about
		}
	}
	return r
}

func (r *Registry) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// readRegistration parses one tool's file. The warnings are about entries and
// keys that were ignored; the error is for a file that cannot be used at all.
func readRegistration(path string) (registration, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) { // an empty file registers nothing
			return registration{}, nil, nil
		}
		return nil, nil, fmt.Errorf("invalid YAML: %s", firstLine(err.Error()))
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("expected a mapping with the key %q", keyRoles)
	}
	label := dirName + "/" + filepath.Base(path)
	reg, warnings := registration{}, []string(nil)
	pairs := doc.Content[0].Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i].Value, pairs[i+1]
		if key != keyRoles {
			warnings = append(warnings, fmt.Sprintf("%s: key %q ignored", label, key))
			continue
		}
		warnings = append(warnings, readRoles(label, value, reg)...)
	}
	return reg, warnings, nil
}

// readRoles reads the `roles` mapping into reg and returns warnings for the
// entries and keys it ignored.
func readRoles(label string, node *yaml.Node, reg registration) []string {
	if node.Kind != yaml.MappingNode {
		if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
			return nil // `roles:` with nothing under it
		}
		return []string{fmt.Sprintf("%s: %q must be a mapping of role names; ignored", label, keyRoles)}
	}
	var warnings []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		name, entry := node.Content[i].Value, node.Content[i+1]
		switch {
		case !ValidName(name):
			warnings = append(warnings, fmt.Sprintf("%s: %q is not a valid role name; ignored", label, name))
		case IsShipped(name):
			warnings = append(warnings, fmt.Sprintf("%s: %q is a shipped role; ignored", label, name))
		default:
			about, w := readAbout(label, name, entry)
			reg[name] = about
			warnings = append(warnings, w...)
		}
	}
	return warnings
}

// readAbout reads one role's entry: a mapping whose only key is `about`.
func readAbout(label, role string, entry *yaml.Node) (string, []string) {
	if entry.Kind == yaml.ScalarNode && entry.Tag == "!!null" {
		return "", nil
	}
	if entry.Kind != yaml.MappingNode {
		return "", []string{fmt.Sprintf("%s: role %q should be a mapping; treated as empty", label, role)}
	}
	about, warnings := "", []string(nil)
	for i := 0; i+1 < len(entry.Content); i += 2 {
		key, value := entry.Content[i].Value, entry.Content[i+1]
		switch {
		case key != keyAbout:
			warnings = append(warnings, fmt.Sprintf("%s: role %q: key %q ignored", label, role, key))
		case value.Kind == yaml.ScalarNode:
			about = value.Value
		default:
			warnings = append(warnings, fmt.Sprintf("%s: role %q: %q must be text; ignored", label, role, keyAbout))
		}
	}
	return about, warnings
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// Known reports whether name is a shipped or a registered role.
func (r *Registry) Known(name string) bool { return IsShipped(name) || r.IsRegistered(name) }

// IsRegistered reports whether at least one tool registered name.
func (r *Registry) IsRegistered(name string) bool { return len(r.owners[name]) > 0 }

// Owners returns the tools that registered name, sorted.
func (r *Registry) Owners(name string) []string { return sortedKeys(r.owners[name]) }

// RegisteredNames returns the registered roles, sorted.
func (r *Registry) RegisteredNames() []string { return sortedKeys(r.owners) }

// Entry returns name as `gig role ls` shows it.
func (r *Registry) Entry(name string) (Entry, bool) {
	if IsShipped(name) {
		return Entry{name, SourceShipped, []string{shippedOwner}, shippedAbout[name]}, true
	}
	if !r.IsRegistered(name) {
		return Entry{}, false
	}
	e := Entry{Name: name, Source: SourceRegistered, By: r.Owners(name)}
	for _, tool := range e.By { // the first non-empty about, in tool-name order
		if about := r.owners[name][tool]; about != "" {
			e.About = about
			break
		}
	}
	return e, true
}

// List returns every known role: the shipped roles in shipped order, then the
// registered ones alphabetically.
func (r *Registry) List() []Entry {
	out := make([]Entry, 0, len(Shipped)+len(r.owners))
	for _, name := range append(append([]string{}, Shipped...), r.RegisteredNames()...) {
		e, _ := r.Entry(name)
		out = append(out, e)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Add registers role for tool in <root>/roles.d/<tool>.yaml and writes only
// that file, atomically. It is idempotent: a role already registered with the
// same about leaves the file alone, and a different about replaces the stored
// one. Shipped roles and names reserved by the caller cannot be registered.
func Add(root, role, tool, about string, reserved map[string]struct{}) error {
	if err := checkNames(role, tool); err != nil {
		return err
	}
	if IsShipped(role) {
		return fmt.Errorf("%q is a shipped role and cannot be registered", role)
	}
	if _, isReserved := reserved[role]; isReserved {
		return fmt.Errorf("%q is a gig command and cannot be registered as a role", role)
	}
	path := Path(root, tool)
	reg, err := readForUpdate(path)
	if err != nil {
		return err
	}
	if current, ok := reg[role]; ok && current == about {
		return nil
	}
	reg[role] = about
	return writeRegistration(path, reg)
}

// Remove drops role from tool's file, deleting the file when it was the last
// role in it. A role the tool did not register is an error.
func Remove(root, role, tool string) error {
	if err := checkNames(role, tool); err != nil {
		return err
	}
	if IsShipped(role) {
		return fmt.Errorf("%q is a shipped role and cannot be removed", role)
	}
	path := Path(root, tool)
	reg, err := readForUpdate(path)
	if err != nil {
		return err
	}
	if _, ok := reg[role]; !ok {
		return fmt.Errorf("role %q is not registered by %q", role, tool)
	}
	delete(reg, role)
	if len(reg) == 0 {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("cannot remove %s: %w", path, err)
		}
		return nil
	}
	return writeRegistration(path, reg)
}

func checkNames(role, tool string) error {
	if !ValidName(role) {
		return fmt.Errorf("invalid role name %q", role)
	}
	if !ValidName(tool) {
		return fmt.Errorf("invalid tool name %q", tool)
	}
	return nil
}

// Path is where tool's registrations live under root.
func Path(root, tool string) string {
	return filepath.Join(root, dirName, tool+fileExt)
}

// readForUpdate reads tool's file as the base of a rewrite. A missing file is
// empty. A file that cannot be parsed, or that the reader had to skip parts of
// (shipped or invalid names, unknown keys, a `roles` that is not a mapping), is
// an error, so a rewrite never discards what the reader did not keep.
func readForUpdate(path string) (registration, error) {
	reg, warnings, err := readRegistration(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return registration{}, nil
	case err != nil:
		return nil, refuseUpdate(path, err.Error())
	case len(warnings) > 0:
		return nil, refuseUpdate(path, warnings[0])
	}
	return reg, nil
}

func refuseUpdate(path, why string) error {
	return fmt.Errorf("cannot update %s: %s; fix or remove the file first", path, why)
}

// roleYAML and registrationYAML give the file its stable shape: roles sorted
// by name, an empty `about` written as `{}`.
type roleYAML struct {
	About string `yaml:"about,omitempty"`
}

type registrationYAML struct {
	Roles map[string]roleYAML `yaml:"roles"`
}

func writeRegistration(path string, reg registration) error {
	doc := registrationYAML{Roles: map[string]roleYAML{}}
	for role, about := range reg {
		doc.Roles[role] = roleYAML{about}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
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
