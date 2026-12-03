package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/resolve"
)

// runRoster resolves the roles in registry order before printing any rows.
func runRoster(cmd *cobra.Command, req lookupRequest) error {
	lookup, err := loadLookup()
	if err != nil {
		return err
	}
	roles := lookup.roles.List()
	entries := make([]resolve.RosterEntry, 0, len(roles))
	warnings := lookup.loadingWarnings
	for _, role := range roles {
		out, err := lookup.resolve(role.Name, req.flags)
		if err != nil {
			printWarnings(cmd, uniqueWarnings(warnings))
			return err
		}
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
