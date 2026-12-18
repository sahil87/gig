// Package launch starts the agent a resolved decision names: it builds the
// argument list and environment, finds the binary on the caller's PATH, and
// either replaces the gig process with it (Exec) or runs it as a child and
// passes its output and exit code through (Run). The agent is never run
// through a shell.
package launch

import (
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/resolve"
)

// Kind says which of a definition's commands to launch.
type Kind int

const (
	Start Kind = iota // interactive: the definition's start command
	Run               // headless: the definition's run command, with a prompt
)

// Launch is an agent launch that passed every pre-launch check: the binary
// was found, the headless form exists when asked for, and every environment
// reference resolved. Nothing has been started or read from stdin yet.
type Launch struct {
	Path   string   // the resolved binary
	Argv   []string // argv[0] is the name from the definition; for Run, without the prompt
	Env    []string // the child's environment
	Prompt *string  // Run uses stdin when nil

	promptMode  string // the definition's prompt mode
	readsPrompt bool   // Run only: the prompt goes into the arguments
}

// Prepare resolves the launch for d and runs every check that can fail
// before the agent starts, in the order: headless form, environment, binary.
// extra is appended to the argument list verbatim; environ is the caller's
// environment (KEY=VALUE entries).
func Prepare(d resolve.Decision, kind Kind, extra, environ []string) (*Launch, error) {
	argv := d.Command.Start
	if kind == Run {
		if len(d.Command.Run) == 0 {
			return nil, fmt.Errorf("CLI %q cannot run headless (its definition has no run command)", d.CLI)
		}
		argv = d.Command.Run
	}
	env, err := Env(d.CLI, environ, d.Env)
	if err != nil {
		return nil, err
	}
	path, err := Find(d.CLI, argv)
	if err != nil {
		return nil, err
	}
	l := &Launch{Path: path, Argv: appendCopy(argv, extra...), Env: env, promptMode: d.Command.Prompt}
	l.readsPrompt = kind == Run && ReadsPrompt(d.Command.Prompt)
	return l, nil
}

// Env returns base plus, for each entry in refs:
//   - NAME: "$OTHER" → NAME=<value of OTHER in base>
//   - NAME: toggle   → NAME=<toggle> ("0", "1", "true", "false")
//
// Each entry replaces any NAME already in base; nothing else is added. An
// OTHER that is unset or empty fails with an error naming both variables and
// never a value; with several missing, the first in sorted NAME order is
// reported. base is not changed.
func Env(cli string, base []string, refs map[string]string) ([]string, error) {
	names := make([]string, 0, len(refs))
	for name := range refs {
		names = append(names, name)
	}
	sort.Strings(names)
	values := make(map[string]string, len(names))
	for _, name := range names {
		rawVal := refs[name]
		if !clis.IsEnvRef(rawVal) {
			values[name] = rawVal
			continue
		}
		other := strings.TrimPrefix(rawVal, "$")
		value := lookup(base, other)
		if value == "" {
			return nil, fmt.Errorf("CLI %q needs $%s (for %s), which is not set", cli, other, name)
		}
		values[name] = value
	}
	out := make([]string, 0, len(base)+len(names))
	for _, entry := range base {
		if _, replaced := values[entryName(entry)]; !replaced {
			out = append(out, entry)
		}
	}
	for _, name := range names {
		out = append(out, name+"="+values[name])
	}
	return out, nil
}

// lookup returns the value of name in environ; as in a child process, the
// last entry for a name wins.
func lookup(environ []string, name string) string {
	value := ""
	for _, entry := range environ {
		if entryName(entry) == name {
			value = strings.TrimPrefix(entry, name+"=")
		}
	}
	return value
}

func entryName(entry string) string {
	name, _, _ := strings.Cut(entry, "=")
	return name
}

// ReadsPrompt reports whether a prompt mode puts the prompt into the
// arguments (argument, flag:<name>) rather than streaming it on stdin.
func ReadsPrompt(mode string) bool {
	return mode == clis.PromptArgument || strings.HasPrefix(mode, clis.PromptFlagPref)
}

// RunArgv returns run + extra, then the prompt as the last argument
// (argument mode) or as "<flag> <prompt>" (flag:<flag> mode). In stdin mode
// the prompt is not part of the arguments. The inputs are not changed.
func RunArgv(run, extra []string, mode, prompt string) []string {
	argv := appendCopy(run, extra...)
	switch {
	case mode == clis.PromptArgument:
		argv = append(argv, prompt)
	case strings.HasPrefix(mode, clis.PromptFlagPref):
		argv = append(argv, strings.TrimPrefix(mode, clis.PromptFlagPref), prompt)
	}
	return argv
}

// TrimPromptNewlines strips trailing newlines ("\n" and "\r\n") from a
// prompt, as "$(cat)" does in a shell; nothing else is touched.
func TrimPromptNewlines(s string) string {
	for {
		switch {
		case strings.HasSuffix(s, "\r\n"):
			s = strings.TrimSuffix(s, "\r\n")
		case strings.HasSuffix(s, "\n"):
			s = strings.TrimSuffix(s, "\n")
		default:
			return s
		}
	}
}

// Find resolves argv[0] on the caller's PATH (a name with a slash is checked
// as a path). A miss names the CLI, the binary and the user definition to
// edit.
func Find(cli string, argv []string) (string, error) {
	if len(argv) == 0 || argv[0] == "" {
		return "", fmt.Errorf("CLI %q has an empty command", cli)
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		if errors.Is(err, exec.ErrDot) {
			return "", fmt.Errorf("CLI %q runs %q, which resolves to the working directory; use an absolute path", cli, argv[0])
		}
		return "", fmt.Errorf("CLI %q runs %q, which is not on PATH; install it, or point ~/.config/gig/clis/%s.yaml at it", cli, argv[0], cli)
	}
	return path, nil
}

// Installed checks a definition's executable using its own session defaults.
func Installed(def *clis.Definition) bool {
	start, err := def.StartForInstallCheck("")
	if err != nil {
		return false
	}
	_, err = Find(def.Name, start)
	return err == nil
}

// appendCopy returns a new slice holding base then more.
func appendCopy(base []string, more ...string) []string {
	out := make([]string, 0, len(base)+len(more))
	return append(append(out, base...), more...)
}
