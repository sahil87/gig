package menu

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sahil87/gig/internal/render"
)

const (
	fixedRows             = 13
	visibleModels         = 9
	pickerRowsBeforeCount = 13
	minModelIDWidth       = 12
	maxModelIDWidth       = 44
	minModelLabelWidth    = 12
	maxModelLabelWidth    = 26
	rowPrefix             = "   "
	typedPrefix           = " typed    "
	runsPrefix            = " runs     "
	tableKeys             = " ↑↓ role   ←→ preset   m model   e effort   x reset   enter start   q quit"
	pickerKeys            = " ↑↓ pick   type to filter   enter choose   esc back"
	loadingKeys           = " esc back"
	loadingText           = "loading models…"
	highlightStyle        = "\x1b[7m"
	accentStyle           = "\x1b[32m"
	warningStyle          = "\x1b[33m"
	resetStyle            = "\x1b[0m"
	legendSeparator       = "   "
)

// MinWidth is the narrowest window the menu opens in, in columns.
const MinWidth = 60

// MinHeight is the number of lines the table needs in a window width
// columns wide: the fixed lines, one per role, and one more when the key
// legend wraps.
func MinHeight(width, roles int) int {
	return fixedRows + roles + len(legendLines(tableKeys, width)) - 1
}

// legendLines wraps a key legend between its keys when it is wider than the
// window, so every key stays visible.
func legendLines(keys string, width int) []string {
	if render.DisplayWidth(keys) <= width {
		return []string{keys}
	}
	var lines []string
	line := ""
	for _, key := range strings.Split(strings.TrimPrefix(keys, " "), legendSeparator) {
		if line != "" && render.DisplayWidth(line+legendSeparator+key) > width {
			lines = append(lines, line)
			line = ""
		}
		if line == "" {
			line = " " + key
		} else {
			line += legendSeparator + key
		}
	}
	return append(lines, line)
}

var tableHeaders = []string{"ROLE", "CLI", "MODEL", "EFFORT"}

// spinnerFrames turn on the loading line while a model lookup runs.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Frame returns explicitly broken lines, each at most width cells, for the
// current view. startArgv is the resolver's preview for an override, or nil
// to use the unmodified row's argv.
func (s *State) Frame(width int, color bool, startArgv []string) []string {
	var lines []string
	switch {
	case s.loading != nil:
		lines = s.loadingFrame(width)
	case s.picker != nil:
		lines = s.modelFrame(width, color)
	default:
		lines = s.tableFrame(width, color, startArgv)
	}
	return append(lines, make([]string, max(0, MinHeight(width, len(s.tabs[0].rows))-len(lines)))...)
}

func (s *State) tableFrame(width int, color bool, startArgv []string) []string {
	lines := []string{
		render.ClipCell(" gig · "+render.EscapeCell(s.dir), width),
		"",
		s.tabStrip(width, color),
		"",
	}
	tab := s.tabs[s.active.tab]
	lines = append(lines, s.roleTable(tab, width, color)...)
	row, sel, ok := s.Current()
	if !ok {
		lines = append(lines, " "+render.ClipCell(render.EscapeCell(tab.message), width-1))
		lines = append(lines, "")
		return append(append(lines, legendLines(tableKeys, width)...), "")
	}
	if startArgv == nil {
		startArgv = row.Command.Start
	}
	source := render.PresetLabel(row.Origin)
	if sel.Preset != "" {
		source = "--preset, this launch only"
	}
	first, second := commandLines(startArgv, width-len(runsPrefix))
	continuation := ""
	if second != "" {
		continuation = strings.Repeat(" ", len(runsPrefix)) + second
	}
	lines = append(lines, "", presetLine(row.Preset, source, width))
	lines = append(lines, typedLines(row, sel, width)...)
	lines = append(lines, runsPrefix+first, continuation, "")
	return append(append(lines, legendLines(tableKeys, width)...),
		style(color, warningStyle, messageLine(s.messageSubject, s.message, width)))
}

