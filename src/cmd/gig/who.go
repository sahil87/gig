package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
)

func whoCmd() *cobra.Command {
	var flags resolve.Flags
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "who [role]",
		Short: "Print which agent CLI, model and effort plays a role here",
		Long: `Print which agent CLI, model and effort plays a role here, with where each
value came from. The role defaults to session. Nothing is started.

The preset is the first of: --preset; the preset named in
~/.config/gig/config.yaml; the preset named in the nearest gig.yaml (up to the
git top level); the built-in claude. A name that is not defined in config.yaml
or gig.yaml is skipped with a warning.

Exit codes: 0 success, 1 unknown preset or CLI, or no $HOME, 2 usage error.`,
		Example: `  gig who
  gig who review
  gig who worker --cli codex
  gig who worker --preset claude-codex
  gig who quick --model sonnet --effort low --json`,
		Args: usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			role := roles.Session
			if len(args) == 1 {
				role = args[0]
			}
			if !roles.ValidName(role) {
				return envelope.Usage("invalid role name %q (letters, digits, _ and -; at most 64 characters, not starting with -)", role)
			}
			ctx, err := loadContext()
			if err != nil {
				return err
			}
			out, err := resolve.Resolve(role, flags, ctx.defs, ctx.presets, ctx.cwd)
			if err != nil {
				printWarnings(cmd, ctx.warnings()) // they may say why the lookup failed
				return err
			}
			warnings := append(ctx.warnings(), out.Warnings...)
			printWarnings(cmd, warnings)
			if asJSON {
				return writeEnvelope(cmd, out.Decision, out.Sources, warnings)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), render.Who(out.Decision))
			return err
		},
	}
	cmd.Flags().StringVar(&flags.CLI, "cli", "", "use this agent CLI for this lookup (not saved)")
	cmd.Flags().StringVar(&flags.Model, "model", "", "use this model for this lookup (not saved)")
	cmd.Flags().StringVar(&flags.Effort, "effort", "", "use this effort level for this lookup (not saved)")
	cmd.Flags().StringVar(&flags.Preset, "preset", "", "use this preset for this lookup (not saved)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the decision as a schema-1 JSON envelope")
	return cmd
}

// loadDefinitions reads the shipped and user CLI definitions from the config root.
func loadDefinitions() (*clis.Set, error) {
	root, err := config.Root()
	if err != nil {
		return nil, err
	}
	return clis.Load(root)
}

// lookupContext is everything a lookup reads: the config root, the working
// directory, the CLI definitions and the presets.
type lookupContext struct {
	root    string
	cwd     string
	defs    *clis.Set
	presets *presets.Set
}

// loadContext reads the CLI definitions and the presets visible from the
// working directory.
func loadContext() (*lookupContext, error) {
	root, err := config.Root()
	if err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("cannot read the working directory: %w", err)
	}
	defs, err := clis.Load(root)
	if err != nil {
		return nil, err
	}
	ps, err := presets.Load(root, cwd)
	if err != nil {
		return nil, err
	}
	return &lookupContext{root, cwd, defs, ps}, nil
}

// warnings lists what loading skipped, definitions first.
func (c *lookupContext) warnings() []string {
	return append(append([]string{}, c.defs.Warnings...), c.presets.Warnings...)
}

// printWarnings writes each warning to stderr; stdout stays data.
func printWarnings(cmd *cobra.Command, warnings []string) {
	for _, w := range warnings {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
}

// writeEnvelope prints one success envelope to stdout.
func writeEnvelope(cmd *cobra.Command, result, sources any, warnings []string) error {
	out, err := envelope.Success(result, sources, warnings)
	if err != nil {
		return err
	}
	_, err = cmd.OutOrStdout().Write(out)
	return err
}

// usageArgs makes an argument-count failure a usage error (exit 2).
func usageArgs(v cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := v(cmd, args); err != nil {
			return envelope.Usage("%v", err)
		}
		return nil
	}
}
