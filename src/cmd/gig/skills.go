package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/launch"
	"github.com/sahil87/gig/internal/render"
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
${NAME:-default} uses $NAME when it is set and non-empty, otherwise the
default. Project rows are printed as written and are relative to a repository
root. The command probes nothing and creates nothing; copying skills is the
caller's job.

Exit codes: 0 success, 1 unknown CLI or no $HOME, 2 usage error.`,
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
			var chosen []*clis.Definition
			if len(args) == 1 {
				def, err := defs.Lookup(args[0])
				if err != nil {
					return err
				}
				chosen = append(chosen, def)
			} else {
				for _, def := range defs.List() {
					// No argument lists the installed CLIs that say where they
					// load skills from; a named CLI is listed as asked.
					if def.Skills == nil || !launch.Installed(def) {
						continue
					}
					chosen = append(chosen, def)
				}
			}
			rows := make([]clis.SkillDirs, 0, len(chosen))
			for _, def := range chosen {
				row, err := clis.SkillDirsFor(def)
				if err != nil {
					return err
				}
				rows = append(rows, row)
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
