package presets

import (
	"embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/roles"
	"github.com/sahil87/gig/internal/suggest"
)

//go:embed shipped/*.yaml
var shippedFS embed.FS

const (
	// Default is the preset used when nothing names one.
	Default = "claude"

	userDirName = "presets"
	fileExt     = ".yaml"
)

// entry is one preset definition and where it came from.
type entry struct {
	preset Preset
	source string
	path   string // user and repo presets
}

type loadWarning struct {
	source  string
	message string
	file    string // path of a file whose replacement clears this warning
}

// Set is every preset visible from one working directory: shipped, the repo's
// and the user's, with the user's winning a name over the repo's and neither
// able to redefine a shipped one.
type Set struct {
	Warnings     []string       // all loading problems in report order, without "warning:"
	UserWarnings []string       // problems from presets/
	RepoWarnings []string       // problems from the selected gig.yaml
	DirError     error          // directory read error, including a missing directory
	Machine      config.Machine // config.yaml
	Repo         RepoFile       // the nearest gig.yaml

	root         string
	entries      map[string]*entry // every effective definition, usable or not
	repoEntries  map[string]*entry // includes definitions shadowed by user presets
	flat         map[string]Flat   // the usable ones, flattened
	loadWarnings []loadWarning     // diagnostics from reading files, before flattening
}

// Load reads the shipped presets, <root>/presets/*.yaml, <root>/config.yaml
// and, when cwd is known, the nearest gig.yaml. Loading is fail-open
// (Constitution III): an invalid file or entry is skipped with a warning,
// and a preset whose `extends` is broken is treated as undefined, with a warning.
func Load(root, cwd string) (*Set, error) {
	shipped, err := loadShipped()
	if err != nil {
		return nil, err
	}
	s := &Set{root: root, entries: shipped}
	user := s.loadUser(filepath.Join(root, userDirName))
	s.Machine = config.ReadMachine(root)
	for _, message := range s.Machine.Warnings {
		s.loadWarnings = append(s.loadWarnings, loadWarning{message: message, file: s.Machine.Path})
	}
	if cwd != "" {
		s.repoEntries = s.loadRepo(cwd)
	}
	for _, layer := range []map[string]*entry{s.repoEntries, user} { // later layers win a name
		for name, e := range layer {
			s.entries[name] = e
		}
	}
	s.flattenAll()
	return s, nil
}

func (s *Set) warn(source, format string, args ...any) {
	s.loadWarnings = append(s.loadWarnings, loadWarning{source: source, message: fmt.Sprintf(format, args...)})
}

func (s *Set) addWarning(source, warning string) {
	s.Warnings = append(s.Warnings, warning)
	switch source {
	case SourceUser:
		s.UserWarnings = append(s.UserWarnings, warning)
	case SourceRepo:
		s.RepoWarnings = append(s.RepoWarnings, warning)
	}
}

func (s *Set) warnReserved(source, name, path string) {
	s.warn(source, "preset %q in %s ignored: shipped presets cannot be redefined", name, path)
}

func loadShipped() (map[string]*entry, error) {
	files, err := shippedFS.ReadDir("shipped")
	if err != nil {
		return nil, err
	}
	out := map[string]*entry{}
	for _, f := range files {
		data, err := shippedFS.ReadFile("shipped/" + f.Name())
		if err != nil {
			return nil, err
		}
		p, err := decodeYAML(data)
		if err != nil { // a build defect, not a user error
			return nil, fmt.Errorf("shipped preset %s: %w", f.Name(), err)
		}
		out[strings.TrimSuffix(f.Name(), fileExt)] = &entry{preset: p, source: SourceShipped}
	}
	return out, nil
}

var shippedNames = func() map[string]bool {
	set, err := loadShipped()
	if err != nil {
		panic(err) // the embedded files are checked by the tests
	}
	names := map[string]bool{}
	for n := range set {
		names[n] = true
	}
	return names
}()

// isShippedName reports whether name is one of the reserved shipped presets.
func isShippedName(name string) bool { return shippedNames[name] }

// loadUser reads every valid preset under dir; a missing dir is empty.
func (s *Set) loadUser(dir string) map[string]*entry {
	out := map[string]*entry{}
	files, err := os.ReadDir(dir)
	if err != nil {
		s.DirError = err
		return out
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), fileExt) || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		name := strings.TrimSuffix(f.Name(), fileExt)
		path := filepath.Join(dir, f.Name())
		switch {
		case !roles.ValidName(name):
			s.warn(SourceUser, "skipping %s: %q is not a valid preset name", path, name)
		case isShippedName(name):
			s.warnReserved(SourceUser, name, path)
		default:
			p, err := readUserFile(path)
			if err != nil {
				s.loadWarnings = append(s.loadWarnings, loadWarning{
					source: SourceUser, message: fmt.Sprintf("skipping %s: %v", path, err), file: path,
				})
				continue
			}
			out[name] = &entry{preset: p, source: SourceUser, path: path}
		}
	}
	return out
}

func readUserFile(path string) (Preset, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Preset{}, err
	}
	return decodeYAML(data)
}

