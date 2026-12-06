package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/launch"
)

const launchJSONUsage = "print gig's own failures as a schema-1 JSON error envelope (the agent's output is never wrapped)"

func startCmd(complete completionFunc) *cobra.Command {
	var req lookupRequest
	cmd := &cobra.Command{
		Use:   "start [role] [-- args...]",
		Short: "Start the agent that plays a role here, replacing this process",
		Long: `Start the agent that plays a role here. The role defaults to session. gig looks
the role up exactly as "gig who" does, context hooks included (unless --preset
is given), then replaces itself with the CLI's interactive start command, in
the current directory, with the same PID, stdin, stdout and stderr. Everything
after -- is appended to the agent's arguments unchanged.

For a known role, gig <role> is shorthand for gig start <role>.

--resume <cli>:<id> and --fork <cli>:<id> select the CLI that wrote the chat,
as --cli would, and append its resume or fork arguments to the start command.
Checks run in this order: the reference's shape (exit 2) before anything is
read; gig's configuration (exit 1 when $HOME is unusable); the CLI and id
guards once the definitions load (exit 2), before any chat store is touched;
whether the CLI can resume or fork (exit 1). gig never checks that the chat
exists.

` + lookupRoleHelp + `

gig runs the CLI directly, not through a shell, and from your PATH. From a
non-interactive caller that needs your shell's rc exports, run gig under
"$SHELL -i -c". A CLI definition's env references (NAME: "$OTHER") are read
from your environment; one that is unset is an error that names it. gig prints
nothing to stdout before the agent starts, warnings go to stderr, and --json
only shapes gig's own failures, which happen before the agent starts.

Exit codes: the agent's own once it runs; 1 unknown preset or CLI, a binary not
on PATH, an unset env reference or no $HOME; 2 usage error.`,
		Example: `  gig start
  gig start worker --preset claude-codex
  gig start review -c codex -m gpt-5.6-sol -e xhigh
  gig start worker -- --resume
  gig start --resume claude:6f1c2a9e-0000-4000-8000-000000000001`,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: complete,
		RunE: func(cmd *cobra.Command, args []string) error {
			role, _, extra, err := launchArgs(cmd, args, 1)
			if err != nil {
				return err
			}
			return startRole(cmd, &req, role, extra)
		},
	}
	req.addFlags(cmd, "launch", launchJSONUsage)
	req.addChatFlags(cmd)
	return cmd
}

// startRole is the launch path shared by start, shorthand and the menu.
func startRole(cmd *cobra.Command, req *lookupRequest, role string, extra []string) error {
	out, _, err := req.resolve(cmd, role)
	if err != nil {
		return err
	}
	l, err := launch.Prepare(out.Decision, launch.Start, extra, os.Environ())
	if err != nil {
		return err
	}
	// Exec does not return, so this is the ping's only moment. Most starts
	// have none due and Wait returns at once; when one is due it holds the
	// agent at most the sender's 300 ms, answered or not.
	startPing().Wait()
	return l.Exec()
}