func typedArgs(row Row, sel Selection) []string {
	args := []string{"gig"}
	if row.ExplicitStart {
		args = append(args, "start")
	}
	args = append(args, sel.Role)
	for _, flag := range [][2]string{{"-p", sel.Preset}, {"-m", sel.Model}, {"-e", sel.Effort}} {
		if flag[1] != "" {
			args = append(args, flag[0], flag[1])
		}
	}
	return args
}

// typedLines wraps the runnable command with shell line continuations.
// Terminals can then resize without collapsing soft-wrapped menu rows.
func typedLines(row Row, sel Selection, width int) []string {
	const splice = "\\"
	args := typedArgs(row, sel)
	lines := []string{}
	line := typedPrefix
	for i, arg := range args {
		separator := " "
		if i == 0 {
			separator = ""
		}
		budget := width
		if i < len(args)-1 {
			budget -= len(splice)
		}
		word := render.QuoteTerminalArg(arg)
		if render.DisplayWidth(line+separator+word) > budget {
			lines = append(lines, line+splice)
			line = ""
			for render.DisplayWidth(separator+word) > budget {
				head, rest := splitQuotedArg(arg, width-len(splice)-len(separator))
				lines = append(lines, separator+head+splice)
				separator, arg = "", rest
				word = render.QuoteTerminalArg(arg)
			}
		}
		line += separator + word
	}
	return append(lines, line)
}

// splitQuotedArg quotes each fragment independently so a continuation inside
// a single argument does not introduce a space or a newline into its value.
func splitQuotedArg(arg string, width int) (quotedHead, tail string) {
	end := 0
	for next := range arg {
		if render.DisplayWidth(render.QuoteTerminalArg(arg[:next])) > width {
			break
		}
		end = next
	}
	return render.QuoteTerminalArg(arg[:end]), arg[end:]
}

// commandLines prefers wrapping between quoted arguments. An overlong quoted
// token can span both lines, with an ellipsis only when the preview overflows.
func commandLines(argv []string, width int) (first, second string) {
	tokens := make([]string, len(argv))
	for i, arg := range argv {
		tokens[i] = render.QuoteTerminalArg(arg)
	}
	used := -1 // no separator before the first argument
	for i, token := range tokens {
		used += 1 + render.DisplayWidth(token)
		if used > width {
			tail := strings.Join(tokens[i:], " ")
			if i > 0 && render.DisplayWidth(tail) <= width {
				return strings.Join(tokens[:i], " "), tail
			}
			head, tail := render.SplitCell(strings.Join(tokens, " "), width)
			return head, render.ClipCell(tail, width)
		}
	}
	return strings.Join(tokens, " "), ""
}

func (s *State) commonPreset() string {
	here := s.tabs[0].rows
	if len(here) == 0 {
		return ""
	}
	preset := here[0].Preset
	if slices.ContainsFunc(here, func(row Row) bool { return row.Preset != preset }) {
		return ""
	}
	return preset
}

func (s *State) tabStrip(width int, color bool) string {
	budget := width - 5 // leading space and space for arrows at both ends
	common := s.commonPreset()
	labels := make([]string, len(s.tabs))
	for i, tab := range s.tabs {
		name := tab.preset
		if i == 0 {
			name = "here"
		} else if name == "here" {
			name += " (-p)"
		}
		marker := ""
		if tab.preset != "" && tab.preset == common {
			marker = "•"
		}
		// Clip the name, not the marker, so a long preset keeps its dot.
		name = render.ClipCell(render.EscapeCell(name), budget-2-render.DisplayWidth(marker)) + marker
		labels[i] = " " + name + " "
		if i == s.active.tab {
			labels[i] = "[" + name + "]"
		}
	}
	first, last := 0, tabEnd(labels, 0, budget)
	for last <= s.active.tab {
		first++
		last = tabEnd(labels, first, budget)
	}
	labels[s.active.tab] = style(color, highlightStyle, labels[s.active.tab])
	prefix, suffix := "   ", ""
	if first > 0 {
		prefix = " < "
	}
	if last < len(labels) {
		suffix = " >"
	}
	return strings.TrimRight(prefix+strings.Join(labels[first:last], " ")+suffix, " ")
}

