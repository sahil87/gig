package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/models"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/render"
)

const jsonFlagUsage = "print the result as a schema-1 JSON envelope"

func presetCmd() *cobra.Command {
	var unused bool
	cmd := &cobra.Command{
		Use:   "preset",
		Short: "List, show and edit presets: which CLI, model and effort each role gets",
		Long: `List, show and edit presets. A preset assigns an agent CLI, model and effort to
roles; it is the only configuration gig saves. A scope stores just a preset
name: ~/.config/gig/config.yaml (the machine default, set with use) and a
repo's gig.yaml (never written by gig).

Presets come from ~/.config/gig/presets/<name>.yaml (yours), the nearest
gig.yaml (the repo's) and the binary (antigravity, claude, codex,
claude-codex-kimi, opencode-muse, pi-gemini: shipped, read-only, and their
names are reserved). A name in more than one place resolves yours first, then
the repo's, then the shipped one. A preset may extend one other preset.

Exit codes: 0 success, 1 refused or not found, 2 usage error.`,
		Example: `  gig preset ls
  gig preset show claude-codex-kimi
  gig preset use codex
  gig preset cp claude-codex-kimi mine && gig preset set mine review.cli claude`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	// Hidden: lets `gig preset bogus --json` report the unknown command
	// instead of an unknown flag.
	cmd.Flags().BoolVar(&unused, "json", false, "")
	_ = cmd.Flags().MarkHidden("json")
	cmd.AddCommand(
		presetLsCmd(), presetShowCmd(), presetUseCmd(), presetPutCmd(), presetSetCmd(),
		presetUnsetCmd(), presetCpCmd(), presetMvCmd(), presetRmCmd(),
	)
	return cmd
}

// loadEditor reads everything a preset command works from.
func loadEditor() (*presets.Editor, *lookupContext, error) {
	ctx, err := loadContext()
	if err != nil {
		return nil, nil, err
	}
	ed := &presets.Editor{
		Root: ctx.root, Presets: ctx.presets, CLIs: ctx.defs, Roles: ctx.roles,
		ModelEfforts: models.KnownEfforts,
	}
	return ed, ctx, nil
}

// emit prints a command's outcome: the envelope with --json, the human text
// otherwise. Warnings go to stderr either way.
func emit(cmd *cobra.Command, asJSON bool, result any, warnings []string, human string) error {
	printWarnings(cmd, warnings)
	if asJSON {
		return writeEnvelope(cmd, result, nil, warnings)
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), human)
	return err
}

func presetLsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List every preset and where it comes from",
		Long: `List every preset visible from here, sorted by name: yours, the nearest
gig.yaml's and the shipped ones. A definition shadowed by another of the same
name is not listed. DEFAULT marks the machine default. An invalid file is
skipped with a warning.

In --json output, builtin is true on the preset gig uses when nothing names one,
and session holds the resolved {cli, model, effort} for the session role (null
when unresolvable).

Exit codes: 0 success, 1 no $HOME, 2 usage error.`,
		Example: `  gig preset ls
  gig preset ls --json`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := loadContext()
			if err != nil {
				return err
			}
			list := ctx.presets.Listings()
			if asJSON {
				return emit(cmd, true, presetListEntries(ctx, list), ctx.presets.Warnings, "")
			}
			return emit(cmd, false, nil, ctx.presets.Warnings, render.PresetList(list))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a schema-1 JSON envelope")
	return cmd
}

func presetShowCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show one preset as defined, with where it comes from",
		Long: `Show one preset as it is written (extends is not resolved), preceded by where
it comes from. With --json, the preset document also includes editable, the
resolved cli/model/effort for each role (applies), and the available effort
levels (options).

Exit codes: 0 success, 1 unknown preset or no $HOME, 2 usage error.`,
		Example: `  gig preset show claude-codex-kimi
  gig preset show mine --json`,
		Args:              usageArgs(cobra.ExactArgs(1)),
		ValidArgsFunction: firstArgCompletion(completePresets),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := loadContext()
			if err != nil {
				return err
			}
			entry, ok := ctx.presets.Entry(args[0])
			if !ok {
				return ctx.presets.UnknownError(args[0])
			}
			if asJSON {
				return emitPresetDocument(cmd, ctx, entry.View(ctx.presets.IsDefault(entry.Name)), ctx.warnings())
			}
			text, err := render.PresetShow(entry)
			if err != nil {
				return err
			}
			return emit(cmd, false, nil, ctx.presets.Warnings, text)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the preset as a schema-1 JSON envelope")
	return cmd
}

// useResult is the `result` of `gig preset use`: the machine default now in
// force, empty when cleared.
type useResult struct {
	Preset string `json:"preset"`
}

