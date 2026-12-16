package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/chats"
	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/launch"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/resolve"
	"github.com/sahil87/gig/internal/roles"
)

type switchSourceKind int

const (
	switchSourceLive switchSourceKind = iota
	switchSourceExportID
	switchSourceBundle
)

type switchOptions struct {
	flags      resolve.Flags
	role       string
	cwd        string
	mode       string
	summarySrc string
	redact     bool
	prepare    bool
	asJSON     bool
}

type switchResult struct {
	Mode           string            `json:"mode"`
	ExportID       string            `json:"export_id"`
	Origin         chats.Origin      `json:"origin"`
	CLI            string            `json:"cli"`
	Model          string            `json:"model"`
	Effort         string            `json:"effort"`
	Chat           *string           `json:"chat"`
	Path           string            `json:"path"`
	Cwd            string            `json:"cwd"`
	Argv           []string          `json:"argv"`
	Env            map[string]string `json:"env"`
	StartPrompt    string            `json:"start_prompt"`
	Prompt         *string           `json:"prompt"`
	TranscriptPath string            `json:"transcript_path"`
	SummaryPath    *string           `json:"summary_path"`
}

type switchPlan struct {
	source       string
	kind         switchSourceKind
	originDef    *clis.Definition
	originID     string
	summaryBytes []byte
	cwd          string
	decision     resolve.Decision
	targetDef    *clis.Definition
	prepared     *launch.Launch
	warnings     []string
}

func switchCmd() *cobra.Command {
	opts := switchOptions{role: roles.Session, mode: chats.ImportModeAuto}
	cmd := &cobra.Command{
		Use:   "switch <source> [flags] [-- args...]",
		Short: "Switch a live chat or exported snapshot to another agent CLI or preset",
		Long: `Switch a live chat (<cli>:<id>), a stored export (<YYMMDD-xxxxxx>), or a
portable snapshot directory or .tar.gz archive to a target agent CLI, preset,
model, effort or working directory.

In native/canonical modes (claude, codex, pi, copilot), gig exports when
needed, writes a fresh target session atomically at --cwd (never mutating the
source chat), and starts the target CLI with its resume arguments and resolved
model/effort flags. In prompt mode (or --mode prompt), gig materializes
transcript.md and delivers a handoff prompt via the CLI's start_prompt mode
(or prints it to stderr when start_prompt is empty).

With --prepare, gig validates, exports/imports and builds the target argv
without exec'ing or recording usage telemetry.

Exit codes: the target CLI's own once exec'd (0 on --prepare); 1 operational
failure (missing source/binary/preset, unset env, unsupported mode, no $HOME);
2 usage error.`,
		Example: `  gig switch claude:6f1c2a9e-0000-4000-8000-000000000001 --preset codex --cwd ../wt
  gig switch 261215-k8m2p4 --cli pi --prepare --json
  gig switch handoff.tar.gz --role worker --preset claude-codex-kimi`,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completeSwitchSources,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSwitch(cmd, args, opts)
		},
	}
	registerSwitchFlags(cmd, &opts)
	return cmd
}

func registerSwitchFlags(cmd *cobra.Command, opts *switchOptions) {
	cmd.Flags().StringVarP(&opts.flags.Preset, presetFlag, presetShort, "", "resolve target CLI/model/effort from this preset (not saved)")
	cmd.Flags().StringVar(&opts.role, "role", roles.Session, "role within the preset/config (default: session)")
	cmd.Flags().StringVarP(&opts.flags.CLI, cliFlag, cliShort, "", "target agent CLI (overrides preset; not saved)")
	cmd.Flags().StringVarP(&opts.flags.Model, modelFlag, modelShort, "", "override model for the target launch (not saved)")
	cmd.Flags().StringVarP(&opts.flags.Effort, effortFlag, effortShort, "", "override effort for the target launch (not saved)")
	cmd.Flags().StringVar(&opts.cwd, "cwd", "", "working directory for imported session and launched process")
	cmd.Flags().StringVar(&opts.mode, "mode", chats.ImportModeAuto, "import mode: auto, native, canonical, or prompt")
	cmd.Flags().StringVar(&opts.summarySrc, "summary", "", "attach a summary Markdown file (or - for stdin) when switching from a live chat")
	cmd.Flags().BoolVar(&opts.redact, "redact", false, "scrub common credential patterns when exporting a live chat")
	cmd.Flags().BoolVar(&opts.prepare, "prepare", false, "prepare session and print result without exec'ing or recording telemetry")
	cmd.Flags().BoolVar(&opts.asJSON, "json", false, "with --prepare, emit schema-1 SwitchResult JSON; otherwise shape gig pre-exec errors")
	for name, complete := range map[string]completionFunc{
		cliFlag:    completeCLIs,
		modelFlag:  completeModels,
		effortFlag: completeEfforts,
		presetFlag: completePresets,
		"role":     completeRoles,
		"mode":     completeImportModes,
	} {
		if err := cmd.RegisterFlagCompletionFunc(name, complete); err != nil {
			panic(err)
		}
	}
}

