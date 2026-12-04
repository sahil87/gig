// Package menu holds the state and frames of the bare gig menu, and the
// Bubble Tea program that shows them on the terminal.
package menu

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sahil87/gig/internal/resolve"
)

// Row is a resolved role and whether its typed command needs explicit start.
type Row struct {
	resolve.Decision
	ExplicitStart bool
}

// Selection is the role and the flags to pass to start. An empty preset means
// the here tab, where launch runs normal preset selection.
type Selection struct {
	Role string
	resolve.Flags
}

type ActionKind int

const (
	Stay ActionKind = iota
	LoadTab
	LoadModels
	Start
	Quit
	Interrupt
)

// Action is what the caller does for a key. A LoadModels action carries the
// Request number its answer must name in ModelsLoaded.
type Action struct {
	Kind      ActionKind
	Preset    string
	CLI       string
	Request   int
	Selection Selection
}

type tab struct {
	preset  string
	rows    []Row
	message string
}

type position struct{ tab, row int }
type override struct{ model, effort string }

// ModelList is the model picker's display data supplied by the caller.
type ModelList struct {
	Models  []Model
	Source  string
	Warning string
}

type Model struct {
	ID, Label string
	Default   bool
}

type picker struct {
	answer  ModelList
	filter  string
	matches []Model
	cursor  int
}

// modelRequest is a model lookup that has not answered yet.
type modelRequest struct {
	id   int
	spin int // spinner frames shown so far
}

// State keeps changes per tab and role, for the life of one menu. Its methods
// perform no I/O. The caller supplies the results of requested lookups.
type State struct {
	dir      string
	tabs     []tab
	active   position
	changes  map[position]override
	picker   *picker
	loading  *modelRequest
	requests int
	// message is shown under the key legend after its subject, the name
	// it is about, which the frame clips first.
	messageSubject, message string
}

func New(dir string, here []Row, presets []string) *State {
	tabs := make([]tab, 1, len(presets)+1)
	tabs[0] = tab{rows: here}
	for _, name := range presets {
		tabs = append(tabs, tab{preset: name})
	}
	return &State{dir: dir, tabs: tabs, changes: make(map[position]override)}
}

// SetTab stores the outcome of the first visit to a preset tab.
func (s *State) SetTab(preset string, rows []Row, message string) {
	if i := slices.IndexFunc(s.tabs, func(tab tab) bool { return tab.preset == preset }); i > 0 {
		s.tabs[i].rows, s.tabs[i].message = rows, message
	}
}

func (s *State) Current() (Row, Selection, bool) {
	tab := s.tabs[s.active.tab]
	if s.active.row >= len(tab.rows) {
		return Row{}, Selection{}, false
	}
	row := tab.rows[s.active.row]
	change := s.changes[s.active]
	flags := resolve.Flags{Preset: tab.preset, Model: change.model, Effort: change.effort}
	return row, Selection{Role: row.Role, Flags: flags}, true
}

// SetModels opens the model list with the answer to a lookup.
func (s *State) SetModels(answer ModelList) {
	row, selection, ok := s.Current()
	if !ok {
		return
	}
	s.loading = nil
	s.picker = &picker{answer: answer, matches: answer.Models}
	current := valueOr(selection.Model, row.Model)
	s.picker.cursor = max(0, slices.IndexFunc(answer.Models, func(model Model) bool {
		return model.ID == current
	}))
}

// ModelsLoaded opens the model list with the answer to request, unless the
// user went back to the table while it loaded. It reports whether it did.
func (s *State) ModelsLoaded(request int, answer ModelList) bool {
	if s.loading == nil || s.loading.id != request {
		return false
	}
	s.SetModels(answer)
	return true
}

// Spin advances the loading spinner of request, and reports whether that
// lookup is still loading.
func (s *State) Spin(request int) bool {
	if s.loading == nil || s.loading.id != request {
		return false
	}
	s.loading.spin++
	return true
}

// Type adds text a key typed to the model filter, and reports whether the
// model list was open to take it. Elsewhere the key's binding applies.
func (s *State) Type(text string) bool {
	if s.picker == nil || s.loading != nil {
		return false
	}
	s.messageSubject, s.message = "", ""
	s.picker.insert(text)
	return true
}