func presetUseCmd() *cobra.Command {
	var asJSON, clearDefault bool
	cmd := &cobra.Command{
		Use:   "use [name]",
		Short: "Set or clear the machine default preset",
		Long: `Set the machine default (~/.config/gig/config.yaml) to a preset, or clear it
with --clear. The preset must be one of yours or a shipped one: the machine
default applies in every directory, and a preset defined only in one repo's
gig.yaml exists only there. Clearing succeeds when there is no default.

Exit codes: 0 success, 1 unknown or repo-only preset or no $HOME, 2 usage error
(a name together with --clear, or neither).`,
		Example: `  gig preset use codex
  gig preset use --clear`,
		Args: usageArgs(cobra.MaximumNArgs(1)),
		ValidArgsFunction: firstArgCompletion(func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
			if clearDefault {
				return cobra.NoFileCompletions(cmd, args, prefix)
			}
			return completePresets(cmd, args, prefix)
		}),
		RunE: func(cmd *cobra.Command, args []string) error {
			if (len(args) == 1) == clearDefault {
				return envelope.Usage("give a preset name or --clear, not both and not neither")
			}
			ed, ctx, err := loadEditor()
			if err != nil {
				return err
			}
			if clearDefault {
				if err := ed.ClearUse(); err != nil {
					return err
				}
				return emit(cmd, asJSON, useResult{}, ctx.presets.Warnings, "machine default cleared\n")
			}
			if err := ed.Use(args[0]); err != nil {
				return err
			}
			human := fmt.Sprintf("machine default set to %q (%s)\n", args[0], config.MachinePath(ctx.root))
			return emit(cmd, asJSON, useResult{args[0]}, ctx.presets.Warnings, human)
		},
	}
	cmd.Flags().BoolVar(&clearDefault, "clear", false, "remove the machine default")
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}

// writeOp stores or checks one user preset.
type writeOp func(ed *presets.Editor, cmd *cobra.Command, args []string) (presets.Written, error)

// presetWriteCmd builds a command that reports a stored or checked user
// preset. confirm renders the human confirmation line.
func presetWriteCmd(use, short, long, example string, args cobra.PositionalArgs, op writeOp,
	confirm func(w presets.Written, args []string) string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use: use, Short: short, Long: long, Example: example,
		Args: usageArgs(args),
		RunE: func(cmd *cobra.Command, args []string) error {
			ed, ctx, err := loadEditor()
			if err != nil {
				return err
			}
			w, err := op(ed, cmd, args)
			if err != nil {
				return err
			}
			if asJSON {
				overlaid := *ctx
				overlaid.presets = ctx.presets.AfterWrite(w)
				warnings := append(overlaid.warnings(), w.Warnings...)
				return emitPresetDocument(cmd, &overlaid, w.View, warnings)
			}
			warnings := append(append([]string{}, ctx.presets.Warnings...), w.Warnings...)
			return emit(cmd, false, nil, warnings, confirm(w, args))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the stored preset as a schema-1 JSON envelope")
	return cmd
}

// saved is the confirmation line of an operation that stores a preset.
func saved(w presets.Written, _ []string) string {
	return fmt.Sprintf("saved preset %q (%s)\n", w.View.Name, w.View.Path)
}

const writeRules = `Before writing, gig checks the roles, CLI definitions (gig clis) and models
(one line of at most 128 characters). An extends value must name a user or
shipped preset, with no cycle and a chain of at most 5. When the role's CLI
lists effort levels, the effort must be among them or in the cached model
list (gig models) for the role's model. A refused write changes nothing.`

const presetCheckConfirmation = "preset %q is valid; nothing saved\n"

func presetPutCmd() *cobra.Command {
	var checkOnly bool
	cmd := presetWriteCmd("put <name>",
		"Create or replace a preset from a JSON preset on stdin",
		`Create or replace one of your presets (~/.config/gig/presets/<name>.yaml) from
a JSON object on stdin: {"description"?, "extends"?, "roles"?: {<role>:
{"cli"?, "model"?, "effort"?}}}. The whole preset is replaced.

`+writeRules+`

Use --check to run the same validation without saving. With --json, it
returns the preset document as it would be stored.

Exit codes: 0 saved or valid with --check, 1 refused (shipped name, unknown CLI, role or parent,
effort not offered, cycle, chain too long) or no $HOME, 2 malformed input.`,
		`  echo '{"extends":"claude","roles":{"worker":{"cli":"codex"}}}' | gig preset put mine`,
		cobra.ExactArgs(1),
		func(ed *presets.Editor, cmd *cobra.Command, args []string) (presets.Written, error) {
			data, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return presets.Written{}, fmt.Errorf("cannot read stdin: %w", err)
			}
			p, err := presets.ParseJSON(data)
			if err != nil {
				return presets.Written{}, err
			}
			if checkOnly {
				return ed.Check(args[0], p)
			}
			return ed.Put(args[0], p)
		}, func(w presets.Written, args []string) string {
			if checkOnly {
				return fmt.Sprintf(presetCheckConfirmation, w.View.Name)
			}
			return saved(w, args)
		})
	cmd.Flags().BoolVar(&checkOnly, "check", false, "validate the preset without saving")
	return cmd
}

