package clis

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SkillDirs is one CLI's skill directories as `gig skills dirs` reports them:
// user directories expanded to absolute paths at call time, and project
// directories left as written (relative to a repository root). Both arrays are
// always present.
type SkillDirs struct {
	CLI     string   `json:"cli"`
	Dirs    []string `json:"dirs"`
	Project []string `json:"project"`
}

// SkillDirsRows returns the rows `gig skills dirs` prints. With a CLI name it
// is that CLI, installed or not; with no name it is every definition that is
// installed (per the supplied predicate) and carries skills, in List order.
func (s *Set) SkillDirsRows(cli string, installed func(*Definition) bool) ([]SkillDirs, error) {
	var chosen []*Definition
	if cli != "" {
		def, err := s.Lookup(cli)
		if err != nil {
			return nil, err
		}
		chosen = append(chosen, def)
	} else {
		for _, def := range s.List() {
			if def.Skills != nil && installed(def) {
				chosen = append(chosen, def)
			}
		}
	}
	rows := make([]SkillDirs, 0, len(chosen))
	for _, def := range chosen {
		row, err := SkillDirsFor(def)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// SkillDirsFor expands def's skills for the current environment. A definition
// with no skills key yields empty lists.
//
// Reading the *agent CLI's* home variable (CLAUDE_CONFIG_DIR, CODEX_HOME and
// so on) is a fact about that CLI, not a gig preference, so Constitution VI
// does not apply.
func SkillDirsFor(def *Definition) (SkillDirs, error) {
	out := SkillDirs{CLI: def.Name, Dirs: []string{}, Project: []string{}}
	if def.Skills == nil {
		return out, nil
	}
	for _, entry := range def.Skills.Dirs {
		expanded, err := ExpandSkillDir(entry)
		if err != nil {
			return out, err
		}
		out.Dirs = append(out.Dirs, expanded)
	}
	out.Project = append(out.Project, def.Skills.Project...)
	return out, nil
}

// ExpandSkillDir expands one user skill directory: ~ and ~/… use $HOME, and
// ${NAME:-default} uses $NAME when it is set, non-empty and absolute, otherwise
// the default (~-expanded). A relative override is treated as unset, so every
// user row stays absolute.
func ExpandSkillDir(entry string) (string, error) {
	if m := envDirRE.FindStringSubmatch(entry); m != nil {
		prefix, rest := os.Getenv(m[1]), entry[len(m[0]):]
		if !filepath.IsAbs(prefix) {
			expanded, err := expandHome(m[2])
			if err != nil {
				return "", err
			}
			prefix = expanded
		}
		return prefix + rest, nil
	}
	return expandHome(entry)
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", errors.New("cannot expand ~: $HOME is not set")
	}
	return home + path[1:], nil
}
