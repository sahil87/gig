package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/proc"
)

// CheckVersionPrefix names one installed CLI's version row, e.g. version:claude.
const CheckVersionPrefix = "version:"

// versionBudget bounds each version probe, as the toolkit's version standard
// bounds shll's own probe. The probes run concurrently, so doctor's total wait
// stays about this long. versionWaitDelay bounds draining the output pipes once
// the command itself has exited, so a helper it left behind cannot hold doctor.
const (
	versionBudget    = 2 * time.Second
	versionWaitDelay = 100 * time.Millisecond
	versionMaxOutput = 64 << 10 // bytes kept from each stream; more is discarded
)

var versionTokenRE = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// captureVersionChecks probes each installed definition that carries
// `verified`, concurrently, and returns the rows in definition order. It runs
// with the other path checks, before any roster hook.
func captureVersionChecks(defs []*clis.Definition, defaults map[string]definitionStart, execs map[executable]executableCheck) []Check {
	checks := make([]Check, len(defs))
	var wg sync.WaitGroup
	for i, def := range defs {
		start, ok := defaults[def.Name]
		if def.Verified == "" || !ok || start.err != nil {
			continue
		}
		if installed := execs[executable{def.Name, start.binary}]; installed.err != nil {
			continue
		}
		wg.Add(1)
		go func(i int, def *clis.Definition, binary string) {
			defer wg.Done()
			checks[i] = versionCheck(def, binary)
		}(i, def, start.binary)
	}
	wg.Wait()
	rows := make([]Check, 0, len(defs))
	for _, c := range checks {
		if c.Name != "" {
			rows = append(rows, c)
		}
	}
	return rows
}

func versionCheck(def *clis.Definition, startBinary string) Check {
	name := CheckVersionPrefix + def.Name
	argv := []string{startBinary, "--version"}
	if def.Process != nil {
		argv = def.Process.Version
	}
	installed, reason := probeVersion(argv)
	if reason != "" {
		return Check{name, Warn, fmt.Sprintf("could not read a version from %q: %s", strings.Join(argv, " "), reason)}
	}
	if compareVersions(installed, def.Verified) > 0 {
		return Check{name, Warn, fmt.Sprintf("%s, newer than the verified %s", installed, def.Verified)}
	}
	return Check{name, OK, fmt.Sprintf("%s (verified %s)", installed, def.Verified)}
}

// probeVersion runs argv directly, with no shell and stdin /dev/null, in its
// own process group under the version budget. It returns the first version
// token of the first non-empty stdout line (falling back to stderr), or a
// reason the version could not be read.
func probeVersion(argv []string) (version, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), versionBudget)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	proc.Isolate(cmd)
	cmd.WaitDelay = versionWaitDelay
	var stdout, stderr capped
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Sprintf("timed out after %s", versionBudget)
	}
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		// The command itself exited; ErrWaitDelay means a helper kept a pipe
		// open and the bounded wait gave up on it.
	default:
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Sprintf("exited with status %d", proc.ExitStatus(exit.ProcessState))
		}
		return "", err.Error()
	}
	if token, complete := firstVersionToken(stdout.String(), stdout.truncated); !complete {
		return "", versionCapReason()
	} else if token != "" {
		return token, ""
	}
	if token, complete := firstVersionToken(stderr.String(), stderr.truncated); !complete {
		return "", versionCapReason()
	} else if token != "" {
		return token, ""
	}
	return "", "no version in the output"
}

// versionCapReason explains that the output cap stopped a reliable read.
func versionCapReason() string {
	return fmt.Sprintf("output exceeded %d KiB before a complete version line", versionMaxOutput>>10)
}

// capped keeps at most versionMaxOutput bytes while accepting every write, so
// a chatty version command cannot grow gig's memory. It records whether any
// bytes were dropped.
type capped struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := versionMaxOutput - c.buf.Len()
	if len(p) > room {
		c.buf.Write(p[:max(room, 0)])
		c.truncated = true
	} else {
		c.buf.Write(p)
	}
	return len(p), nil
}

func (c *capped) String() string { return c.buf.String() }

// firstVersionToken returns the first version token on the first non-empty
// line, and whether that line was read whole. When truncated is set the final
// line may be a prefix of the real one; a token there is trusted only when a
// following non-version character proves it ended. An incomplete line yields
// no token and false, so the caller reports the cap instead of comparing a
// partial number.
func firstVersionToken(text string, truncated bool) (token string, complete bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lineComplete := !(truncated && i == len(lines)-1)
		loc := versionTokenRE.FindStringIndex(line)
		if loc == nil {
			return "", lineComplete
		}
		if lineComplete {
			return line[loc[0]:loc[1]], true
		}
		// On a possibly cut final line, a following '.' could still be a
		// truncated segment; any other character proves the token ended.
		if loc[1] < len(line) && line[loc[1]] != '.' {
			return line[loc[0]:loc[1]], true
		}
		return "", false
	}
	return "", true
}

// compareVersions compares dotted versions numerically per segment, missing
// segments counting as 0. Segments are compared as decimal strings, so a part
// wider than a machine integer cannot saturate to a false equality.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(as), len(bs)); i++ {
		if c := compareDecimal(segment(as, i), segment(bs, i)); c != 0 {
			return c
		}
	}
	return 0
}

// segment returns a canonical decimal: leading zeros removed, "" as "0".
func segment(parts []string, i int) string {
	if i >= len(parts) {
		return "0"
	}
	s := strings.TrimLeft(parts[i], "0")
	if s == "" {
		return "0"
	}
	return s
}

func compareDecimal(a, b string) int {
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return strings.Compare(a, b)
}
