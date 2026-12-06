package events

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// The action values a row reports.
const (
	ActionWritten    = "written"
	ActionUnchanged  = "unchanged"
	ActionWouldWrite = "would-write"
	ActionSkipped    = "skipped"
	ActionFailed     = "failed"
	ActionRemoved    = "removed"
	ActionAbsent     = "absent"
	ActionWouldRm    = "would-remove"
)

// ListRow is one row of `gig events ls`.
type ListRow struct {
	CLI       string   `json:"cli"`
	Installed bool     `json:"installed"`
	Installer *string  `json:"installer"`
	Path      string   `json:"path"`
	Found     bool     `json:"found"`
	Moments   []string `json:"moments"`
	Tools     []string `json:"tools"`
	Note      string   `json:"note"`
}

// CLIAction is one CLI's result in install or rm.
type CLIAction struct {
	CLI     string  `json:"cli"`
	Path    string  `json:"path,omitempty"`
	Action  string  `json:"action"`
	Entries []Entry `json:"entries,omitempty"`
	Removed int     `json:"removed,omitempty"`
	Note    string  `json:"note,omitempty"`
	Reason  string  `json:"reason,omitempty"`
	Error   string  `json:"error,omitempty"`
}

// StatusRow is one row of `gig events status`.
type StatusRow struct {
	CLI      string `json:"cli"`
	Tool     string `json:"tool"`
	Path     string `json:"path,omitempty"`
	Present  bool   `json:"present"`
	Current  bool   `json:"current"`
	Runnable *bool  `json:"runnable"`
	Detail   string `json:"detail"`
}

// State is the text-mode state label for a status row.
func (r StatusRow) State() string {
	switch {
	case !r.Present:
		return "missing"
	case r.Runnable != nil && !*r.Runnable:
		return "dangling"
	case !r.Current:
		return "stale"
	default:
		return "current"
	}
}

// Failed reports whether a status row is a failure: a stale or dangling entry
// on an installed CLI.
func (r StatusRow) Failed() bool {
	s := r.State()
	return s == "stale" || s == "dangling"
}

// InstallResult is what an installer reports for a write.
type InstallResult struct {
	Path    string
	Action  string
	Entries []Entry
}

// RemoveResult is what an installer reports for a removal.
type RemoveResult struct {
	Path    string
	Action  string
	Removed int
}

// Present is what an installer reports about a file's current state.
type Present struct {
	Path    string
	Found   bool
	Tools   []string
	Problem string // a read or parse problem, for status detail
}

// installer writes one CLI's hook configuration in its native format.
type installer interface {
	// Install writes the desired entries for tool, or returns the planned
	// changes under dryRun.
	Install(def *clis.Definition, tool string, argv []string, dryRun bool) (InstallResult, error)
	// Remove removes tool's entries, or plans to under dryRun.
	Remove(def *clis.Definition, tool string, dryRun bool) (RemoveResult, error)
	// Present reports the marked entries tools have in the file.
	Present(def *clis.Definition) (Present, error)
	// Current reports whether the tool's present entries equal what install
	// would write now from argv.
	Current(def *clis.Definition, tool string, argv []string) (bool, error)
}

// registerInstaller records the constructor for one installer reader name.
func registerInstaller(name string, make func() installer) { installerFor[name] = make }

var installerFor = map[string]func() installer{}

// For returns the installer a definition names.
func For(def *clis.Definition) (installer, error) {
	if def.Events == nil || def.Events.Installer == nil {
		return nil, fmt.Errorf("CLI %q has no lifecycle events", def.Name)
	}
	make, ok := installerFor[def.Events.Installer.Reader]
	if !ok {
		return nil, fmt.Errorf("CLI %q names an unknown installer %q", def.Name, def.Events.Installer.Reader)
	}
	return make(), nil
}

// EventPath expands the definition's events path at call time.
func EventPath(def *clis.Definition) (string, error) {
	if def.Events == nil {
		return "", fmt.Errorf("CLI %q has no lifecycle events", def.Name)
	}
	return clis.ExpandSkillDir(def.Events.Path)
}

