package launch

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/resolve"
)

func TestEnv_AddsReferencedValuesAndOverrides(t *testing.T) {
	base := []string{"PATH=/bin", "AGENT_KEY=old", "SOURCE_KEY=s3cret", "HOME=/h"}
	got, err := Env("fake", base, map[string]string{"AGENT_KEY": "$SOURCE_KEY", "NEW_NAME": "$HOME"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PATH=/bin", "SOURCE_KEY=s3cret", "HOME=/h", "AGENT_KEY=s3cret", "NEW_NAME=/h"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env =\n  %q\nwant\n  %q", got, want)
	}
}

func TestEnv_AddsNothingElse(t *testing.T) {
	base := []string{"A=1", "B=2"}
	got, err := Env("fake", base, nil)
	if err != nil || !reflect.DeepEqual(got, base) {
		t.Errorf("Env with no refs = %q, %v; want the base unchanged", got, err)
	}
	got, err = Env("fake", base, map[string]string{})
	if err != nil || !reflect.DeepEqual(got, base) {
		t.Errorf("Env with empty refs = %q, %v", got, err)
	}
}

func TestEnv_DoesNotMutateBase(t *testing.T) {
	base := []string{"K=old", "S=v"}
	if _, err := Env("fake", base, map[string]string{"K": "$S"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(base, []string{"K=old", "S=v"}) {
		t.Errorf("base was changed: %q", base)
	}
}

func TestEnv_DuplicateInBaseIsReplacedOnce(t *testing.T) {
	got, err := Env("fake", []string{"K=1", "S=v", "K=2"}, map[string]string{"K": "$S"})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range got {
		if strings.HasPrefix(e, "K=") {
			n++
			if e != "K=v" {
				t.Errorf("K = %q, want K=v", e)
			}
		}
	}
	if n != 1 {
		t.Errorf("env has %d K entries: %q", n, got)
	}
}

func TestEnv_ValueWithEqualsSign(t *testing.T) {
	got, err := Env("fake", []string{"S=a=b=c"}, map[string]string{"K": "$S"})
	if err != nil || got[len(got)-1] != "K=a=b=c" {
		t.Errorf("env = %q, %v", got, err)
	}
}

func TestEnv_MissingOrEmptyNamesBothAndNoValue(t *testing.T) {
	for name, base := range map[string][]string{
		"unset": {"K=stale-value"},
		"empty": {"K=stale-value", "S="},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Env("fake-env", base, map[string]string{"K": "$S"})
			if err == nil {
				t.Fatal("want an error")
			}
			want := `CLI "fake-env" needs $S (for K), which is not set`
			if err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if strings.Contains(err.Error(), "stale-value") {
				t.Error("error prints a value")
			}
		})
	}
}

func TestEnv_FirstMissingInSortedNameOrder(t *testing.T) {
	_, err := Env("c", []string{"SET=x"}, map[string]string{"Z": "$Z_SRC", "A": "$A_SRC", "M": "$SET"})
	want := `CLI "c" needs $A_SRC (for A), which is not set`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestEnv_LastDuplicateOfSourceWins(t *testing.T) {
	got, err := Env("c", []string{"S=first", "S=last"}, map[string]string{"K": "$S"})
	if err != nil || got[len(got)-1] != "K=last" {
		t.Errorf("env = %q, %v; want K=last (as a child would see S)", got, err)
	}
}

func TestEnv_AppliesToggleLiteralsAndOverrides(t *testing.T) {
	base := []string{"PATH=/bin", "PI_CLIPBOARD_OSC52=0", "SOURCE_KEY=s3cret"}
	refs := map[string]string{
		"AGENT_KEY":          "$SOURCE_KEY",
		"FLAG_FALSE":         "false",
		"FLAG_TRUE":          "true",
		"FLAG_ZERO":          "0",
		"PI_CLIPBOARD_OSC52": "1",
	}
	got, err := Env("pi", base, refs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"PATH=/bin",
		"SOURCE_KEY=s3cret",
		"AGENT_KEY=s3cret",
		"FLAG_FALSE=false",
		"FLAG_TRUE=true",
		"FLAG_ZERO=0",
		"PI_CLIPBOARD_OSC52=1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env =\n  %q\nwant\n  %q", got, want)
	}
}

func TestRunArgv_PromptModes(t *testing.T) {
	run := []string{"agent", "--r"}
	extra := []string{"--x", "y z"}
	cases := []struct {
		mode string
		want []string
	}{
		{clis.PromptStdin, []string{"agent", "--r", "--x", "y z"}},
		{clis.PromptArgument, []string{"agent", "--r", "--x", "y z", "the prompt"}},
		{"flag:-p", []string{"agent", "--r", "--x", "y z", "-p", "the prompt"}},
		{"flag:--prompt", []string{"agent", "--r", "--x", "y z", "--prompt", "the prompt"}},
	}
	for _, c := range cases {
		got := RunArgv(run, extra, c.mode, "the prompt")
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: argv = %q, want %q", c.mode, got, c.want)
		}
	}
	if !reflect.DeepEqual(run, []string{"agent", "--r"}) || !reflect.DeepEqual(extra, []string{"--x", "y z"}) {
		t.Error("RunArgv changed its inputs")
	}
}

