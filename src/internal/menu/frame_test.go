package menu

import (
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
	argv := []string{"codex", "--force", "two' words", strings.Repeat("x", 70), "last-token"}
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
