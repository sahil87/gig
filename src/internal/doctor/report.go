// Package doctor builds a report from the loaded gig configuration and the
// results of resolving each role in the current directory.
package doctor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/launch"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
)

type Status string

const (
	OK   Status = "ok"
	Warn Status = "warn"
	Fail Status = "fail"
)

type Check struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
}

type Report struct {
	Checks []Check `json:"checks"`
	Here   *Here   `json:"here"`
}

func (r Report) Failed() bool {
	return slices.ContainsFunc(r.Checks, func(c Check) bool { return c.Status == Fail })
}

// Build reports checks in display order, using only successfully resolved roles
// for CLI usage. A role error is reported after the shared configuration checks.
func Build(root string, defs *clis.Set, ps *presets.Set, registry *roles.Registry, hookSet *hooks.Set, roster []resolve.RoleOutcome) Report {
	report := Report{Checks: []Check{ConfigRoot(root, nil)}}
	used := make(map[string][]string)
	var failedRoles []Check
	for _, role := range roster {
		if role.Name == roles.Session {
			report.Here = buildHere(role.Outcome, ps, hookSet.Hooks)
		}
		if role.Err != nil {
			failedRoles = append(failedRoles, Check{"role:" + role.Name, Fail, role.Err.Error()})
			continue
		}
		cli := role.Outcome.Decision.CLI
		used[cli] = append(used[cli], role.Name)
	}

	definitions := defs.List()
	for _, def := range definitions {
		report.Checks = append(report.Checks, cliCheck(def, used[def.Name]))
	}
	for _, def := range definitions {
		if len(def.Env) != 0 {
			report.Checks = append(report.Checks, envCheck(def, used[def.Name]))
		}
	}
	report.Checks = appendWarnings(report.Checks, "files:clis", "all read", defs.Warnings)
	report.Checks = appendWarnings(report.Checks, "files:presets", "all read", ps.UserWarnings)
	report.Checks = appendWarnings(report.Checks, "files:roles.d", "all read", registry.Warnings)
	report.Checks = appendWarnings(report.Checks, "files:hooks.d", "all read", hookSet.Warnings)
	report.Checks = appendPresetCheck(report.Checks, "config.yaml", ps.Machine.Preset, "names no preset", ps, ps.Machine.Warnings)
	repoEmpty := "names no preset"
	if ps.Repo.Path == "" {
		repoEmpty = "none found"
	}
	report.Checks = appendPresetCheck(report.Checks, presets.RepoFileName, ps.Repo.Preset, repoEmpty, ps, ps.RepoWarnings)
	for _, hook := range hookSet.Hooks {
		report.Checks = append(report.Checks, hookCheck(hook))
	}
	report.Checks = append(report.Checks, modelCache())
	report.Checks = append(report.Checks, failedRoles...)
	return report
}

func cliCheck(def *clis.Definition, used []string) Check {
	name := "cli:" + def.Name
	path, err := launch.Find(def.Name, def.Start)
	if err == nil {
		return Check{name, OK, path}
	}
	status, scope := usage(used)
	return Check{name, status, fmt.Sprintf("%q is unavailable for launch. %s", def.Start[0], scope)}
}

func envCheck(def *clis.Definition, used []string) Check {
	name := "env:" + def.Name
	var refs, missing []string
	for _, ref := range def.Env {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	refs = slices.Compact(refs)
	for _, ref := range refs {
		if os.Getenv(strings.TrimPrefix(ref, "$")) == "" {
			missing = append(missing, ref)
		}
	}
	if len(missing) == 0 {
		return Check{name, OK, "Set: " + strings.Join(refs, ", ")}
	}
	status, scope := usage(used)
	return Check{name, status, fmt.Sprintf("Unset: %s. %s", strings.Join(missing, ", "), scope)}
}

func usage(used []string) (Status, string) {
	if len(used) == 0 {
		return Warn, "No role here uses it"
	}
	verb := "resolve"
	if len(used) == 1 {
		verb = "resolves"
	}
	return Fail, strings.Join(used, ", ") + " " + verb + " to it here"
}

func appendWarnings(checks []Check, name, okDetail string, warnings []string) []Check {
	if len(warnings) == 0 {
		return append(checks, Check{name, OK, okDetail})
	}
	for _, warning := range warnings {
		checks = append(checks, Check{name, Warn, warning})
	}
	return checks
}

func appendPresetCheck(checks []Check, name, preset, empty string, ps *presets.Set, warnings []string) []Check {
	if preset == "" {
		return appendWarnings(checks, name, empty, warnings)
	}
	if _, ok := ps.Lookup(preset); !ok {
		detail := fmt.Sprintf("names preset %q, which is not defined", preset)
		return appendWarnings(checks, name, empty, append(slices.Clone(warnings), detail))
	}
	return appendWarnings(checks, name, fmt.Sprintf("names preset %q", preset), warnings)
}

func hookCheck(hook hooks.Hook) Check {
	name := "hook:" + hook.Name
	path, err := exec.LookPath(hook.Argv[0])
	if errors.Is(err, exec.ErrNotFound) {
		return Check{name, Warn, fmt.Sprintf("%q is not on PATH", hook.Argv[0])}
	}
	if err != nil {
		return Check{name, Warn, err.Error()}
	}
	return Check{name, OK, path}
}