// tabEnd returns the first label that would overflow the tab strip.
func tabEnd(labels []string, first, budget int) int {
	used := -1 // no separator before the first label
	for i := first; i < len(labels); i++ {
		used += render.DisplayWidth(labels[i]) + 1
		if used > budget {
			return i
		}
	}
	return len(labels)
}

func roleValues(row Row, change override) []string {
	return []string{row.Role, row.CLI, valueOr(change.model, row.Model), valueOr(change.effort, row.Effort)}
}

func (s *State) roleTable(tab tab, width int, color bool) []string {
	rows := make([][]string, len(tab.rows))
	for i, row := range tab.rows {
		change := s.changes[position{s.active.tab, i}]
		cells := roleValues(row, change)
		for col, cell := range cells {
			cells[col] = render.EscapeCell(valueOr(cell, "-"))
		}
		if change.model != "" {
			cells[2] += "*"
		}
		if change.effort != "" {
			cells[3] += "*"
		}
		rows[i] = cells
	}
	widths := render.ColumnWidths(tableHeaders, rows)
	fitColumns(widths, width-len(rowPrefix)-(len(widths)-1)*render.ColumnGap)
	lines := []string{tableLine(rowPrefix, tableHeaders, widths)}
	for i, cells := range rows {
		lines = append(lines, s.roleLine(tab.rows[i], i, cells, widths, color))
	}
	return lines
}

func fitColumns(widths []int, budget int) {
	total := 0
	for _, width := range widths {
		total += width
	}
	for total > budget {
		largest := slices.Index(widths, slices.Max(widths))
		drop := min(total-budget, max(1, widths[largest]-budget/len(widths)))
		widths[largest] -= drop
		total -= drop
	}
}

func (s *State) roleLine(row Row, i int, cells []string, widths []int, color bool) string {
	prefix := rowPrefix
	if i == s.active.row {
		prefix = " > "
	}
	change := s.changes[position{s.active.tab, i}]
	base := roleValues(s.tabs[0].rows[i], override{})
	values := roleValues(row, override{})
	for col, cell := range cells {
		marked := col == 2 && change.model != "" || col == 3 && change.effort != ""
		if marked {
			cell = render.ClipCell(strings.TrimSuffix(cell, "*"), widths[col]-1) + "*"
			cells[col] = style(color, warningStyle, cell)
		} else {
			cell = render.ClipCell(cell, widths[col])
			cells[col] = cell
			if s.active.tab > 0 && values[col] != base[col] {
				cells[col] = style(color, accentStyle, cell)
			}
		}
		if col < len(cells)-1 {
			cells[col] += strings.Repeat(" ", widths[col]-render.DisplayWidth(cell))
		}
	}
	return prefix + strings.Join(cells, strings.Repeat(" ", render.ColumnGap))
}

func tableLine(prefix string, cells []string, widths []int) string {
	parts := slices.Clone(cells)
	for i := range parts[:len(parts)-1] {
		parts[i] = render.PadCell(parts[i], widths[i])
	}
	return prefix + strings.Join(parts, strings.Repeat(" ", render.ColumnGap))
}

func style(color bool, code, text string) string {
	if !color || text == "" {
		return text
	}
	return code + text + resetStyle
}

// modelHeader names the role and CLI whose models are listed, then tail. The
// role and the CLI are clipped separately, so tail always shows.
func modelHeader(row Row, tail string, width int) string {
	const lead, join = " model for ", " on "
	room := width - len(lead) - len(join) - render.DisplayWidth(tail)
	role, cli := clipPair(row.Role, row.CLI, room, room/2)
	return render.ClipCell(lead+role+join+cli+tail, width)
}

// presetLine names the row's preset and the source that selected it. The
// name is clipped before the source, so the source's kind (hook, config,
// repo, built-in, --preset) always shows.
func presetLine(name, source string, width int) string {
	const lead, gap = " preset   ", "   "
	room := width - len(lead) - len(gap)
	name, source = clipPair(name, source, room, room/3)
	return lead + name + gap + source
}

