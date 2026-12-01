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
		return "", envelope.Usage("invalid role name %q (letters, digits, _ and -; at most 64 characters, not starting with -)", role)
	}
	return role, nil
}

// resolve runs the lookup for role. Warnings (skipped files, unknown role,
// ignored flags) go to stderr, also when the lookup fails, since they may say
// why; they are returned too, for output that carries them.
func (r *lookupRequest) resolve(cmd *cobra.Command, role string) (*resolve.Outcome, []string, error) {
	ctx, err := loadContext()
	if err != nil {
		return nil, nil, err
	}
	hookSet := hooks.Load(ctx.root) // only lookups read hooks.d/ and run hooks
	loaded := append(ctx.warnings(), hookSet.Warnings...)
	deps := resolve.Deps{Known: ctx.roles.Known, Hooks: hookSet}
	out, err := resolve.Resolve(role, r.flags, ctx.defs, ctx.presets, ctx.cwd, deps)
	if err != nil {
		printWarnings(cmd, loaded)
		return nil, nil, err
	}
	warnings := append(loaded, out.Warnings...)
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
