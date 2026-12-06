package main

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/menu"
	"github.com/sahil87/gig/internal/models"
	childproc "github.com/sahil87/gig/internal/proc"
	"github.com/sahil87/gig/internal/resolve"
)

func runBare(cmd *cobra.Command, bare bool) error {
	lookup, entries, _, err := loadRoster(cmd, resolve.Flags{})
	if err != nil {
		return err
	}

	result := menu.Result{PrintRoster: true}
	if bare {
		tty, tooSmall := menu.OpenTerminal(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), len(entries))
		if tty != nil {
			result, err = runRoleMenu(cmd, tty, lookup, entries)
			if err != nil {
				return err
			}
		} else if tooSmall != nil {
			result.TooSmall = tooSmall
		}
	}
	if result.Selection != nil {
		return startRole(cmd, &lookupRequest{flags: result.Selection.Flags}, result.Selection.Role, nil)
	}
	if result.TooSmall != nil {
		// Say why there is no menu on a terminal that could show one.
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), result.TooSmall.Error()); err != nil {
			return err
		}
	}
	if result.PrintRoster {
		if err := printRoster(cmd, entries, roleAliases(cmd, lookup)); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(cmd.ErrOrStderr(), rosterHint); err != nil {
			return err
		}
	}
	if result.ExitCode != 0 {
		return &exitCodeError{code: result.ExitCode}
	}
	return nil
}

func runRoleMenu(cmd *cobra.Command, tty *menu.Terminal, lookup *loadedLookup, here []resolve.RosterEntry) (menu.Result, error) {
	reserved := reservedCommandNames(cmd.Root())
	rows := func(entries []resolve.RosterEntry) []menu.Row {
		out := make([]menu.Row, len(entries))
		for i, entry := range entries {
			_, explicit := reserved[entry.Role]
			out[i] = menu.Row{Decision: entry.Decision, ExplicitStart: explicit}
		}
		return out
	}
	state := menu.New(filepath.Base(lookup.cwd), rows(here), lookup.presets.Names())
	return tty.Run(state, menu.Services{
		Tab: func(preset string) ([]menu.Row, error) {
			entries, _, err := lookup.rosterEntries(resolve.Flags{Preset: preset})
			if err != nil {
				return nil, err
			}
			return rows(entries), nil
		},
		Models: func(ctx context.Context, reaper *childproc.Reaper, cli string) menu.ModelList {
			return menuModels(ctx, reaper, lookup, cli)
		},
		Preview: func(row menu.Row, selection menu.Selection) []string {
			// Resolve against the preset already shown in the row. Choosing
			// different model and effort flags cannot change its CLI.
			flags := selection.Flags
			flags.Preset = row.Preset
			out, err := lookup.resolve(row.Role, flags)
			if err != nil {
				return nil
			}
			return out.Decision.Command.Start
		},
	})
}

func menuModels(ctx context.Context, reaper *childproc.Reaper, lookup *loadedLookup, cli string) menu.ModelList {
	const fromDefinition = "the CLI definition"
	def, err := lookup.defs.Lookup(cli)
	if err != nil {
		return menu.ModelList{Source: fromDefinition, Warning: err.Error()}
	}
	answer := models.Lookup([]*clis.Definition{def}, models.Options{Context: ctx, Reaper: reaper})[0]
	list := menu.ModelList{Source: fromDefinition, Models: make([]menu.Model, 0, len(answer.Models))}
	switch answer.From {
	case models.FromCache:
		list.Source = "the 24-hour cache"
	case models.FromStaleCache:
		list.Source = "the stale cache"
	case models.FromDiscovered:
		list.Source = "discovery"
	}
	if answer.Err != nil {
		list.Warning = "model discovery failed: " + answer.Err.Error()
	} else if len(answer.Warnings) > 0 {
		list.Warning = answer.Warnings[0]
	}
	for _, row := range answer.Models {
		list.Models = append(list.Models, menu.Model{ID: row.ID, Label: row.Label, Default: row.Default})
	}
	return list
}