func TestRunArgv_EmptyPromptIsOneEmptyArgument(t *testing.T) {
	if got := RunArgv([]string{"a"}, nil, clis.PromptArgument, ""); !reflect.DeepEqual(got, []string{"a", ""}) {
		t.Errorf("argument: %q", got)
	}
	if got := RunArgv([]string{"a"}, nil, "flag:-p", ""); !reflect.DeepEqual(got, []string{"a", "-p", ""}) {
		t.Errorf("flag: %q", got)
	}
}

func TestReadsPrompt(t *testing.T) {
	for mode, want := range map[string]bool{
		clis.PromptStdin: false, clis.PromptArgument: true, "flag:-p": true, "flag:--prompt": true,
	} {
		if got := ReadsPrompt(mode); got != want {
			t.Errorf("ReadsPrompt(%q) = %v, want %v", mode, got, want)
		}
	}
}

func TestTrimPromptNewlines(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "",
		"\n":                "",
		"\r\n":              "",
		"\n\r\n\n":          "",
		"do it":             "do it",
		"do it\n":           "do it",
		"do it\n\n\n":       "do it",
		"do it\r\n":         "do it",
		"do it\r\n\r\n":     "do it",
		"a\nb\n":            "a\nb",
		"a\n\nb":            "a\n\nb",
		"trailing space \n": "trailing space ",
		"lone cr\r":         "lone cr\r",
		"  lead\n":          "  lead",
	} {
		if got := TrimPromptNewlines(in); got != want {
			t.Errorf("TrimPromptNewlines(%q) = %q, want %q", in, got, want)
		}
	}
}

// onlyOnPath puts one executable named bin in a fresh directory that is the
// whole PATH, and returns its path.
func onlyOnPath(t *testing.T, bin string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, bin)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return path
}

func TestFind_ResolvesOnPath(t *testing.T) {
	want := onlyOnPath(t, "agentx")
	got, err := Find("fake", []string{"agentx", "--s"})
	if err != nil || got != want {
		t.Errorf("Find = %q, %v; want %q", got, err, want)
	}
}

func TestFind_AbsolutePathInDefinition(t *testing.T) {
	want := onlyOnPath(t, "agentx")
	t.Setenv("PATH", t.TempDir()) // not on PATH at all
	got, err := Find("fake", []string{want})
	if err != nil || got != want {
		t.Errorf("Find = %q, %v; want %q", got, err, want)
	}
}

func TestFind_MissingNamesCLIBinaryAndDefinition(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Find("ghost", []string{"no-such-bin", "--s"})
	want := `CLI "ghost" runs "no-such-bin", which is not on PATH; install it, or point ~/.config/gig/clis/ghost.yaml at it`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestFind_EmptyArgv(t *testing.T) {
	if _, err := Find("fake", nil); err == nil {
		t.Error("want an error for an empty argv")
	}
}

// decision builds a resolved decision for a fake CLI.
func decision(prompt string, env map[string]string) resolve.Decision {
	return resolve.Decision{
		CLI: "fake",
		Command: resolve.Command{
			Start:  []string{"agentx", "--start"},
			Run:    []string{"agentx", "--run"},
			Prompt: prompt,
		},
		Env: env,
	}
}

func TestPrepare_StartAppendsExtraArgs(t *testing.T) {
	path := onlyOnPath(t, "agentx")
	l, err := Prepare(decision(clis.PromptStdin, nil), Start, []string{"--foo", "a b"}, []string{"K=v"})
	if err != nil {
		t.Fatal(err)
	}
	if l.Path != path || !reflect.DeepEqual(l.Argv, []string{"agentx", "--start", "--foo", "a b"}) ||
		!reflect.DeepEqual(l.Env, []string{"K=v"}) {
		t.Errorf("launch = %+v", l)
	}
}

func TestPrepare_RunUsesRunCommand(t *testing.T) {
	onlyOnPath(t, "agentx")
	l, err := Prepare(decision("flag:-p", nil), Run, []string{"--x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.Argv, []string{"agentx", "--run", "--x"}) {
		t.Errorf("argv = %q (the prompt is added when it is read)", l.Argv)
	}
	if !l.readsPrompt {
		t.Error("a flag: definition must read the prompt into the arguments")
	}
}

func TestPrepare_RunWithoutRunCommand(t *testing.T) {
	onlyOnPath(t, "agentx")
	d := decision(clis.PromptStdin, nil)
	d.Command.Run = nil
	_, err := Prepare(d, Run, nil, nil)
	want := `CLI "fake" cannot run headless (its definition has no run command)`
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
	if _, err := Prepare(d, Start, nil, nil); err != nil {
		t.Errorf("start on the same definition: %v", err)
	}
}

func TestPrepare_EnvAppliedAndChecked(t *testing.T) {
	onlyOnPath(t, "agentx")
	d := decision(clis.PromptStdin, map[string]string{"AGENT_KEY": "$SOURCE_KEY"})
	l, err := Prepare(d, Start, nil, []string{"SOURCE_KEY=s3cret"})
	if err != nil || !reflect.DeepEqual(l.Env, []string{"SOURCE_KEY=s3cret", "AGENT_KEY=s3cret"}) {
		t.Errorf("launch = %+v, %v", l, err)
	}
	_, err = Prepare(d, Start, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "$SOURCE_KEY") || !strings.Contains(err.Error(), "AGENT_KEY") {
		t.Errorf("error = %v, want it to name both variables", err)
	}
}

func TestPrepare_MissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Prepare(decision(clis.PromptStdin, nil), Start, nil, nil)
	if err == nil || !strings.Contains(err.Error(), `"agentx", which is not on PATH`) {
		t.Errorf("error = %v", err)
	}
}
