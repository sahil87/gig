package clis

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/roles"
)

//go:embed shipped/*.yaml
var shippedFS embed.FS

const (
	userDirName = "clis"
	fileExt     = ".yaml"
)

// Set is the merged, flattened collection of shipped and user definitions.
type Set struct {
	defs     map[string]*Definition
	invalid  map[string]string // CLI name -> user file that was skipped
	Warnings []string          // skipped files, one line each, without "warning:"
	DirError error             // directory read failure, reported by doctor
}

// Load builds the Set from the shipped definitions plus <root>/clis/*.yaml.
// Invalid user files are skipped with a warning and never fail the load
// (Constitution III); a shipped definition of the same name stays in effect.
func Load(root string) (*Set, error) {
	s := &Set{defs: map[string]*Definition{}, invalid: map[string]string{}, Warnings: []string{}}
	shipped, err := loadShipped()
	if err != nil {
		return nil, err
	}
	merged := make(map[string]*entry, len(shipped))
	for name, e := range shipped {
		merged[name] = e
	}
	for name, e := range s.loadUser(filepath.Join(root, userDirName)) {
		merged[name] = e // a user file replaces the shipped one wholesale
	}
	s.flattenAll(merged, shipped)
	return s, nil
}

// flattenAll resolves every entry through `extends`. A user entry that fails
// at flatten time is skipped as a whole: the shipped definition of that name
// takes its place (or the name is removed when there is none) and everything
// is flattened again, so dependents resolve against the definitions actually
// in effect and are not blamed for their parent's failure.
func (s *Set) flattenAll(merged, shipped map[string]*entry) {
	for {
		defs, failing := map[string]*Definition{}, map[string]error{}
		for _, name := range sortedKeys(merged) {
			if d, err := flatten(name, merged); err != nil {
				failing[name] = err
			} else {
				defs[name] = d
			}
		}
		progressed := false
		for _, name := range sortedKeys(merged) {
			err, failed := failing[name]
			if !failed || !blamed(name, merged, failing) {
				continue
			}
			s.skip(merged[name].path, name, err)
			if fallback, ok := shipped[name]; ok {
				merged[name] = fallback
			} else {
				delete(merged, name)
			}
			progressed = true
		}
		if !progressed {
			s.defs = defs
			return
		}
	}
}

// blamed reports whether name's failure is its own: its parent is not failing
// (or it has none), or it sits on an extends cycle. A failing entry whose
// parent also fails is a dependent and gets another chance once the parent is
// settled. Only user entries are ever blamed, since shipped ones cannot fail.
func blamed(name string, merged map[string]*entry, failing map[string]error) bool {
	e := merged[name]
	if e.source != SourceUser {
		return false
	}
	_, parentFailing := failing[e.raw.Extends]
	return e.raw.Extends == "" || !parentFailing || onCycle(name, merged)
}

// onCycle reports whether following extends from name leads back to name.
func onCycle(name string, merged map[string]*entry) bool {
	cur := name
	for range merged {
		e, ok := merged[cur]
		if !ok || e.raw.Extends == "" {
			return false
		}
		if cur = e.raw.Extends; cur == name {
			return true
		}
	}
	return false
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
		r, err := decode(data)
		if err == nil {
			err = r.validate()
		}
		if err != nil { // a build defect, not a user error
			return nil, fmt.Errorf("shipped definition %s: %w", f.Name(), err)
		}
		out[strings.TrimSuffix(f.Name(), fileExt)] = &entry{raw: r, source: SourceShipped}
	}
	return out, nil
}

// loadUser reads every valid definition under dir; a missing dir is empty.
func (s *Set) loadUser(dir string) map[string]*entry {
	out := map[string]*entry{}
	files, err := config.ReadOptionalDir(dir)
	if err != nil {
		s.DirError = err
		return out
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), fileExt) {
			continue
		}
		name := strings.TrimSuffix(f.Name(), fileExt)
		path := filepath.Join(dir, f.Name())
		r, err := readUserFile(name, path)
		if err != nil {
			s.skip(path, name, err)
			continue
		}
		out[name] = &entry{raw: r, source: SourceUser, path: path}
	}
	return out
}

func readUserFile(name, path string) (raw, error) {
	if !roles.ValidName(name) {
		return raw{}, fmt.Errorf("%q is not a valid CLI name", name)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return raw{}, err
	}
	r, err := decode(data)
	if err != nil {
		return raw{}, err
	}
	return r, r.validate()
}

func (s *Set) skip(path, name string, err error) {
	s.invalid[name] = path
	s.Warnings = append(s.Warnings, fmt.Sprintf("skipping %s: %v", path, err))
}

func sortedKeys(m map[string]*entry) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// List returns every definition sorted by name.
func (s *Set) List() []*Definition {
	out := make([]*Definition, 0, len(s.defs))
	for _, name := range s.Names() {
		out = append(out, s.defs[name])
	}
	return out
}

// Names returns the known CLI names, sorted.
func (s *Set) Names() []string {
	names := make([]string, 0, len(s.defs))
	for n := range s.defs {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Lookup returns the definition called name, or an error naming the known
// CLIs (and the skipped file, when an invalid definition is why it is missing).
func (s *Set) Lookup(name string) (*Definition, error) {
	if d, ok := s.defs[name]; ok {
		return d, nil
	}
	msg := fmt.Sprintf("unknown CLI %q (known: %s)", name, strings.Join(s.Names(), ", "))
	if path, ok := s.invalid[name]; ok {
		msg += fmt.Sprintf("; its definition %s is invalid and was skipped", path)
	}
	return nil, fmt.Errorf("%s", msg)
}
