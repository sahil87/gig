package main

import (
	"fmt"
	"iter"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/resolve"
)

// roster resolves the registered roles in order as the caller consumes them.
func (l *loadedLookup) roster(flags resolve.Flags) iter.Seq[resolve.RoleOutcome] {
	return func(yield func(resolve.RoleOutcome) bool) {
		for _, role := range l.roles.List() {
			out, err := l.resolve(role.Name, flags)
			if !yield(resolve.RoleOutcome{Name: role.Name, Outcome: out, Err: err}) {
				return
			}
		}
	}
}

// runRoster resolves the roles in registry order before printing any rows.
func runRoster(cmd *cobra.Command, req lookupRequest) error {
	lookup, err := loadLookup()
	if err != nil {
		return err
	}
	entries := []resolve.RosterEntry{}
	warnings := lookup.loadingWarnings
	for role := range lookup.roster(req.flags) {
		if role.Err != nil {
			printWarnings(cmd, uniqueWarnings(warnings))
			return role.Err
		}
		out := role.Outcome
		entries = append(entries, resolve.RosterEntry{Decision: out.Decision, Sources: out.Sources})
		warnings = append(warnings, out.Warnings...)
	}
	warnings = uniqueWarnings(warnings)
	printWarnings(cmd, warnings)
	if req.asJSON {
		return writeEnvelope(cmd, entries, nil, warnings)
	}
	decisions := make([]resolve.Decision, len(entries))
	for i, entry := range entries {
		decisions[i] = entry.Decision
	}
	_, err = fmt.Fprint(cmd.OutOrStdout(), render.Roster(decisions))
	return err
}

// uniqueWarnings keeps the first occurrence of each warning.
func uniqueWarnings(warnings []string) []string {
	seen := make(map[string]struct{}, len(warnings))
	unique := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if _, ok := seen[warning]; ok {
			continue
		}
		seen[warning] = struct{}{}
		unique = append(unique, warning)
	}
	return unique
}
