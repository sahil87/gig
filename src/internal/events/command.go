// Package events installs, removes and inspects the lifecycle-event hooks a
// tool registers in an agent CLI's own configuration. gig is not in the hot
// path: the per-CLI payload facts are substituted into the caller's command
// once, at install time, and the installed command always exits 0 while
// discarding its own output (the observer contract).
package events

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// Entry is one installed hook: the moment it reports, the CLI's native event
// and matcher, and the exact command gig writes.
type Entry struct {
	Moment  string `json:"moment,omitempty"`
	Event   string `json:"event"`
	Matcher string `json:"matcher,omitempty"`
	Command string `json:"command"`
}

// The mark that makes an installed command gig's: the $0 argument after the
// sh -c body, `gig-events:<tool>`. The whole command must match this shape;
// a command that merely contains the mark elsewhere is not gig's.
var markRE = regexp.MustCompile(`^/bin/sh -c '.*' gig-events:([A-Za-z0-9_-]+)$`)

// toolNameRE is the grammar a --by value must satisfy (a role name).
var toolNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ValidTool reports whether name is a usable --by value.
func ValidTool(name string) bool { return toolNameRE.MatchString(name) }

// MarkedTool returns the tool whose mark owns command, or "" when the command
// is not a gig-installed entry at all.
func MarkedTool(command string) string {
	m := markRE.FindStringSubmatch(command)
	if m == nil {
		return ""
	}
	return m[1]
}

// placeholderRE matches one {…} token in an argv element.
var placeholderRE = regexp.MustCompile(`\{[^{}]*\}`)

// The placeholders the caller's argv may carry.
const (
	phCLI            = "{cli}"
	phMoment         = "{moment}"
	phChatField      = "{chat_field}"
	phMidTurnSources = "{mid_turn_sources}"
	phIdleField      = "{idle_field}"
)

var knownPlaceholders = map[string]bool{
	phCLI: true, phMoment: true, phChatField: true, phMidTurnSources: true, phIdleField: true,
}

// MaxConfigSize bounds a config file gig reads; a larger file is refused rather
// than held in memory.
const MaxConfigSize = 4 << 20

// ValidateArgv checks the caller's argv before anything is read or written: it
// must be a non-empty command, carry no unknown placeholder, and contain no
// control character (which would break the TOML basic string or JS literal).
func ValidateArgv(argv []string) error {
	if len(argv) == 0 || argv[0] == "" {
		return usagef("a command is required after --")
	}
	for _, a := range argv {
		for _, p := range placeholderRE.FindAllString(a, -1) {
			if !knownPlaceholders[p] {
				return usagef("unknown placeholder %s (allowed: {cli}, {moment}, {chat_field}, {mid_turn_sources}, {idle_field})", p)
			}
		}
		for _, r := range a {
			if r < 0x20 || r == 0x7f {
				return usagef("the command %q contains a control character, which cannot be embedded in a hook", a)
			}
		}
	}
	return nil
}

// substitute replaces the placeholders in one moment's argv. A placeholder whose
// value the CLI does not have becomes the empty string; an element that was
// exactly that placeholder becomes "", not dropped.
func substitute(argv []string, def *clis.Definition, moment string) []string {
	values := map[string]string{
		phCLI:            def.Name,
		phMoment:         moment,
		phChatField:      "",
		phMidTurnSources: "",
		phIdleField:      "",
	}
	if p := def.Events.Payload; p != nil {
		values[phChatField] = p.ChatField
		values[phMidTurnSources] = strings.Join(p.MidTurnSources, ",")
		values[phIdleField] = p.IdleField
	}
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = placeholderRE.ReplaceAllStringFunc(a, func(p string) string { return values[p] })
	}
	return out
}

// shQuote renders s as one POSIX single-quoted word. The only character that
// cannot appear literally inside single quotes is the single quote itself, which
// is closed, emitted escaped and reopened.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// BuildCommand renders the installed command for one moment's argv, with the
// tool's mark as $0. The runner discards stdout and stderr and always exits 0;
// a definition with a reply (agy) prints it instead of `exit 0` so the CLI's
// hook contract sees a no-decision result.
func BuildCommand(argv []string, tool, reply string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shQuote(a)
	}
	tail := "exit 0"
	if reply != "" {
		tail = `printf "%s\n" ` + shQuote(reply)
	}
	body := strings.Join(quoted, " ") + " >/dev/null 2>&1; " + tail
	return "/bin/sh -c " + shQuote(body) + " gig-events:" + tool
}

// BuildEntries renders every desired entry for def from the caller's argv, in
// vocabulary order then definition order. The argv must already be validated.
func BuildEntries(def *clis.Definition, tool string, argv []string) []Entry {
	if def.Events == nil {
		return nil
	}
	var out []Entry
	for _, moment := range def.SortedMoments() {
		sub := substitute(argv, def, moment)
		for _, h := range def.Events.Moments[moment] {
			out = append(out, Entry{
				Moment:  moment,
				Event:   h.Event,
				Matcher: h.Matcher,
				Command: BuildCommand(sub, tool, def.Events.Reply),
			})
		}
	}
	return out
}

// usageError is an argument or environment error: exit 2.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{fmt.Sprintf(format, args...)}
}

// IsUsage reports whether err is a usage error (exit 2 rather than exit 1).
func IsUsage(err error) bool {
	var u *usageError
	return errors.As(err, &u)
}