func runSwitch(cmd *cobra.Command, args []string, opts switchOptions) error {
	source, extra, kind, originCLI, originID, err := parseSwitchArgs(cmd, args, opts)
	if err != nil {
		return err
	}
	cwd, err := resolveSwitchCwd(cmd, opts.cwd)
	if err != nil {
		return err
	}
	plan, err := validateSwitchPlan(cmd, source, kind, originCLI, originID, cwd, extra, opts)
	if err != nil {
		return err
	}
	return executeSwitchPlan(cmd, plan, extra, opts)
}

func parseSwitchArgs(cmd *cobra.Command, args []string, opts switchOptions) (string, []string, switchSourceKind, string, string, error) {
	positional := args
	var extra []string
	if dash := cmd.ArgsLenAtDash(); dash >= 0 {
		positional, extra = args[:dash], args[dash:]
	}
	if len(positional) != 1 {
		return "", nil, 0, "", "", envelope.Usage("accepts 1 arg(s) before --, received %d", len(positional))
	}
	source := positional[0]
	if source == "" {
		return "", nil, 0, "", "", envelope.Usage("source must not be empty")
	}
	flags := cmd.Flags()
	if flags.Changed("cwd") && opts.cwd == "" {
		return "", nil, 0, "", "", envelope.Usage("--cwd requires a directory")
	}
	if flags.Changed("summary") && opts.summarySrc == "" {
		return "", nil, 0, "", "", envelope.Usage("--summary requires a file path or -")
	}
	switch opts.mode {
	case chats.ImportModeAuto, chats.ImportModeNative, chats.ImportModeCanonical, chats.ImportModePrompt:
	default:
		return "", nil, 0, "", "", envelope.Usage("invalid --mode %q (want auto, native, canonical, or prompt)", opts.mode)
	}
	if !roles.ValidName(opts.role) {
		return "", nil, 0, "", "", envelope.Usage("invalid role name %q (%s)", opts.role, nameRule)
	}
	kind := classifySwitchSource(source)
	if kind != switchSourceLive && (flags.Changed("summary") || opts.redact) {
		return "", nil, 0, "", "", envelope.Usage("--summary and --redact are only valid when switching from a live chat reference (<cli>:<id>)")
	}
	if kind != switchSourceLive {
		return source, extra, kind, "", "", nil
	}
	cliName, id, err := chats.ParseReference(source)
	if err != nil {
		return "", nil, 0, "", "", err
	}
	if err := chats.CheckToken(id); err != nil {
		return "", nil, 0, "", "", err
	}
	if !roles.ValidName(cliName) {
		return "", nil, 0, "", "", envelope.Usage("invalid CLI name %q", cliName)
	}
	return source, extra, kind, cliName, id, nil
}

func classifySwitchSource(source string) switchSourceKind {
	if chats.ValidExportID(source) {
		return switchSourceExportID
	}
	if _, err := os.Lstat(source); err == nil {
		return switchSourceBundle
	}
	if strings.Contains(source, ":") {
		return switchSourceLive
	}
	return switchSourceBundle
}