// clipPair escapes two fields and clips them to share room cells. The first
// keeps at least firstMin cells when it needs them; the second gets the rest,
// so neither field can push the other off the line.
func clipPair(first, second string, room, firstMin int) (string, string) {
	first, second = render.EscapeCell(first), render.EscapeCell(second)
	firstWidth := min(render.DisplayWidth(first), max(firstMin, room-render.DisplayWidth(second)))
	return render.ClipCell(first, firstWidth), render.ClipCell(second, room-firstWidth)
}

// messageLine shows the message about subject, clipping the subject so the
// message itself stays readable.
func messageLine(subject, text string, width int) string {
	subject, _ = clipPair(subject, "", width-render.DisplayWidth(text), 0)
	return render.ClipCell(subject+render.EscapeCell(text), width)
}

// loadingFrame stands where the model list will be while its lookup runs.
func (s *State) loadingFrame(width int) []string {
	row, _, _ := s.Current()
	spinner := spinnerFrames[s.loading.spin%len(spinnerFrames)]
	lines := []string{modelHeader(row, "", width), "", "", rowPrefix + spinner + " " + loadingText}
	lines = append(lines, make([]string, pickerRowsBeforeCount-len(lines))...)
	return append(append(lines, "", ""), legendLines(loadingKeys, width)...)
}

func (s *State) modelFrame(width int, color bool) []string {
	p := s.picker
	row, sel, _ := s.Current()
	lines := []string{
		modelHeader(row, fmt.Sprintf("   %d models, from %s", len(p.answer.Models), p.answer.Source), width),
		" filter: " + render.ClipCell(p.filter, width-len(" filter: _")) + "_",
		"",
	}
	start := max(0, min(p.cursor-visibleModels/2, len(p.matches)-visibleModels))
	end := min(start+visibleModels, len(p.matches))
	lines = append(lines, p.modelRows(start, end, width, valueOr(sel.Model, row.Model), color)...)
	if start == end {
		lines = append(lines, "   nothing matches")
	}
	lines = append(lines, make([]string, pickerRowsBeforeCount-len(lines))...)
	below := ""
	if rest := len(p.matches) - end; rest > 0 {
		below = fmt.Sprintf("   %d more below", rest)
	}
	lines = append(lines, below, style(color, warningStyle, render.ClipCell(render.EscapeCell(p.answer.Warning), width)))
	return append(lines, legendLines(pickerKeys, width)...)
}

func (p *picker) modelRows(start, end, width int, current string, color bool) []string {
	idWidth := minModelIDWidth
	for _, model := range p.matches {
		idWidth = max(idWidth, render.DisplayWidth(render.EscapeCell(model.ID)))
	}
	idWidth = min(idWidth, maxModelIDWidth)
	markerWidth := 0
	for _, model := range p.matches[start:end] {
		markerWidth = max(markerWidth, render.DisplayWidth(modelMarker(model, current, false)))
	}
	budget := width - len(rowPrefix) - render.ColumnGap - markerWidth
	idWidth = min(idWidth, budget-minModelLabelWidth)
	labelWidth := min(maxModelLabelWidth, budget-idWidth)
	var lines []string
	for i, model := range p.matches[start:end] {
		prefix := rowPrefix
		if start+i == p.cursor {
			prefix = " > "
		}
		id := render.PadCell(render.ClipCell(render.EscapeCell(model.ID), idWidth), idWidth+render.ColumnGap)
		label := render.ClipCell(render.EscapeCell(model.Label), labelWidth)
		marker := modelMarker(model, current, color)
		if marker != "" {
			label = render.PadCell(label, labelWidth) + marker
		}
		lines = append(lines, prefix+id+label)
	}
	return lines
}

func modelMarker(model Model, current string, color bool) string {
	marker := ""
	if model.ID == current {
		marker = "  " + style(color, accentStyle, "current")
	}
	if model.Default {
		if marker != "" {
			return marker + " · the CLI's default"
		}
		marker = "  the CLI's default"
	}
	return marker
}
