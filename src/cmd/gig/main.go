package main

import (
	"fmt"
	"os"

	"github.com/sahil87/gig/internal/toolkit"
	"github.com/spf13/cobra"
)

// version is the binary version, overridden via -ldflags "-X main.version=..." at build time.
var version = "dev"

func main() {
	root := &cobra.Command{
		Use:   "gig",
		Short: "Agent CLI roster — which agent plays which role, and how to start it",
		Long: `Agent CLI roster — which agent plays which role, and how to start it.

gig is the one place that answers "which agent CLI, model and effort for this
role, here?" so that orchestrators (fab, hexokit) and people ask the same
question the same way. This build carries only the toolkit plumbing commands;
the role and launch commands are not implemented yet.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(
		updateCmd(),
		skillCmd(),
		helpDumpCmd(),
	)

	if err := root.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(toolkit.ExitGeneralError)
	}
}
