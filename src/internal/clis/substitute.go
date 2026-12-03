package clis

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/sahil87/gig/internal/roles"
)

// Vars are the values substituted into `start` and `run`.
type Vars struct {
	Model  string
	Effort string
	Dir    string // basename of the directory gig was called from
	Role   string
}

// StartForInstallCheck uses the definition's session defaults to find the
// executable, including when an empty placeholder drops an argument. If cwd
// is empty, read it only when {dir} can affect the installed check.
func (d *Definition) StartForInstallCheck(cwd string) ([]string, error) {
	session := d.RoleEntry(roles.Session)
	vars := Vars{Role: roles.Session, Model: session.Model, Effort: session.Effort}
	if HasPlaceholder(d.Start, PlaceholderDir) {
		// Substitution and argument dropping leave a literal non-flag
		// executable in place regardless of the directory value.
		first := d.Start[0]
		if cwd == "" && (placeholderRE.MatchString(first) || strings.HasPrefix(first, "-")) {
			var err error
			cwd, err = os.Getwd()
			if err != nil {
				return nil, err
			}
		}
		if cwd != "" {
			vars.Dir = filepath.Base(cwd)
		}
	}
	return Substitute(d.Start, vars), nil
}

// Substitute fills the placeholders in argv. An argument holding a placeholder
// whose value is empty is dropped; when the argument just before it is a bare
// flag (starts with "-" and holds no placeholder of its own) that flag goes too.
func Substitute(argv []string, v Vars) []string {
	values := map[string]string{
		PlaceholderModel:  v.Model,
		PlaceholderEffort: v.Effort,
		PlaceholderDir:    v.Dir,
		PlaceholderRole:   v.Role,
	}
	keep := make([]bool, len(argv))
	for i := range keep {
		keep[i] = true
	}
	for i, a := range argv {
		if !hasEmptyPlaceholder(a, values) {
			continue
		}
		keep[i] = false
		if i > 0 && strings.HasPrefix(argv[i-1], "-") && len(placeholderRE.FindAllString(argv[i-1], -1)) == 0 {
			keep[i-1] = false
		}
	}
	out := make([]string, 0, len(argv))
	for i, a := range argv {
		if keep[i] {
			out = append(out, replacePlaceholders(a, values))
		}
	}
	return out
}

func hasEmptyPlaceholder(arg string, values map[string]string) bool {
	for _, p := range placeholderRE.FindAllString(arg, -1) {
		if values[p] == "" {
			return true
		}
	}
	return false
}

func replacePlaceholders(arg string, values map[string]string) string {
	return placeholderRE.ReplaceAllStringFunc(arg, func(p string) string { return values[p] })
}

// HasPlaceholder reports whether any argument in argv contains p.
func HasPlaceholder(argv []string, p string) bool {
	for _, a := range argv {
		if strings.Contains(a, p) {
			return true
		}
	}
	return false
}
