package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/launch"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/suggest"
)

func skillsCmd() *cobra.Command {
	var unused bool
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Show where agent CLIs load skills from",
		Long: `Show where agent CLIs load skills from. gig only reports the directories; it
never copies a skill and never creates a directory.

Exit codes: 0 success, 2 usage error.`,
		Example: `  gig skills dirs
  gig skills dirs codex --json`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	// Hidden: lets `gig skills bogus --json` report the unknown command instead
	// of an unknown flag.
	cmd.Flags().BoolVar(&unused, "json", false, "")
	_ = cmd.Flags().MarkHidden("json")
	cmd.AddCommand(skillsDirsCmd())
	return cmd
}

func skillsDirsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "dirs [cli]",
		Short: "List the directories each agent CLI loads skills from",
		Long: `List the skill directories of the installed agent CLIs, in gig clis order.
With a CLI name, list that CLI whether or not it is installed.

User SCOPE rows are expanded to absolute paths at call time: ~ is $HOME, and
${NAME:-default} uses $NAME when it is set, non-empty and absolute; a relative
override falls back to the default. Project rows are printed as written and are
relative to a repository root. The command probes nothing and creates nothing;
copying skills is the caller's job.

Exit codes: 0 success, 1 unknown CLI or unusable $HOME (unset, empty or
relative), 2 usage error.`,
		Example: `  gig skills dirs
  gig skills dirs codex --json`,
		Args:              usageArgs(cobra.MaximumNArgs(1)),
		ValidArgsFunction: firstArgCompletion(completeCLIs),
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, err := loadDefinitions()
			if err != nil {
				return err
			}
			printWarnings(cmd, defs.Warnings)
			named := len(args) == 1
			cli := ""
			if named {
				cli = args[0]
				// A near miss belongs to a failed name lookup; a path-expansion
				// error for a name that exists must not suggest another name.
				if _, err := defs.Lookup(cli); err != nil {
					if nearest, ok := suggest.Nearest(cli, defs.Names()); ok {
						return fmt.Errorf("%v%s", err, suggest.Clause(nearest))
					}
					return err
				}
			}
			rows, err := defs.SkillDirsRows(cli, named, launch.Installed)
			if err != nil {
				return err
			}
			if asJSON {
				return writeEnvelope(cmd, rows, nil, defs.Warnings)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), render.SkillDirs(rows))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the directories as a schema-1 JSON envelope")
	return cmd
}
