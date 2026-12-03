package clis

import "strings"

// Vars are the values substituted into `start` and `run`.
type Vars struct {
	Model  string
	Effort string
	Dir    string // basename of the directory gig was called from
	Role   string
}

// StartNeedsResolution reports whether substitution can change the executable.
func (d *Definition) StartNeedsResolution() bool {
	if len(d.Start) == 0 {
		return false
	}
	if placeholderRE.MatchString(d.Start[0]) {
		return true
	}
	// Dropping an empty placeholder argument can also drop its preceding flag.
	return len(d.Start) > 1 && strings.HasPrefix(d.Start[0], "-") && placeholderRE.MatchString(d.Start[1])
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
