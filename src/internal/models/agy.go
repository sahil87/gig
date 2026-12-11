package models

import (
	"bytes"
	"fmt"
	"strings"
)

// agyEfforts is the effort vocabulary agy names (`agy --help`: none, low,
// medium, high, xhigh, max), in the order a family's levels are listed.
var agyEfforts = []string{"none", "low", "medium", "high", "xhigh", "max"}

// agyFamily is one model family: the `<family>-<level>` ids folded together.
type agyFamily struct {
	row    Row
	levels map[string]bool
}

// discoverAgy lists the models of the installed agy CLI. `agy models` prints a
// banner on stderr and one `<id>\t<label>` line per model on stdout; agy takes
// a family id and a separate --effort, so the `<family>-<level>` variants fold
// into one row per family (see foldAgy). agy names no default.
func discoverAgy(env environment) ([]Row, string, error) {
	stdout, err := runBounded(env, "agy", "models")
	if err != nil {
		return nil, "", fmt.Errorf("agy models: %w", err)
	}
	return foldAgy(parseAgyModels(stdout)), "", nil
}

// agyModel is one parsed `agy models` line.
type agyModel struct{ id, label string }

// parseAgyModels reads the tab-separated lines, skipping blank lines and any
// line without a tab.
func parseAgyModels(stdout []byte) []agyModel {
	var models []agyModel
	for _, line := range strings.Split(string(bytes.TrimSpace(stdout)), "\n") {
		id, label, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		id = strings.TrimSpace(id)
		if !ok || id == "" {
			continue
		}
		models = append(models, agyModel{id: id, label: strings.TrimSpace(label)})
	}
	return models
}

// splitAgyLevel splits an id ending in `-<level>` into its family and level.
func splitAgyLevel(id string) (family, level string, ok bool) {
	for _, candidate := range agyEfforts {
		if family, found := strings.CutSuffix(id, "-"+candidate); found && family != "" {
			return family, candidate, true
		}
	}
	return "", "", false
}

// foldAgy turns agy's model list into rows. An id ending in `-<level>` joins
// the row of its family, which sits where the family is first seen, with the
// levels listed in vocabulary order and the first variant's label minus its
// trailing "(<Level>)". An id equal to a family's name is that family's own id
// (agy's default level) and adds nothing. Any other id is its own row, with no
// efforts, because agy refuses --effort for it.
func foldAgy(models []agyModel) []Row {
	families := map[string]*agyFamily{}
	for _, m := range models {
		if family, level, ok := splitAgyLevel(m.id); ok {
			f := families[family]
			if f == nil {
				f = &agyFamily{row: Row{ID: family, Label: agyFamilyLabel(m.label, level), Source: SourceTool}, levels: map[string]bool{}}
				families[family] = f
			}
			f.levels[level] = true
		}
	}
	rows := make([]Row, 0, len(models))
	emitted := map[string]bool{}
	for _, m := range models {
		family, _, isVariant := splitAgyLevel(m.id)
		switch {
		case isVariant:
		case families[m.id] != nil:
			family = m.id // the family's own id
		default:
			rows = append(rows, Row{ID: m.id, Label: m.label, Efforts: []string{}, Source: SourceTool})
			continue
		}
		if emitted[family] {
			continue
		}
		emitted[family] = true
		f := families[family]
		f.row.Efforts = []string{}
		for _, level := range agyEfforts {
			if f.levels[level] {
				f.row.Efforts = append(f.row.Efforts, level)
			}
		}
		rows = append(rows, f.row)
	}
	return rows
}

// agyFamilyLabel is label without a trailing " (<Level>)" naming level, in any
// case: "Gemini 4 Carbon (Medium)" is the family "Gemini 4 Carbon".
func agyFamilyLabel(label, level string) string {
	open := strings.LastIndex(label, " (")
	if open < 0 || !strings.HasSuffix(label, ")") {
		return label
	}
	if strings.EqualFold(label[open+2:len(label)-1], level) {
		return label[:open]
	}
	return label
}
