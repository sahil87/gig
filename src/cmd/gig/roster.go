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
	_, entries, warnings, err := loadRoster(cmd, req.flags)
	if err != nil {
		return err
	}
	if req.asJSON {
		return writeEnvelope(cmd, entries, nil, warnings)
	}
	return printRoster(cmd, entries)
}

// loadRoster shares the initial lookup and diagnostics between the root and
// who --all. The caller can reuse the context or include warnings in JSON.
func loadRoster(cmd *cobra.Command, flags resolve.Flags) (*loadedLookup, []resolve.RosterEntry, []string, error) {
	lookup, err := loadLookup()
	if err != nil {
		return nil, nil, nil, err
	}
	entries, warnings, err := lookup.roster(flags)
	printWarnings(cmd, warnings)
	return lookup, entries, warnings, err
}

// roster resolves all rows before the caller prints the table or opens a menu.
func (lookup *loadedLookup) roster(flags resolve.Flags) ([]resolve.RosterEntry, []string, error) {
	roles := lookup.roles.List()
	entries := make([]resolve.RosterEntry, 0, len(roles))
	warnings := append([]string{}, lookup.loadingWarnings...)
	for _, role := range roles {
		out, err := lookup.resolve(role.Name, flags)
		if err != nil {
			return nil, uniqueWarnings(warnings), err
		}
		out := role.Outcome
		entries = append(entries, resolve.RosterEntry{Decision: out.Decision, Sources: out.Sources})
		warnings = append(warnings, out.Warnings...)
	}
	return entries, uniqueWarnings(warnings), nil
}

func printRoster(cmd *cobra.Command, entries []resolve.RosterEntry) error {
	decisions := make([]resolve.Decision, len(entries))
	for i, entry := range entries {
		decisions[i] = entry.Decision
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), render.Roster(decisions))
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
