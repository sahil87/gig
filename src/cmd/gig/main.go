package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sahil87/gig/internal/envelope"
	"github.com/spf13/cobra"
)

// version is the binary version, overridden via -ldflags "-X main.version=..." at build time.
var version = "dev"

func main() {
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		os.Exit(report(err, os.Args[1:], os.Stdout, os.Stderr))
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "gig",
		Short: "Agent CLI roster — which agent plays which role, and how to start it",
		Long: `Agent CLI roster — which agent plays which role, and how to start it.

gig is the one place that answers "which agent CLI, model and effort for this
role, here?" so that orchestrators (fab, hexokit) and people ask the same
question the same way. This build can answer the question (who) and list the
agent CLIs it knows (clis); presets, starting agents, context hooks and model
discovery are not implemented yet.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetUsageTemplate(examplesAfterFlags(root.UsageTemplate()))
	// Flag-parse errors are usage errors (exit 2), like argument-count errors.
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return envelope.Usage("%v", err)
	})

	root.AddCommand(
		whoCmd(),
		clisCmd(),
		updateCmd(),
		skillCmd(),
		helpDumpCmd(),
	)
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

// jsonRequested reports whether --json appears before any "--" terminator.
func jsonRequested(args []string) bool {
	for _, a := range args {
		switch a {
		case "--":
			return false
		case "--json", "--json=true":
			return true
		}
	}
	return false
}