func presetSetCmd() *cobra.Command {
	cmd := presetWriteCmd("set <name> <field> <value>",
		"Set one field of a preset, creating the preset when missing",
		`Set one field of one of your presets, creating it when missing. The field is
description, extends, or <role>.<cli|model|effort>. A shipped preset cannot be
edited: copy it first with gig preset cp. A repo preset of the same name is left
alone; yours then shadows it.

`+writeRules+`

Exit codes: 0 saved, 1 refused or no $HOME, 2 malformed field or value.`,
		`  gig preset set mine worker.cli codex
  gig preset set mine review.effort high
  gig preset set mine description "Codex for the heavy lifting"`,
		cobra.ExactArgs(3),
		func(ed *presets.Editor, _ *cobra.Command, args []string) (presets.Written, error) {
			return ed.SetField(args[0], args[1], args[2])
		}, saved)
	cmd.ValidArgsFunction = completePresetField
	return cmd
}

func presetUnsetCmd() *cobra.Command {
	cmd := presetWriteCmd("unset <name> <field>",
		"Remove one field of a preset, creating the preset when missing",
		`Remove one field of one of your presets, creating it when missing. The field is
description, extends, or <role>.<cli|model|effort>. A role left with no fields
is removed.

`+writeRules+`

Exit codes: 0 saved, 1 refused or no $HOME, 2 malformed field.`,
		`  gig preset unset mine worker.model
  gig preset unset mine extends`,
		cobra.ExactArgs(2),
		func(ed *presets.Editor, _ *cobra.Command, args []string) (presets.Written, error) {
			return ed.UnsetField(args[0], args[1])
		}, saved)
	cmd.ValidArgsFunction = completePresetField
	return cmd
}

const presetDescriptionFlag = "description"

func presetCpCmd() *cobra.Command {
	var description string
	cmd := presetWriteCmd("cp <from> <to>",
		"Copy a preset into a new user preset of your own",
		`Copy any preset (shipped, the repo's or yours) as it is defined into a new
preset of yours, so a shipped preset becomes editable. extends and roles are
kept. The new name must not be a shipped name or one of your presets.
The description defaults to "Copy of <from>". Use --description to set it.

`+writeRules+`

Exit codes: 0 saved, 1 refused or unknown preset or no $HOME, 2 invalid name
or empty description.`,
		`  gig preset cp claude-codex-kimi mine --description "Night shift"`,
		cobra.ExactArgs(2),
		func(ed *presets.Editor, cmd *cobra.Command, args []string) (presets.Written, error) {
			var override *string
			if cmd.Flags().Changed(presetDescriptionFlag) {
				override = &description
			}
			return ed.Copy(args[0], args[1], override)
		}, saved)
	cmd.Flags().StringVar(&description, presetDescriptionFlag, "", "description for the copy (default: Copy of <from>)")
	cmd.ValidArgsFunction = firstArgCompletion(completePresets)
	return cmd
}

func presetMvCmd() *cobra.Command {
	cmd := presetWriteCmd("mv <from> <to>",
		"Rename one of your presets",
		`Rename one of your presets. The machine default and the extends of your other
presets are repointed when they named it; a repo's gig.yaml is never touched.
Shipped and repo presets cannot be renamed, and the new name must not be a
shipped name or one of your presets.

`+writeRules+`

Exit codes: 0 renamed, 1 refused or unknown preset or no $HOME, 2 invalid name.`,
		`  gig preset mv mine team`,
		cobra.ExactArgs(2),
		func(ed *presets.Editor, _ *cobra.Command, args []string) (presets.Written, error) {
			return ed.Move(args[0], args[1])
		},
		func(w presets.Written, args []string) string {
			return fmt.Sprintf("renamed preset %q to %q (%s)\n", args[0], args[1], w.View.Path)
		})
	cmd.ValidArgsFunction = firstArgCompletion(completeUserPresets)
	return cmd
}

// removeResult is the `result` of `gig preset rm`.
type removeResult struct {
	Name    string `json:"name"`
	Removed bool   `json:"removed"`
}

func presetRmCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "rm <name>",
		Short: "Delete one of your presets",
		Long: `Delete one of your presets. Shipped and repo presets cannot be deleted, and a
preset that another of yours extends is refused (the message names them). When
the machine default named it, the default is cleared and a warning says so.

Exit codes: 0 removed, 1 refused or unknown preset or no $HOME, 2 invalid name.`,
		Example:           `  gig preset rm mine`,
		Args:              usageArgs(cobra.ExactArgs(1)),
		ValidArgsFunction: firstArgCompletion(completeUserPresets),
		RunE: func(cmd *cobra.Command, args []string) error {
			ed, ctx, err := loadEditor()
			if err != nil {
				return err
			}
			opWarnings, err := ed.Remove(args[0])
			if err != nil {
				return err
			}
			warnings := append(append([]string{}, ctx.presets.Warnings...), opWarnings...)
			human := fmt.Sprintf("removed preset %q\n", args[0])
			return emit(cmd, asJSON, removeResult{args[0], true}, warnings, human)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, jsonFlagUsage)
	return cmd
}