func (s *State) Handle(key Key) Action {
	if key == KeyInterrupt {
		return Action{Kind: Interrupt}
	}
	s.messageSubject, s.message = "", ""
	if s.loading != nil {
		// Only Escape works while the list loads. It drops the request.
		if key == KeyEscape {
			s.loading = nil
		}
		return Action{}
	}
	if s.picker != nil {
		s.handlePicker(key)
		return Action{}
	}
	switch key {
	case KeyUp, 'k':
		s.moveRow(-1)
	case KeyDown, 'j':
		s.moveRow(1)
	case KeyLeft, 'h':
		return s.moveTab(-1)
	case KeyRight, 'l':
		return s.moveTab(1)
	case KeyEscape, 'q':
		return Action{Kind: Quit}
	default:
		if key >= '1' && key <= '9' && int(key-'1') < len(s.tabs[0].rows) {
			s.active.row = int(key - '1')
		} else {
			return s.handleRow(key)
		}
	}
	return Action{}
}

func (s *State) moveRow(delta int) {
	if n := len(s.tabs[0].rows); n > 0 {
		s.active.row = (s.active.row + n + delta) % n
	}
}

func (s *State) moveTab(delta int) Action {
	n := len(s.tabs)
	s.active.tab = (s.active.tab + n + delta) % n
	tab := s.tabs[s.active.tab]
	if tab.preset != "" && tab.rows == nil && tab.message == "" {
		return Action{Kind: LoadTab, Preset: tab.preset}
	}
	return Action{}
}

func (s *State) handleRow(key Key) Action {
	row, selection, ok := s.Current()
	if !ok {
		return Action{}
	}
	switch key {
	case KeyEnter:
		return Action{Kind: Start, Selection: selection}
	case 'm':
		s.requests++
		s.loading = &modelRequest{id: s.requests}
		return Action{Kind: LoadModels, CLI: row.CLI, Request: s.requests}
	case 'e':
		s.cycleEffort(row)
	case 'x':
		delete(s.changes, s.active)
	}
	return Action{}
}

func (s *State) cycleEffort(row Row) {
	efforts := make([]string, 0, len(row.Can.Effort))
	for _, effort := range row.Can.Effort {
		if effort != "" && !slices.Contains(efforts, effort) {
			efforts = append(efforts, effort)
		}
	}
	if len(efforts) == 0 {
		s.messageSubject, s.message = row.CLI, " takes no effort level: its definition lists none"
		return
	}
	change := s.changes[s.active]
	index := slices.Index(efforts, valueOr(change.effort, row.Effort))
	change.effort = overrideValue(efforts[(index+1)%len(efforts)], row.Effort)
	s.changes[s.active] = change
}

func (s *State) handlePicker(key Key) {
	p := s.picker
	switch {
	case key == KeyUp:
		p.cursor = max(0, p.cursor-1)
	case key == KeyDown:
		p.cursor = min(max(0, len(p.matches)-1), p.cursor+1)
	case key == KeyEscape:
		s.picker = nil
	case key == KeyEnter:
		if len(p.matches) > 0 {
			row, _, _ := s.Current()
			change := s.changes[s.active]
			change.model = overrideValue(p.matches[p.cursor].ID, row.Model)
			s.changes[s.active] = change
			s.picker = nil
		}
	case key == KeyBackspace:
		_, n := utf8.DecodeLastRuneInString(p.filter)
		p.setFilter(p.filter[:len(p.filter)-n])
	case key > 0:
		p.insert(string(rune(key)))
	}
}

// insert is the one way text enters the filter. Text is any valid UTF-8 with
// no control characters: a no-break space or U+FFFD is text, a tab or an
// escape is not.
func (p *picker) insert(text string) {
	if utf8.ValidString(text) && !strings.ContainsFunc(text, unicode.IsControl) {
		p.setFilter(p.filter + text)
	}
}

func (p *picker) setFilter(filter string) {
	p.filter, p.cursor = filter, 0
	query := strings.ToLower(filter)
	p.matches = nil
	for _, row := range p.answer.Models {
		if strings.Contains(strings.ToLower(row.ID), query) || strings.Contains(strings.ToLower(row.Label), query) {
			p.matches = append(p.matches, row)
		}
	}
}

func overrideValue(selected, base string) string {
	if selected == base {
		return ""
	}
	return selected
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