func resolveSwitchCwd(cmd *cobra.Command, rawCwd string) (string, error) {
	if cmd.Flags().Changed("cwd") {
		abs, err := filepath.Abs(rawCwd)
		if err != nil {
			return "", fmt.Errorf("cannot resolve --cwd: %w", err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("invalid --cwd %q: %w", rawCwd, err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("--cwd %q is not a directory", abs)
		}
		return abs, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("cannot read the working directory: %w", err)
	}
	return wd, nil
}

func validateSwitchPlan(cmd *cobra.Command, source string, kind switchSourceKind, originCLI, originID, cwd string, extra []string, opts switchOptions) (*switchPlan, error) {
	root, err := config.Root()
	if err != nil {
		return nil, err
	}
	ctx, err := loadContextAt(root, cwd)
	if err != nil {
		return nil, err
	}
	lookup := lookupWithHooks(ctx)
	if err := checkKnownOrAliasRole(cmd, lookup, opts.role); err != nil {
		return nil, err
	}
	if opts.flags.CLI != "" {
		if _, err := lookupCLI(lookup.defs, opts.flags.CLI); err != nil {
			printWarnings(cmd, lookup.loadingWarnings)
			return nil, err
		}
	}

	plan := &switchPlan{source: source, kind: kind, originID: originID, cwd: cwd}
	var hasNative bool
	var exportID string
	if kind == switchSourceLive {
		originDef, summaryBytes, err := validateLiveSource(cmd, lookup, originCLI, originID, opts.summarySrc)
		if err != nil {
			return nil, err
		}
		plan.originDef = originDef
		plan.summaryBytes = summaryBytes
		hasNative = originDef.Chat.Import != nil
	} else {
		manifest, err := chats.PeekSourceManifest(source)
		if err != nil {
			printWarnings(cmd, lookup.loadingWarnings)
			return nil, err
		}
		originCLI = manifest.Origin.CLI
		hasNative = manifest.HasNative
		exportID = manifest.ID
	}

	out, warnings, err := resolveSwitchTarget(cmd, lookup, opts.role, opts.flags, kind, originCLI)
	if err != nil {
		return nil, err
	}
	plan.warnings = warnings
	plan.decision = out.Decision
	targetDef, err := lookup.defs.Lookup(out.Decision.CLI)
	if err != nil {
		printWarnings(cmd, warnings)
		return nil, err
	}
	plan.targetDef = targetDef

	if err := validateTargetLaunch(plan, originCLI, hasNative, exportID, extra, opts.mode); err != nil {
		printWarnings(cmd, warnings)
		return nil, err
	}
	return plan, nil
}

func validateLiveSource(cmd *cobra.Command, lookup *loadedLookup, originCLI, originID, summarySrc string) (*clis.Definition, []byte, error) {
	originDef, err := lookupCLI(lookup.defs, originCLI)
	if err != nil {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, err
	}
	if err := chats.CheckLocatorID(originDef, originID); err != nil {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, err
	}
	if originDef.Chat == nil || originDef.Chat.Export == nil || originDef.Chat.Export.Reader == "" {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, fmt.Errorf("gig cannot export %s chats", originDef.Name)
	}
	if cmd.Flags().Changed("summary") {
		summaryBytes, err := chats.ReadSummarySource(summarySrc, cmd.InOrStdin())
		if err != nil {
			printWarnings(cmd, lookup.loadingWarnings)
			return nil, nil, err
		}
		return originDef, summaryBytes, nil
	}
	return originDef, nil, nil
}

func resolveSwitchTarget(cmd *cobra.Command, lookup *loadedLookup, role string, flags resolve.Flags, kind switchSourceKind, originCLI string) (*resolve.Outcome, []string, error) {
	if flags.Preset == "" && flags.CLI == "" {
		if kind == switchSourceLive {
			flags.CLI = originCLI
		} else if originCLI != "" {
			if _, err := lookup.defs.Lookup(originCLI); err == nil {
				flags.CLI = originCLI
			}
		}
	}
	out, err := lookup.resolve(role, flags)
	if err != nil {
		printWarnings(cmd, lookup.loadingWarnings)
		return nil, nil, err
	}
	warnings := uniqueWarnings(append(append([]string{}, lookup.loadingWarnings...), out.Warnings...))
	return out, warnings, nil
}

func validateTargetLaunch(plan *switchPlan, originCLI string, hasNative bool, exportID string, extra []string, mode string) error {
	if len(plan.decision.Command.Start) == 0 {
		return fmt.Errorf("CLI %q has an empty command", plan.decision.CLI)
	}
	predictedMode, err := chats.PrevalidateImport(mode, plan.targetDef, originCLI, hasNative, exportID)
	if err != nil {
		return err
	}
	if predictedMode == chats.ImportModeNative || predictedMode == chats.ImportModeCanonical {
		if plan.targetDef.Chat == nil || len(plan.targetDef.Chat.Resume) == 0 {
			return fmt.Errorf("%s cannot resume a chat (no chat.resume in its definition)", plan.targetDef.Name)
		}
	}
	prepared, err := launch.Prepare(plan.decision, launch.Start, extra, os.Environ())
	if err != nil {
		return err
	}
	plan.prepared = prepared
	return nil
}

func executeSwitchPlan(cmd *cobra.Command, plan *switchPlan, extra []string, opts switchOptions) error {
	importSource := plan.source
	if plan.kind == switchSourceLive {
		expRes, err := chats.ExportChat(chats.ExportOptions{
			Def:     plan.originDef,
			ID:      plan.originID,
			Summary: plan.summaryBytes,
			Redact:  opts.redact,
		})
		if err != nil {
			printWarnings(cmd, plan.warnings)
			return err
		}
		importSource = expRes.ID
	}
	impRes, err := chats.ImportChat(chats.ImportOptions{
		Source:    importSource,
		TargetDef: plan.targetDef,
		Cwd:       plan.cwd,
		Mode:      opts.mode,
	})
	if err != nil {
		printWarnings(cmd, plan.warnings)
		return err
	}
	finalArgv, err := buildSwitchArgv(plan.decision.Command.Start, plan.targetDef, impRes, extra)
	if err != nil {
		printWarnings(cmd, plan.warnings)
		return err
	}
	printWarnings(cmd, plan.warnings)

	if opts.prepare {
		return emitSwitchPrepare(cmd, plan, impRes, finalArgv, opts.asJSON)
	}
	if curWd, err := os.Getwd(); err != nil || curWd != plan.cwd {
		if err := os.Chdir(plan.cwd); err != nil {
			return fmt.Errorf("cannot change directory to %s: %w", plan.cwd, err)
		}
	}
	if impRes.Mode == chats.ImportModePrompt && plan.targetDef.StartPrompt == "" && impRes.Prompt != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "prompt (%s): %s\n", impRes.Path, *impRes.Prompt)
	}
	startPing().wait()
	plan.prepared.Argv = finalArgv
	return plan.prepared.Exec()
}

