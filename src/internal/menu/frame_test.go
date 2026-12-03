package menu

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestHereFrame(t *testing.T) {
	s := New("two words", fixtureRows(), []string{"claude", "codex"})
	want := []string{
		" gig · two words",
		"",
		"   [here]  claude•   codex",
		"",
		"   ROLE      CLI      MODEL   EFFORT",
		" > session   claude   opus    high",
		"   quick     kimi     -       -",
		"",
		" preset   claude   hook test (workspace)",
		" typed    gig session",
		" runs     claude --permission-mode bypassPermissions -n 'two words'",
		"",
		"",
		" ↑↓ role   ←→ preset   m model   e effort   x reset   enter start   q quit",
		"",
	}
	got := s.Frame(80, false, nil)
	if !slices.Equal(got, want) {
		t.Fatalf("frame:\n%q\nwant:\n%q", got, want)
	}

	rows := fixtureRows()
	rows[1].Preset = "codex"
	s = New("two words", rows, []string{"claude", "codex"})
	if strings.Contains(strings.Join(s.Frame(80, false, nil), "\n"), "•") {
		t.Fatal("mixed roster has a common-preset dot")
	}
}

func TestPresetFrameMarksAndEscapes(t *testing.T) {
	rows := fixtureRows()
	rows[0].Role, rows[0].ExplicitStart = "who", true
	tabs := []string{"claude", strings.Repeat("a", 58), strings.Repeat("b", 58), "codex", strings.Repeat("z", 58)}
	s := New("directory\x1b[H\n", rows, tabs)
	for range 4 {
		s.Handle(KeyRight)
	}
	preset := fixtureRows()
	preset[0].Role, preset[0].ExplicitStart = "who", true
	preset[0].CLI = "codex"
	s.SetTab("codex", preset, "")
	frame := s.Frame(80, true, nil)
	mustContain(t, frame, "< ", "[codex]", " >", "\x1b[", "--preset, this launch only", "gig start who -p codex")
	if !strings.Contains(frame[5], "\x1b[") || !strings.Contains(frame[5], "codex") {
		t.Errorf("changed CLI is not colored: %q", frame[5])
	}
	s.Handle('e')
	s.Handle('m')
	answer := fixtureModels()
	answer.Models[0].ID = "two' words"
	s.SetModels(answer)
	s.Handle(KeyUp)
	s.Handle(KeyEnter)
	argv := []string{"codex", "--force", "two' words", strings.Repeat("x", 120), "last-token"}
	colored := s.Frame(80, true, argv)
	mustContain(t, colored, "\x1b[32mcodex\x1b[0m", "\x1b[33mtwo' words*\x1b[0m", "\x1b[33mmax*\x1b[0m")
	plain := s.Frame(80, false, argv)
	mustContain(t, plain, `directory\x1b[H\n`, "max*", "gig start who -p codex -m 'two'\\'' words' -e max", "runs     codex --force", "…")
	if strings.Contains(strings.Join(plain, "\n"), "\x1b") {
		t.Fatal("plain frame contains a terminal escape")
	}
	s.Handle('x')
	if sel := pick(t, s); sel.Model != "" || sel.Effort != "" {
		t.Fatalf("reset left overrides: %+v", sel)
	}
}

func TestTypedCommandQuotesControlCharacters(t *testing.T) {
	s := New("test", fixtureRows(), nil)
	s.Handle('m')
	s.SetModels(ModelList{Models: []Model{{ID: "one\ttwo\n"}}})
	s.Handle(KeyEnter)
	frame := s.Frame(80, false, nil)
	mustContain(t, frame, `typed    gig session -m $'one\011two\012'`)
	for _, line := range frame {
		if strings.ContainsAny(line, "\t\n") {
			t.Fatalf("frame line contains a control character: %q", line)
		}
	}
}

func TestRunsPreviewRoundTripsControlCharacters(t *testing.T) {
	rows := fixtureRows()
	flag := "--label=one\ttwo"
	rows[0].Command.Start = []string{"agent", flag}
	frame := New("test", rows, nil).Frame(80, false, nil)
	for _, line := range frame {
		command, ok := strings.CutPrefix(line, " runs     ")
		if !ok {
			continue
		}
		shell := exec.Command("/bin/bash", "-c", "set -- "+command+"\nprintf '%s' \"$2\"")
		got, err := shell.CombinedOutput()
		if err != nil || string(got) != flag {
			t.Fatalf("preview %q decodes to %q (%v), want %q", command, got, err, flag)
		}
		return
	}
	t.Fatal("no runs preview")
}

func TestRunsPreviewCarriesLongExecutableToSecondLine(t *testing.T) {
	path := "/" + strings.Repeat("directory/", 8) + "agent"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"fits", []string{path, "--small"}, path + " --small"},
		{"overflows", []string{path, strings.Repeat("x", 60)}, path + " " + strings.Repeat("x", 50) + "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, second := commandLines(tc.args, 69)
			if got := first + second; got != tc.want {
				t.Fatalf("preview %q + %q = %q, want %q", first, second, got, tc.want)
			}
		})
	}
}

func TestTypedCommandWrapsWithoutChangingArguments(t *testing.T) {
	rows := fixtureRows()
	rows[0].Role = strings.Repeat("r", 60)
	model := strings.Repeat("first 'segment'\t", 10) + "last"
	s := New("test", rows, nil)
	s.Handle('m')
	s.SetModels(ModelList{Models: []Model{{ID: model}}})
	s.Handle(KeyEnter)

	frame := strings.Join(s.Frame(80, false, nil), "\n")
	_, typed, _ := strings.Cut(frame, " typed    ")
	command, _, _ := strings.Cut(typed, "\n runs     ")
	for _, line := range strings.Split(command, "\n") {
		if len(line) >= 80 {
			t.Errorf("typed command contains an overlong terminal line: %q", line)
		}
	}
	shell := exec.Command("/bin/bash", "-c", "set -- "+command+"\nprintf '%s\\0' \"$@\"")
	got, err := shell.CombinedOutput()
	want := strings.Join([]string{"gig", rows[0].Role, "-m", model, ""}, "\x00")
	if err != nil || string(got) != want {
		t.Fatalf("preview %q decodes to %q (%v), want %q", command, got, err, want)
	}
}
