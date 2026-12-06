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
	lookup, entries, warnings, err := loadRoster(cmd, req.flags)
	if err != nil {
		return err
	}
	if req.asJSON {
		return writeEnvelope(cmd, entries, nil, warnings)
	}
	return printRoster(cmd, entries, roleAliases(cmd, lookup))
}

// loadRoster shares the initial lookup and diagnostics between the root and
// who --all. The caller can reuse the context or include warnings in JSON.
func loadRoster(cmd *cobra.Command, flags resolve.Flags) (*loadedLookup, []resolve.RosterEntry, []string, error) {
	lookup, err := loadLookup()
	if err != nil {
		return nil, nil, nil, err
	}
	entries, warnings, err := lookup.rosterEntries(flags)
	printWarnings(cmd, warnings)
	return lookup, entries, warnings, err
}

// rosterEntries resolves all rows before the caller prints the table or opens a menu.
func (lookup *loadedLookup) rosterEntries(flags resolve.Flags) ([]resolve.RosterEntry, []string, error) {
	entries := []resolve.RosterEntry{}
	warnings := append([]string{}, lookup.loadingWarnings...)
	for role := range lookup.roster(flags) {
		if role.Err != nil {
			return nil, uniqueWarnings(warnings), role.Err
		}
		out := role.Outcome
		entries = append(entries, resolve.RosterEntry{Decision: out.Decision, Sources: out.Sources})
		warnings = append(warnings, out.Warnings...)
	}
	return entries, uniqueWarnings(warnings), nil
}

// roleAliases maps each known role to the aliases the human roster shows in
// its ROLE cell. The alias file is read silently: warnings belong to gig alias.
func roleAliases(cmd *cobra.Command, lookup *loadedLookup) map[string][]string {
	set := aliasSet(lookup.root, lookup.roles, reservedCommandNames(cmd.Root()))
	out := make(map[string][]string)
	for _, role := range lookup.roles.List() {
		out[role.Name] = set.ByRole(role.Name)
	}
	return out
}

func printRoster(cmd *cobra.Command, entries []resolve.RosterEntry, aliases map[string][]string) error {
	decisions := make([]resolve.Decision, len(entries))
	for i, entry := range entries {
		decisions[i] = entry.Decision
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), render.Roster(decisions, aliases))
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
