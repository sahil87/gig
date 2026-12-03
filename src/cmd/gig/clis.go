package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/launch"
	"github.com/sahil87/gig/internal/render"
)

func clisCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "clis",
		Short: "List the agent CLI definitions and where each comes from",
		Long: `List every agent CLI definition, shipped and user, sorted by name. User files
in ~/.config/gig/clis/ override a shipped definition of the same name or add a
new CLI. An invalid user file is skipped with a warning.

INSTALLED is yes when the launch lookup finds the definition's start executable
on PATH or at its explicit path. Placeholders use the working directory name,
the session role and the definition's session model and effort.

Exit codes: 0 success, 1 no $HOME, 2 usage error.`,
		Example: `  gig clis
  gig clis --json
  gig clis show codex`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, err := loadDefinitions()
			if err != nil {
				return err
			}
			printWarnings(cmd, defs.Warnings)
			list := defs.List()
			summaries := make([]clis.Summary, len(list))
			for i, def := range list {
				summaries[i] = def.Summary()
				summaries[i].Installed = launch.Installed(def)
			}
			if asJSON {
				return writeEnvelope(cmd, summaries, nil, defs.Warnings)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), render.CLIList(summaries))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a schema-1 JSON envelope")
	cmd.AddCommand(clisShowCmd())
	return cmd
}

func clisShowCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show one agent CLI definition, flattened through extends",
		Long: `Show one agent CLI definition with extends resolved and its placeholders left
unsubstituted, preceded by where it came from.

Exit codes: 0 success, 1 unknown name or no $HOME, 2 usage error.`,
		Example: `  gig clis show claude
  gig clis show codex --json`,
		Args:              usageArgs(cobra.ExactArgs(1)),
		ValidArgsFunction: firstArgCompletion(completeCLIs),
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, err := loadDefinitions()
			if err != nil {
				return err
			}
			def, err := defs.Lookup(args[0])
			if err != nil {
				return err
			}
			printWarnings(cmd, defs.Warnings)
			if asJSON {
				return writeEnvelope(cmd, def.Full(), nil, defs.Warnings)
			}
			text, err := render.CLIShow(def)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), text)
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the definition as a schema-1 JSON envelope")
	return cmd
}
