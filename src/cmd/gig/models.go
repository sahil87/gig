package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/models"
	"github.com/sahil87/gig/internal/render"
)

func modelsCmd() *cobra.Command {
	var asJSON, cached, refresh bool
	cmd := &cobra.Command{
		Use:   "models [cli]",
		Short: "List the models each agent CLI offers and the efforts each accepts",
		Long: `List the models each agent CLI offers and the efforts each model accepts, so a
settings page or a script can offer them as choices. With no argument gig
prints one summary row per CLI, shipped and user, sorted by name: how many
models it lists, the model it defaults to and where the answer came from.
Name a CLI to list its models and the efforts each accepts. --json always
carries every model of every CLI asked about.

A CLI is asked for its models as its definition's discover key says (see gig
clis show). The answer is cached for 24 hours in $XDG_STATE_HOME/gig/ (default
~/.local/state/gig/), one file per CLI, and --refresh asks again. The models
named in a definition's roles are always listed too. A CLI with no discover
key lists just those; one whose discovery fails is listed the same way, with
a warning, so one broken CLI never blanks the rest. gig who, start or run
never discover and never read the cache.

--cached skips discovery and serves a fresh entry as cache, an older entry as
stale-cache, or the CLI's definition as definition when no entry matches.
Use --cached or --refresh on a single invocation.

Exit codes: 0 when at least one CLI answered, 1 when none did, an unknown CLI
or no $HOME, 2 usage error.`,
		Example: `  gig models
  gig models codex
  gig models codex --json
  gig models --json --cached
  gig models --refresh`,
		Args:              usageArgs(cobra.MaximumNArgs(1)),
		ValidArgsFunction: firstArgCompletion(completeCLIs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cached && refresh {
				return envelope.Usage("--cached cannot be combined with --refresh")
			}
			defs, err := loadDefinitions()
			if err != nil {
				return err
			}
			list, err := requestedCLIs(defs, args)
			if err != nil {
				return err
			}
			answers := models.Lookup(list, models.Options{Cached: cached, Refresh: refresh})
			warnings := append([]string{}, defs.Warnings...)
			for _, a := range answers {
				warnings = append(warnings, a.Warnings...)
			}
			printWarnings(cmd, warnings) // stderr, before any error
			if err := noneAnswered(answers); err != nil {
				return err
			}
			if asJSON {
				return writeEnvelope(cmd, answers, nil, warnings)
			}
			if len(args) == 0 {
				return printModelSummary(cmd, answers)
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), render.Models(modelLines(answers)))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the models as a schema-1 JSON envelope")
	cmd.Flags().BoolVar(&cached, "cached", false, "list models from the cache and definitions without running discovery")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "ask each CLI again instead of using a cached answer")
	return cmd
}

// modelsHint follows the summary a bare `gig models` prints, on stderr.
const modelsHint = "gig models <cli> lists a CLI's models"

// printModelSummary prints one row per CLI on stdout, then the hint on stderr.
func printModelSummary(cmd *cobra.Command, answers []models.Answer) error {
	if _, err := fmt.Fprint(cmd.OutOrStdout(), render.ModelSummary(modelSummaryLines(answers))); err != nil {
		return err
	}
	_, err := fmt.Fprintln(cmd.ErrOrStderr(), modelsHint)
	return err
}

// requestedCLIs is the named CLI, or every definition when none is named.
func requestedCLIs(defs *clis.Set, args []string) ([]*clis.Definition, error) {
	if len(args) == 0 {
		return defs.List(), nil
	}
	def, err := defs.Lookup(args[0])
	if err != nil {
		return nil, err
	}
	return []*clis.Definition{def}, nil
}

// noneAnswered is an error naming each CLI and why it failed, when no
// requested CLI gave an answer; nil when at least one did.
func noneAnswered(answers []models.Answer) error {
	var failed []string
	for _, a := range answers {
		if a.Answered {
			return nil
		}
		failed = append(failed, fmt.Sprintf("%s: %v", a.CLI, a.Err))
	}
	return fmt.Errorf("no CLI answered: %s", strings.Join(failed, "; "))
}

// modelLines flattens the answers into one line per model, CLIs in order.
func modelLines(answers []models.Answer) []render.ModelLine {
	var lines []render.ModelLine
	for _, a := range answers {
		for _, m := range a.Models {
			lines = append(lines, render.ModelLine{
				CLI: a.CLI, Model: m.ID, Label: m.Label, Efforts: m.Efforts, Source: m.Source, Default: m.Default,
			})
		}
	}
	return lines
}

// modelSummaryLines is one line per answer: how many models the CLI lists, the
// one it defaults to and where the answer came from.
func modelSummaryLines(answers []models.Answer) []render.ModelSummaryLine {
	lines := make([]render.ModelSummaryLine, len(answers))
	for i, a := range answers {
		lines[i] = render.ModelSummaryLine{CLI: a.CLI, Models: len(a.Models), Default: defaultModel(a.Models), Source: a.From}
	}
	return lines
}

// defaultModel is the id of the row the CLI defaults to, "" when none is marked.
func defaultModel(rows []models.Row) string {
	for _, row := range rows {
		if row.Default {
			return row.ID
		}
	}
	return ""
}
