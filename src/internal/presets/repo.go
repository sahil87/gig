package presets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/roles"
)

// RepoFileName is the repo-level file: it may name a preset and define presets.
const RepoFileName = "gig.yaml"

// Keys a repo's gig.yaml may hold; anything else is ignored with a warning.
const (
	keyPreset  = "preset"
	keyPresets = "presets"
)

// gitMarker is the entry that marks a git top level. It is a directory in a
// clone and a file in a worktree, so existence is all that is checked.
const gitMarker = ".git"

// RepoFile is the nearest gig.yaml. Path is empty when none was found.
type RepoFile struct {
	Path   string
	Preset string // the preset it names, "" when none
}

// FindRepoFile returns the path of the nearest gig.yaml: starting at cwd and
// walking up to and including the git top level. The top level is found by
// walking the filesystem for a .git entry, never by running git, so the
// resolve path stays fast (Constitution III). Outside a git repository only cwd
// itself is checked. It returns "" when there is none.
func FindRepoFile(cwd string) string {
	path, _ := findRepoFile(cwd)
	return path
}

// findRepoFile also retains diagnostics about paths skipped on the way to
// the nearest regular file.
func findRepoFile(cwd string) (string, []string) {
	top := gitTopLevel(cwd)
	if top == "" {
		top = cwd // not in a repository: only the working directory counts
	}
	var warnings []string
	for dir := cwd; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, RepoFileName)
		info, err := os.Stat(path)
		switch {
		case err == nil && info.Mode().IsRegular():
			return path, warnings
		case err == nil:
			warnings = append(warnings, fmt.Sprintf("skipping %s: expected a regular file", path))
		case !config.PathAbsent(path, err):
			warnings = append(warnings, err.Error())
		}
		if dir == top || dir == filepath.Dir(dir) {
			return "", warnings
		}
	}
}

// gitTopLevel returns the first directory from cwd upward that holds a .git
// entry, or "" when there is none.
func gitTopLevel(cwd string) string {
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, gitMarker)); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// loadRepo finds and reads the nearest gig.yaml, returning the presets it
// defines. Problems become warnings; the file never fails the load.
func (s *Set) loadRepo(cwd string) map[string]*entry {
	out := map[string]*entry{}
	path, warnings := findRepoFile(cwd)
	s.RepoWarnings = append(s.RepoWarnings, warnings...)
	if path == "" {
		return out
	}
	s.Repo.Path = path
	data, err := os.ReadFile(path)
	if err != nil {
		s.warn(SourceRepo, "skipping %s: %v", path, err)
		return out
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if !errors.Is(err, io.EOF) { // an empty file is fine
			s.warn(SourceRepo, "skipping %s: invalid YAML: %s", path, oneLine(err.Error()))
		}
		return out
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		s.warn(SourceRepo, "skipping %s: expected a mapping with the keys %q and %q", path, keyPreset, keyPresets)
		return out
	}
	pairs := doc.Content[0].Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i].Value, pairs[i+1]
		switch key {
		case keyPreset:
			if err := value.Decode(&s.Repo.Preset); err != nil {
				s.warn(SourceRepo, "%s: key %q ignored: the value must be a preset name", path, key)
			}
		case keyPresets:
			s.readRepoPresets(path, value, out)
		default:
			s.warn(SourceRepo, "%s: key %q ignored", path, key)
		}
	}
	return out
}

// readRepoPresets reads the `presets:` map of a gig.yaml into out.
func (s *Set) readRepoPresets(path string, node *yaml.Node, out map[string]*entry) {
	if node.Kind != yaml.MappingNode {
		s.warn(SourceRepo, "%s: key %q ignored: expected a map of preset names", path, keyPresets)
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		name := node.Content[i].Value
		switch {
		case !roles.ValidName(name):
			s.warn(SourceRepo, "skipping preset %q in %s: not a valid preset name", name, path)
		case isShippedName(name):
			s.warnReserved(SourceRepo, name, path)
		default:
			p, err := decodeNode(node.Content[i+1])
			if err != nil {
				s.warn(SourceRepo, "skipping preset %q in %s: %v", name, path, err)
				continue
			}
			out[name] = &entry{preset: p, source: SourceRepo, path: path}
		}
	}
}

// decodeNode decodes one preset found inside a larger document, strictly.
func decodeNode(n *yaml.Node) (Preset, error) {
	data, err := yaml.Marshal(n)
	if err != nil {
		return Preset{}, fmt.Errorf("invalid YAML: %v", err)
	}
	return decodeYAML(data)
}
