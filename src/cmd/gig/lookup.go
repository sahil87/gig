package main

import (
	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
)

// lookupRequest is what `who`, `start` and `run` share: the one-launch
// overrides, --json, and the optional role they all resolve the same way.
type lookupRequest struct {
	flags  resolve.Flags
	asJSON bool
}

// addFlags registers --preset, --cli, --model, --effort and --json on cmd.
// scope names what the overrides apply to ("lookup" or "launch"); jsonUsage
// is the command's own description of --json.
func (r *lookupRequest) addFlags(cmd *cobra.Command, scope, jsonUsage string) {
	cmd.Flags().StringVar(&r.flags.CLI, "cli", "", "use this agent CLI for this "+scope+" (not saved)")
	cmd.Flags().StringVar(&r.flags.Model, "model", "", "use this model for this "+scope+" (not saved)")
	cmd.Flags().StringVar(&r.flags.Effort, "effort", "", "use this effort level for this "+scope+" (not saved)")
	cmd.Flags().StringVar(&r.flags.Preset, "preset", "", "use this preset for this "+scope+" (not saved)")
	cmd.Flags().BoolVar(&r.asJSON, "json", false, jsonUsage)
}

// roleOf is the role named by the optional positional argument: session when
// there is none; an invalid name is a usage error.
func roleOf(positional []string) (string, error) {
	role := roles.Session
	if len(positional) == 1 {
		role = positional[0]
	}
	if !roles.ValidName(role) {
		return "", envelope.Usage("invalid role name %q (%s)", role, nameRule)
	}
	return role, nil
}

// loadedLookup holds the context and hook registrations shared by every
// role resolved in one invocation.
type loadedLookup struct {
	*lookupContext
	deps            resolve.Deps
	loadingWarnings []string
}

func loadLookup() (*loadedLookup, error) {
	ctx, err := loadContext()
	if err != nil {
		return nil, err
	}
	hookSet := hooks.Load(ctx.root)
	return &loadedLookup{
		lookupContext:   ctx,
		deps:            resolve.Deps{Known: ctx.roles.Known, Hooks: hookSet},
		loadingWarnings: append(ctx.warnings(), hookSet.Warnings...),
	}, nil
}

func (l *loadedLookup) resolve(role string, flags resolve.Flags) (*resolve.Outcome, error) {
	return resolve.Resolve(role, flags, l.defs, l.presets, l.cwd, l.deps)
}

// resolve runs the lookup for role. Warnings (skipped files, unknown role,
// ignored flags) go to stderr, also when the lookup fails, since they may say
// why; they are returned too, for output that carries them.
func (r *lookupRequest) resolve(cmd *cobra.Command, role string) (*resolve.Outcome, []string, error) {
	lookup, err := loadLookup()
	if err != nil {
		return nil, nil, err
	}
	out, err := lookup.resolve(role, r.flags)
	if err != nil {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, err
	}
	warnings := append(lookup.loadingWarnings, out.Warnings...)
	printWarnings(cmd, warnings)
	return out, warnings, nil
}

// launchArgs splits a `start`/`run` command line at `--`: at most one
// positional argument (the role) may precede it, and everything after it is
// for the agent, untouched.
func launchArgs(cmd *cobra.Command, args []string) (role string, extra []string, err error) {
	positional := args
	if dash := cmd.ArgsLenAtDash(); dash >= 0 {
		positional, extra = args[:dash], args[dash:]
	}
	if len(positional) > 1 {
		return "", nil, envelope.Usage("accepts at most 1 arg(s) before --, received %d", len(positional))
	}
	role, err = roleOf(positional)
	return role, extra, err
}