// ListRows builds the rows `gig events ls` prints. When named, it is the lookup
// of cli (installed or not); otherwise it is every installed definition with
// events, in List order.
func ListRows(list []*clis.Definition, installed func(*clis.Definition) bool) ([]ListRow, error) {
	rows := make([]ListRow, 0, len(list))
	for _, def := range list {
		row := ListRow{CLI: def.Name, Installed: installed(def)}
		if def.Events != nil {
			path, err := EventPath(def)
			if err != nil {
				return nil, err
			}
			row.Path = path
			row.Moments = def.SortedMoments()
			row.Note = def.Events.Note
			if def.Events.Installer != nil {
				reader := def.Events.Installer.Reader
				row.Installer = &reader
			}
			inst, err := For(def)
			if err != nil {
				return nil, err
			}
			pres, err := inst.Present(def)
			if err != nil {
				return nil, err
			}
			row.Found = pres.Found
			row.Tools = pres.Tools
		} else {
			row.Moments = []string{}
			row.Tools = []string{}
		}
		if row.Moments == nil {
			row.Moments = []string{}
		}
		if row.Tools == nil {
			row.Tools = []string{}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// InstallOptions is one `gig events install` run.
type InstallOptions struct {
	Root   string
	By     string
	Argv   []string
	CLIs   []*clis.Definition // resolved targets: installed CLIs with events
	DryRun bool
}

// Install writes tool's entries into every target CLI and records argv.
func Install(o InstallOptions) (recordPath string, actions []CLIAction, anyFailed bool) {
	succeeded := false
	for _, def := range o.CLIs {
		inst, err := For(def)
		if err != nil {
			actions = append(actions, CLIAction{CLI: def.Name, Action: ActionFailed, Error: err.Error()})
			continue
		}
		res, err := inst.Install(def, o.By, o.Argv, o.DryRun)
		action := CLIAction{CLI: def.Name, Path: res.Path, Action: res.Action, Entries: res.Entries, Note: def.Events.Note}
		if err != nil {
			action.Action = ActionFailed
			action.Error = err.Error()
		} else if res.Action == ActionWritten || res.Action == ActionUnchanged {
			succeeded = true
		}
		actions = append(actions, action)
	}
	recordPath = RecordPath(o.Root, o.By)
	if !o.DryRun && succeeded {
		_ = WriteRecord(o.Root, o.By, o.Argv)
	}
	for _, a := range actions {
		if a.Action == ActionFailed {
			anyFailed = true
		}
	}
	return recordPath, actions, anyFailed
}

// RemoveOptions is one `gig events rm` run.
type RemoveOptions struct {
	Root     string
	By       string
	CLIs     []*clis.Definition
	DryRun   bool
	Explicit bool // --cli was given: keep the record
}

// Remove deletes tool's entries from every CLI.
func Remove(o RemoveOptions) (recordPath string, recordRemoved bool, actions []CLIAction, anyFailed bool) {
	for _, def := range o.CLIs {
		inst, err := For(def)
		if err != nil {
			actions = append(actions, CLIAction{CLI: def.Name, Action: ActionFailed, Error: err.Error()})
			continue
		}
		res, err := inst.Remove(def, o.By, o.DryRun)
		action := CLIAction{CLI: def.Name, Path: res.Path, Action: res.Action, Removed: res.Removed}
		if err != nil {
			action.Action = ActionFailed
			action.Error = err.Error()
		}
		actions = append(actions, action)
	}
	for _, a := range actions {
		if a.Action == ActionFailed {
			anyFailed = true
		}
	}
	recordPath = RecordPath(o.Root, o.By)
	if !o.Explicit && !o.DryRun {
		recordRemoved, _ = RemoveRecord(o.Root, o.By)
	}
	return recordPath, recordRemoved, actions, anyFailed
}

// StatusOptions is one `gig events status` run.
type StatusOptions struct {
	Root      string
	All       []*clis.Definition // every definition with events
	Installed func(*clis.Definition) bool
	Records   map[string][]string // tool -> argv
}

// Status builds the status rows: the marked entries present in each CLI, plus
// every recorded tool on each installed CLI.
func Status(o StatusOptions) ([]StatusRow, error) {
	records := o.Records
	// Recorded tools first, in name order, so the output is deterministic.
	tools := make([]string, 0, len(records))
	for tool := range records {
		tools = append(tools, tool)
	}
	sort.Strings(tools)

	present := map[string]map[string]bool{} // cli -> tool -> present
	for _, def := range o.All {
		inst, err := For(def)
		if err != nil {
			return nil, err
		}
		pres, err := inst.Present(def)
		if err != nil {
			return nil, err
		}
		if present[def.Name] == nil {
			present[def.Name] = map[string]bool{}
		}
		for _, t := range pres.Tools {
			present[def.Name][t] = true
		}
	}

	var rows []StatusRow
	for _, def := range o.All {
		inst, err := For(def)
		if err != nil {
			return nil, err
		}
		path, _ := EventPath(def)
		rowTools := map[string]bool{}
		for t := range present[def.Name] {
			rowTools[t] = true
		}
		if o.Installed(def) {
			for _, t := range tools {
				rowTools[t] = true
			}
		}
		names := make([]string, 0, len(rowTools))
		for t := range rowTools {
			names = append(names, t)
		}
		sort.Strings(names)
		for _, tool := range names {
			row := StatusRow{CLI: def.Name, Tool: tool, Path: path, Present: present[def.Name][tool]}
			argv, recorded := records[tool]
			if recorded {
				runnable := isRunnable(argv)
				row.Runnable = &runnable
			}
			switch {
			case !row.Present:
				row.Detail = "no entries present"
			case !recorded:
				row.Detail = "no events.d record — re-run install or rm"
			default:
				current, err := inst.Current(def, tool, argv)
				row.Current = err == nil && current
				if err != nil {
					row.Detail = err.Error()
				}
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// isRunnable reports whether a record's argv[0] resolves: an absolute path must
// be an existing executable regular file, a bare name must be on PATH.
func isRunnable(argv []string) bool {
	if len(argv) == 0 || argv[0] == "" {
		return false
	}
	bin := argv[0]
	if strings.ContainsRune(bin, '/') {
		if !filepath.IsAbs(bin) {
			return false
		}
		info, err := os.Stat(bin)
		return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
	}
	_, err := exec.LookPath(bin)
	return err == nil
}