// flattenAll resolves every definition through `extends`; one that cannot be
// resolved is left out of the usable set with a warning.
func (s *Set) flattenAll() {
	s.Warnings, s.UserWarnings, s.RepoWarnings = []string{}, nil, nil
	for _, warning := range s.loadWarnings {
		s.addWarning(warning.source, warning.message)
	}
	s.flat = map[string]Flat{}
	for _, name := range sortedNames(s.entries) {
		flat, err := flatten(name, s.get)
		if err != nil {
			entry := s.entries[name]
			s.addWarning(entry.source, fmt.Sprintf("preset %q%s is unusable: %v", name, entry.where(), err))
			continue
		}
		s.flat[name] = flat
	}
}

// AfterWrite returns the preset set and warnings as they are after a write
// or as they would be after saving a checked draft.
func (s *Set) AfterWrite(w Written) *Set {
	view := w.View
	next := *s
	next.entries = maps.Clone(s.entries)
	var updatedConfig string
	if from := w.movedFrom; from != "" {
		if repo := s.repoEntries[from]; repo != nil {
			next.entries[from] = repo
		} else {
			delete(next.entries, from)
		}
		for name, p := range w.repointed {
			repointed := *s.entries[name]
			repointed.preset = p
			next.entries[name] = &repointed
		}
		if s.IsDefault(from) {
			updatedConfig = s.Machine.Path
			next.Machine = config.Machine{Preset: view.Name, Path: updatedConfig}
		}
	}
	next.entries[view.Name] = &entry{
		preset: Preset{Description: view.Description, Extends: view.Extends, Roles: maps.Clone(view.Roles)},
		source: SourceUser,
		path:   view.Path,
	}
	next.loadWarnings = slices.DeleteFunc(slices.Clone(s.loadWarnings), func(warning loadWarning) bool {
		return warning.file != "" && (warning.file == view.Path || warning.file == updatedConfig)
	})
	next.flattenAll()
	return &next
}

// where renders " in <path>" for presets that live in a file.
func (e *entry) where() string {
	if e.path == "" {
		return ""
	}
	return " in " + e.path
}

func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// get finds a definition in the combined namespace, usable or not.
func (s *Set) get(name string) (Preset, bool) {
	e, ok := s.entries[name]
	if !ok {
		return Preset{}, false
	}
	return e.preset, true
}

// Lookup returns the flattened preset called name. A preset that is undefined
// or unusable is not found.
func (s *Set) Lookup(name string) (Flat, bool) {
	f, ok := s.flat[name]
	return f, ok
}

// Names returns the usable preset names, sorted.
func (s *Set) Names() []string { return sortedNames(s.flat) }

// UnknownError is the error for a name that is not a usable preset.
func (s *Set) UnknownError(name string) error {
	names := s.Names()
	clause := ""
	if nearest, ok := suggest.Nearest(name, names); ok {
		clause = suggest.Clause(nearest)
	}
	return fmt.Errorf("unknown preset %q%s (known: %s)", name, clause, strings.Join(names, ", "))
}

// Entry is one usable preset as defined, with where it came from.
type Entry struct {
	Name   string
	Source string
	Path   string // user and repo presets
	Preset Preset
}

// Entry returns the usable preset called name.
func (s *Set) Entry(name string) (Entry, bool) {
	if _, ok := s.flat[name]; !ok {
		return Entry{}, false
	}
	e := s.entries[name]
	return Entry{name, e.source, e.path, e.preset}, true
}

// List returns every usable preset sorted by name. A definition that another
// one shadows, or that was ignored, is not listed.
func (s *Set) List() []Entry {
	out := make([]Entry, 0, len(s.flat))
	for _, name := range s.Names() {
		e, _ := s.Entry(name)
		out = append(out, e)
	}
	return out
}

// IsDefault reports whether name is the machine default.
func (s *Set) IsDefault(name string) bool { return s.Machine.Preset == name }

// UserPresetsAssigning lists, sorted, the user presets whose own `roles`
// assign role. Shipped and repo presets are not the user's to change, so they
// are not counted.
func (s *Set) UserPresetsAssigning(role string) []string {
	var out []string
	for _, name := range sortedNames(s.entries) {
		e := s.entries[name]
		if _, ok := e.preset.Roles[role]; ok && e.source == SourceUser {
			out = append(out, name)
		}
	}
	return out
}

// Listing is the `gig preset ls` view of one preset.
type Listing struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description"`
	Extends     string `json:"extends,omitempty"`
	Default     bool   `json:"default"`
	Builtin     bool   `json:"builtin"`
}

// View is the `gig preset show` view: the preset as written, not flattened.
type View struct {
	Name        string              `json:"name"`
	Source      string              `json:"source"`
	Path        string              `json:"path,omitempty"`
	Default     bool                `json:"default"`
	Description string              `json:"description"`
	Extends     string              `json:"extends,omitempty"`
	Roles       map[string]RolePick `json:"roles"`
}

// Listing returns e's list view.
func (e Entry) Listing(isDefault bool) Listing {
	return Listing{e.Name, e.Source, e.Path, e.Preset.Description, e.Preset.Extends, isDefault, e.Name == Default}
}

// View returns e's show view.
func (e Entry) View(isDefault bool) View {
	roles := e.Preset.Roles
	if roles == nil {
		roles = map[string]RolePick{}
	}
	return View{e.Name, e.Source, e.Path, isDefault, e.Preset.Description, e.Preset.Extends, roles}
}

// Listings returns the list view of every usable preset.
func (s *Set) Listings() []Listing {
	entries := s.List()
	out := make([]Listing, len(entries))
	for i, e := range entries {
		out[i] = e.Listing(s.IsDefault(e.Name))
	}
	return out
}