func buildSwitchArgv(baseArgv []string, targetDef *clis.Definition, impRes chats.ImportResult, extra []string) ([]string, error) {
	if impRes.Mode == chats.ImportModeNative || impRes.Mode == chats.ImportModeCanonical {
		rArgs, err := resumeArgs(targetDef, *impRes.ID, false)
		if err != nil {
			return nil, err
		}
		out := append(slices.Clone(baseArgv), rArgs...)
		return append(out, extra...), nil
	}
	if targetDef.StartPrompt != "" {
		return launch.RunArgv(baseArgv, extra, targetDef.StartPrompt, *impRes.Prompt), nil
	}
	return append(slices.Clone(baseArgv), extra...), nil
}

func emitSwitchPrepare(cmd *cobra.Command, plan *switchPlan, impRes chats.ImportResult, finalArgv []string, asJSON bool) error {
	if asJSON {
		envMap := plan.decision.Env
		if envMap == nil {
			envMap = map[string]string{}
		}
		res := switchResult{
			Mode:           impRes.Mode,
			ExportID:       impRes.FromExport,
			Origin:         impRes.Origin,
			CLI:            plan.decision.CLI,
			Model:          plan.decision.Model,
			Effort:         plan.decision.Effort,
			Chat:           impRes.Chat,
			Path:           impRes.Path,
			Cwd:            plan.cwd,
			Argv:           finalArgv,
			Env:            envMap,
			StartPrompt:    plan.targetDef.StartPrompt,
			Prompt:         impRes.Prompt,
			TranscriptPath: impRes.TranscriptPath,
			SummaryPath:    impRes.SummaryPath,
		}
		return writeEnvelope(cmd, res, nil, plan.warnings)
	}
	human := render.SwitchPrepare(render.SwitchPrepareInfo{
		Mode:     impRes.Mode,
		ExportID: impRes.FromExport,
		Origin:   impRes.Origin,
		CLI:      plan.decision.CLI,
		Model:    plan.decision.Model,
		Effort:   plan.decision.Effort,
		Chat:     impRes.Chat,
		Path:     impRes.Path,
		Cwd:      plan.cwd,
		Argv:     finalArgv,
		Prompt:   impRes.Prompt,
	})
	_, err := fmt.Fprint(cmd.OutOrStdout(), human)
	return err
}
