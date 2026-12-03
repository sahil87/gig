package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/sahil87/gig/internal/launch"
)

func runCmd() *cobra.Command {
	var req lookupRequest
	cmd := &cobra.Command{
		Use:   "run [role] [-- args...]",
		Short: "Run the agent that plays a role here on a prompt from stdin",
		Long: `Run the agent that plays a role here, headless, on a prompt read from stdin.
The role defaults to session. gig looks the role up exactly as "gig who" does,
context hooks included (unless --preset is given), then runs the CLI's headless
command in the current directory and passes the agent's stdout, stderr and exit
code through. Everything after -- is appended to the agent's arguments before
the prompt.

` + lookupRoleHelp + `

The CLI definition's prompt mode says how the prompt arrives: stdin streams
gig's stdin to the agent; argument reads all of stdin, strips trailing
newlines and passes it as the last argument; flag:<name> passes it after
<name>. In those two modes the agent's stdin is empty. A CLI with no headless
form cannot run: that is exit 1, before stdin is read.

gig runs the CLI directly, not through a shell, and from your PATH. From a
non-interactive caller that needs your shell's rc exports, run gig under
"$SHELL -i -c". A CLI definition's env references (NAME: "$OTHER") are read
from your environment; one that is unset is an error that names it. gig prints
nothing to stdout itself, warnings go to stderr, and --json only shapes gig's
own failures, which happen before the agent starts: an agent that fails
produces no gig error line and no envelope. gig forwards SIGINT, SIGTERM,
SIGHUP and SIGQUIT to the agent and exits when it does.

Exit codes: the agent's own (128 plus the signal number if a signal killed it);
1 unknown preset or CLI, no headless form, a binary not on PATH, an unset env
reference or no $HOME; 2 usage error.`,
		Example: `  echo "summarise the diff" | gig run quick
  gig run review --preset claude-codex < prompt.md
  gig run worker --cli codex -- --skip-git-repo-check < prompt.md`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			role, extra, err := launchArgs(cmd, args)
			if err != nil {
				return err
			}
			out, _, err := req.resolve(cmd, role)
			if err != nil {
				return err
			}
			l, err := launch.Prepare(out.Decision, launch.Run, extra, os.Environ())
			if err != nil {
				return err
			}
			code, err := l.Run(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if code != 0 {
				return &exitCodeError{code}
			}
			return nil
		},
	}
	req.addFlags(cmd, "launch", launchJSONUsage)
	return cmd
}
