package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/sahil87/gig/internal/roles"
	"github.com/sahil87/gig/internal/suggest"
	"github.com/spf13/cobra"
)

// version is the binary version, overridden via -ldflags "-X main.version=..." at build time.
var version = "dev"

func main() {
	root := newRootCmd(os.Args[1:])
	if err := root.Execute(); err != nil {
		var agent *exitCodeError
		if errors.As(err, &agent) {
			os.Exit(agent.code) // the agent's exit code; gig prints nothing
		}
		os.Exit(report(err, os.Args[1:], os.Stdout, os.Stderr))
	}
}

// exitCodeError carries the exit code of the agent `gig run` waited for. It
// is not a gig failure, so main exits with it without a message or envelope.
type exitCodeError struct{ code int }

func (e *exitCodeError) Error() string { return fmt.Sprintf("the agent exited with status %d", e.code) }

func newRootCmd(rawArgs []string) *cobra.Command {
	root := &cobra.Command{
		Use:   "gig",
		Short: "Agent CLI roster — which agent plays which role, and how to start it",
		Long: `Agent CLI roster — which agent plays which role, and how to start it.

With no command, gig prints the roster for the current directory, the same as
gig who --all.

For a known role, gig <role> starts its agent, the same as gig start <role>.
Command names take precedence. An unknown first word is a usage error.

gig completion <shell> prints a script that completes commands, roles, presets,
CLIs, models and efforts.

gig is the one place that answers "which agent CLI, model and effort for this
role, here?" so that tools (fab, hexokit) and people ask the same
question the same way. This build can answer the question (who), start the
agent for a role (start) or run it headless on a prompt (run), list the agent
CLIs it knows (clis) and the models each offers (models), keep the presets
that assign them to roles (preset), let a tool register the roles it uses
(role) and the context hooks that name a preset for where you are (hook).`,
		Example: `  gig
  gig review
  gig review --cli codex -- --resume
  gig who --all`,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: firstArgCompletion(completeShorthandRoles),
		Version:           version,
		SilenceUsage:      true,
		SilenceErrors:     true,
	}
	root.SetUsageTemplate(examplesAfterFlags(root.UsageTemplate()))
	launchCompletion := firstArgCompletion(completeRoles)
	start := startCmd(launchCompletion)
	run := runCmd(launchCompletion)
	root.AddCommand(
		whoCmd(),
		start,
		run,
		clisCmd(),
		modelsCmd(),
		presetCmd(),
		roleCmd(),
		hookCmd(),
		updateCmd(),
		skillCmd(),
		helpDumpCmd(),
	)
	args, registry := rewriteRoleArgs(root, rawArgs, start.Name())
	if len(args) > 0 && isCompletionRequest(args[0]) {
		args = normalizeCompletionArgs(root, start, run, args)
	} else {
		args = normalizeEmptyShortValues(root, args)
	}
	root.SetArgs(args)
	root.RunE = func(cmd *cobra.Command, args []string) error {
		return runRoot(cmd, args, registry)
	}
	// Flag-parse errors are usage errors (exit 2), like argument-count errors.
	// On the root, a misspelt command is reported as such even when flags
	// follow it (`gig bogus --json`), since the root defines none of them.
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		if c == root {
			if name := unknownCommand(root, rawArgs); name != "" {
				return unknownCommandError(root, name, registry)
			}
		}
		return envelope.Usage("%v", err)
	})
	return root
}

// examplesAfterFlags moves the Examples block below Flags: the toolkit help
// standard puts a short summary first and usage examples after the flags.
func examplesAfterFlags(tmpl string) string {
	const examples = "{{if .HasExample}}\n\nExamples:\n{{.Example}}{{end}}"
	const flags = "{{if .HasAvailableLocalFlags}}\n\nFlags:\n{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}"
	if !strings.Contains(tmpl, examples) || !strings.Contains(tmpl, flags) {
		return tmpl
	}
	tmpl = strings.Replace(tmpl, examples, "", 1)
	return strings.Replace(tmpl, flags, flags+examples, 1)
}

// report prints a failed command's error and returns the exit status. The
// message always goes to stderr; with --json anywhere in the arguments it is
// also printed as an error envelope on stdout, so even failures raised by
// cobra before a command runs (bad flags, wrong argument counts) stay
// machine-readable.
func report(err error, args []string, stdout, stderr *os.File) int {
	code, exit := envelope.Classify(err)
	fmt.Fprintf(stderr, "gig: %s\n", err)
	if jsonRequested(args) {
		stdout.Write(envelope.Failure(code, err.Error()))
	}
	return exit
}

const rosterHint = "gig <role> starts one; gig preset use <name> changes the default; gig -h lists commands"

// runRoot prints the roster and a hint for a bare gig. Stray arguments report
// an unknown command as a usage error.
func runRoot(cmd *cobra.Command, args []string, registry *roles.Registry) error {
	if len(args) > 0 {
		return unknownCommandError(cmd, args[0], registry)
	}
	if err := runRoster(cmd, lookupRequest{}); err != nil {
		return err
	}
	_, err := fmt.Fprintln(cmd.ErrOrStderr(), rosterHint)
	return err
}

func unknownCommandError(root *cobra.Command, name string, registry *roles.Registry) error {
	printWarnings(root, registry.Warnings)
	clause := ""
	if nearest, ok := suggest.Nearest(name, commandSuggestionCandidates(root, registry)); ok {
		clause = suggest.Clause(nearest)
	}
	return envelope.Usage("unknown command %q for %q%s", name, root.CommandPath(), clause)
}

// commandSuggestionCandidates gives priority to visible commands, then shipped
// roles, then registered roles. Each group is alphabetical.
func commandSuggestionCandidates(root *cobra.Command, registry *roles.Registry) []string {
	reserved := reservedCommandNames(root)
	var names []string
	for _, cmd := range root.Commands() {
		if !cmd.Hidden {
			names = append(names, cmd.Name())
		}
	}
	for _, role := range roleSuggestionCandidates(registry) {
		if _, isReserved := reserved[role]; !isReserved {
			names = append(names, role)
		}
	}
	return names
}

// unknownCommand returns the first positional token when Cobra finds no
// subcommand, skipping flags and their separate values. An empty result
// means there is no unknown command to report.
func unknownCommand(root *cobra.Command, args []string) string {
	if found, _, _ := root.Find(args); found != root {
		return ""
	}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			return ""
		case valueFlags[a]:
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return a
		}
	}
	return ""
}

// Exact tokens in valueFlags consume the next argument, even if it looks like
// a flag. Tokens with attached values (such as -ccodex or --cli=codex) carry
// their values themselves.
var valueFlags = map[string]bool{
	"--" + cliFlag: true, "-" + cliShort: true,
	"--" + modelFlag: true, "-" + modelShort: true,
	"--" + effortFlag: true, "-" + effortShort: true,
	"--" + presetFlag: true, "-" + presetShort: true,
}

// jsonRequested reports whether --json is on in the raw arguments: bare
// `--json`, or `--json=<bool>` with a true value, before any "--" terminator.
// The scan skips separate values of both long and short override flags.
func jsonRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return false
		case valueFlags[a]:
			i++ // the next token is this flag's value
		case a == "--json":
			return true
		case strings.HasPrefix(a, "--json="):
			if on, err := strconv.ParseBool(strings.TrimPrefix(a, "--json=")); err == nil {
				return on
			}
		}
	}
	return false
}
