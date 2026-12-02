// Package render formats gig's human (non-JSON) output.
package render

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/resolve"
)

// columnGap is the padding between aligned columns.
const columnGap = 3

// Source labels shown in the last column of `gig who`.
const (
	labelShipped      = "shipped"
	labelUnregistered = "unregistered"
	labelBuiltIn      = "built-in"
	labelCLIDefault   = "cli default"
	labelNoHeadless   = "(CLI has no headless form)"
	emptyValue        = "-"
)

var shellSafeRE = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// Quote shell-quotes one argument for display, so a printed command can be
// pasted into a shell.
func Quote(arg string) string {
	if shellSafeRE.MatchString(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// QuoteArgv shell-quotes and joins an argument list.
func QuoteArgv(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		parts[i] = Quote(a)
	}
	return strings.Join(parts, " ")
}

// Who renders a decision as aligned columns: field, value, source.
func Who(d resolve.Decision) string {
	roleLabel := labelShipped
	if !d.Registered {
		roleLabel = labelUnregistered
	}
	cliName := "cli " + d.CLI
	rows := [][3]string{
		{"role", d.Role, roleLabel},
		{"preset", d.Preset, labelBuiltIn},
		{"cli", d.CLI, originLabel(d.Origin.CLI, d.Preset, cliName, "--cli")},
		{"model", orDash(d.Model), originLabel(d.Origin.Model, d.Preset, cliName, "--model")},
		{"effort", orDash(d.Effort), originLabel(d.Origin.Effort, d.Preset, cliName, "--effort")},
		{"prompt", d.Command.Prompt, cliName},
	}
	fieldW, valueW := 0, 0
	for _, r := range rows {
		fieldW, valueW = max(fieldW, len(r[0])), max(valueW, len(r[1]))
	}
	fieldW += columnGap
	valueW += columnGap

	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%-*s%-*s%s\n", fieldW, r[0], valueW, r[1], r[2])
	}
	fmt.Fprintf(&b, "%-*s%s\n", fieldW, "start", QuoteArgv(d.Command.Start))
	if len(d.Command.Run) == 0 {
		fmt.Fprintf(&b, "%-*s%-*s%s\n", fieldW, "run", valueW, emptyValue, labelNoHeadless)
	} else {
		fmt.Fprintf(&b, "%-*s%s\n", fieldW, "run", QuoteArgv(d.Command.Run))
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return emptyValue
	}
	return s
}

// originLabel turns the layer that supplied a field into its source label.
func originLabel(layer, preset, cliName, flag string) string {
	switch layer {
	case resolve.LayerFlag:
		return flag
	case resolve.LayerPreset:
		return "preset " + preset
	case resolve.LayerCLI:
		return cliName
	}
	// No layer set it: for the CLI itself that is the fallback default, for
	// model and effort it is the CLI's own default.
	return labelCLIDefault
}

// CLIList renders `gig clis` as aligned NAME / SOURCE / DESCRIPTION columns.
func CLIList(defs []*clis.Definition) string {
	nameW, srcW := len("NAME"), len("SOURCE")
	for _, d := range defs {
		nameW, srcW = max(nameW, len(d.Name)), max(srcW, len(d.Source))
	}
	nameW += columnGap
	srcW += columnGap
	var b strings.Builder
	fmt.Fprintf(&b, "%-*s%-*s%s\n", nameW, "NAME", srcW, "SOURCE", "DESCRIPTION")
	for _, d := range defs {
		fmt.Fprintf(&b, "%-*s%-*s%s\n", nameW, d.Name, srcW, d.Source, d.Description)
	}
	return b.String()
}

// CLIShow renders `gig clis show`: a comment naming the definition and where
// it came from, then the flattened definition as YAML.
func CLIShow(d *clis.Definition) (string, error) {
	where := d.Source
	if d.Source == clis.SourceUser {
		where = fmt.Sprintf("%s: %s", clis.SourceUser, d.Path)
	}
	var body strings.Builder
	enc := yaml.NewEncoder(&body)
	enc.SetIndent(2)
	if err := enc.Encode(d.YAMLView()); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return fmt.Sprintf("# %s (%s)\n%s", d.Name, where, body.String()), nil
}
