package menu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/render"
	"github.com/sahil87/gig/internal/resolve"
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
		if len(line) > 80 {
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

func TestCommandPreviewsQuoteShellExpansionCharacters(t *testing.T) {
	for _, tc := range []struct {
		name string
		arg  string
	}{
		{"leading equals", "=sh"},
		{"leading tilde", "~"},
		{"leading hash", "#model"},
		{"glob star", "*"},
		{"glob question", "?"},
		{"glob class", "[ab]"},
		{"brace list", "{a,b}"},
		{"brace range", "{1..2}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New("test", fixtureRows(), nil)
			s.Handle('m')
			s.SetModels(ModelList{Models: []Model{{ID: tc.arg}}})
			s.Handle(KeyEnter)
			frame := strings.Join(s.Frame(80, false, []string{"agent", "-m", tc.arg}), "\n")
			for _, label := range []string{" typed    ", " runs     "} {
				_, start, ok := strings.Cut(frame, label)
				if !ok {
					t.Fatalf("missing preview %q", label)
				}
				command, _, _ := strings.Cut(start, "\n")
				if !strings.HasSuffix(command, " '"+tc.arg+"'") {
					t.Errorf("preview %q does not quote %q", command, tc.arg)
				}
				for _, shell := range []string{"bash", "zsh"} {
					t.Run(strings.TrimSpace(label)+"/"+shell, func(t *testing.T) {
						bin, err := exec.LookPath(shell)
						if err != nil {
							t.Skipf("%s unavailable", shell)
						}
						flags := []string{"--noprofile", "--norc", "-c"}
						if shell == "zsh" {
							flags = []string{"-fc"}
						}
						script := "set -- " + command + "\nfor arg do last=$arg; done\nprintf '%s' \"$last\""
						cmd := exec.Command(bin, append(flags, script)...)
						cmd.Dir = t.TempDir()
						cmd.Env = append(os.Environ(), "BASH_ENV=")
						for _, name := range []string{"a", "b"} {
							if err := os.WriteFile(filepath.Join(cmd.Dir, name), nil, 0o600); err != nil {
								t.Fatal(err)
							}
						}
						got, err := cmd.CombinedOutput()
						if err != nil || string(got) != tc.arg {
							t.Errorf("preview %q produced %q (%v), want %q", command, got, err, tc.arg)
						}
					})
				}
			}
		})
	}
}

func TestFrameUsesTheWindowWidth(t *testing.T) {
	rows := fixtureRows()
	rows[0].Command.Start = []string{"agent", "--label", strings.Repeat("long argument ", 20)}
	s := New(strings.Repeat("directory", 24), rows, nil)
	for _, width := range []int{80, 100, 180} {
		widest := 0
		for _, line := range s.Frame(width, false, nil) {
			widest = max(widest, render.DisplayWidth(line))
		}
		if widest > width {
			t.Errorf("at %d columns, the widest line is %d columns", width, widest)
		}
		if widest < width-1 {
			t.Errorf("at %d columns, the widest line is only %d columns: the frame is capped", width, widest)
		}
	}
	s.Handle('m')
	s.SetModels(ModelList{Models: []Model{{ID: strings.Repeat("id", 32), Label: strings.Repeat("label", 32)}}})
	for _, line := range s.Frame(180, false, nil) {
		if cells := render.DisplayWidth(line); cells > 180 {
			t.Errorf("model picker painted a line %d columns wide: %q", cells, line)
		}
	}
}

func TestModelHeaderKeepsCLICountAndSourceForLongRole(t *testing.T) {
	for _, tc := range []struct {
		name, role, cli string
	}{
		{"long role", strings.Repeat("r", 64), "claude"},
		{"long role and CLI", strings.Repeat("r", 64), strings.Repeat("c", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := fixtureRows()
			rows[0].Role, rows[0].CLI = tc.role, tc.cli
			s := New("test", rows, nil)
			s.Handle('m')
			s.SetModels(fixtureModels())
			header := s.Frame(80, false, nil)[0]
			if cells := render.DisplayWidth(header); cells > 80 {
				t.Errorf("header is %d columns wide: %q", cells, header)
			}
			if !strings.HasSuffix(header, "   12 models, from the 24-hour cache") {
				t.Errorf("header lost the count or source: %q", header)
			}
			cli := strings.TrimSuffix(strings.SplitN(header, " on ", 2)[1], "   12 models, from the 24-hour cache")
			if cli != tc.cli && (!strings.HasSuffix(cli, "…") || len(cli) < len("claude")) {
				t.Errorf("header CLI = %q, want %q or a clipped form of it", cli, tc.cli)
			}
			if !strings.Contains(header, " model for rrr") || !strings.Contains(header, "… on ") {
				t.Errorf("header does not clip the role: %q", header)
			}
		})
	}
}

func TestWideSymbolsAlignInTheTable(t *testing.T) {
	rows := fixtureRows()
	rows[0].Model = "cup\u2615" // three cells and one wide symbol: five cells
	rows[1].Model = "abcde"
	frame := New("test", rows, nil).Frame(80, false, nil)
	if want := " > session   claude   cup\u2615   high"; frame[5] != want {
		t.Errorf("session row = %q, want %q", frame[5], want)
	}
	if want := "   quick     kimi     abcde   -"; frame[6] != want {
		t.Errorf("quick row = %q, want %q", frame[6], want)
	}
}

func TestMinimumWindow(t *testing.T) {
	for _, tc := range []struct{ width, roles, height int }{
		{80, 5, 18}, // the legend fits on one line
		{74, 5, 18},
		{73, 5, 19}, // the legend wraps
		{60, 5, 19},
		{60, 2, 16},
	} {
		if got := MinHeight(tc.width, tc.roles); got != tc.height {
			t.Errorf("MinHeight(%d, %d) = %d, want %d", tc.width, tc.roles, got, tc.height)
		}
	}
	if MinWidth != 60 {
		t.Errorf("MinWidth = %d, want 60", MinWidth)
	}
}

func TestLegendWrapsInNarrowWindows(t *testing.T) {
	keys := []string{"↑↓ role", "←→ preset", "m model", "e effort", "x reset", "enter start", "q quit"}
	s := New("test", fixtureRows(), nil)
	for _, width := range []int{60, 73, 74, 80} {
		frame := s.Frame(width, false, nil)
		if len(frame) != MinHeight(width, 2) {
			t.Errorf("at %d columns the frame has %d lines, want %d", width, len(frame), MinHeight(width, 2))
		}
		for _, line := range frame {
			if cells := render.DisplayWidth(line); cells > width {
				t.Errorf("at %d columns, a line is %d columns: %q", width, cells, line)
			}
		}
		mustContain(t, frame, keys...)
	}
	frame := s.Frame(60, false, nil)
	if i := slices.IndexFunc(frame, func(l string) bool { return strings.Contains(l, "↑↓ role") }); i < 0 || !strings.Contains(frame[i+1], "q quit") {
		t.Errorf("the legend does not continue on the next line:\n%s", strings.Join(frame, "\n"))
	}

	s.Handle('m')
	s.SetModels(fixtureModels())
	for _, width := range []int{60} {
		frame := s.Frame(width, false, nil)
		for _, line := range frame {
			if cells := render.DisplayWidth(line); cells > width {
				t.Errorf("model list at %d columns: a line is %d columns: %q", width, cells, line)
			}
		}
		mustContain(t, frame, "↑↓ pick", "type to filter", "enter choose", "esc back")
	}
}

func TestLongCommonPresetKeepsItsDot(t *testing.T) {
	preset := strings.Repeat("p", 64)
	rows := fixtureRows()
	for i := range rows {
		rows[i].Preset = preset
	}
	s := New("test", rows, []string{preset})
	s.Handle(KeyRight)
	s.SetTab(preset, rows, "")
	for _, width := range []int{60, 80} {
		strip := s.Frame(width, false, nil)[2]
		if !strings.HasSuffix(strip, "•]") {
			t.Errorf("at %d columns the selected tab lost its dot: %q", width, strip)
		}
		if width == 60 && !strings.Contains(strip, "…•]") {
			t.Errorf("at 60 columns the long preset is not clipped: %q", strip)
		}
		if cells := render.DisplayWidth(strip); cells > width {
			t.Errorf("at %d columns the tab strip is %d columns: %q", width, cells, strip)
		}
	}
}

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

// longNames are the longest valid names, and a model id longer still.
var longNames = struct{ role, preset, cli, hook, model string }{
	strings.Repeat("r", 64), strings.Repeat("p", 64), strings.Repeat("c", 64), strings.Repeat("h", 64),
	"vendor/" + strings.Repeat("m", 100),
}

func longRows(origin resolve.Origin) []Row {
	n := longNames
	return []Row{
		{Decision: resolve.Decision{
			Role: n.role, Preset: n.preset, CLI: n.cli, Model: n.model, Effort: "high",
			Can:     clis.Can{Effort: []string{"low", "high"}},
			Command: resolve.Command{Start: []string{n.cli, "--model", n.model, "--effort", "high"}},
			Origin:  origin,
		}},
		{Decision: resolve.Decision{Role: "quick", Preset: n.preset, CLI: n.cli, Origin: origin,
			Command: resolve.Command{Start: []string{n.cli}}}},
	}
}

// TestRequiredFieldsSurviveLongNamesAtTheMinimumWidth renders every frame at
// 60 columns with the longest names and checks that each line keeps the
// fields it exists to show.
func TestRequiredFieldsSurviveLongNamesAtTheMinimumWidth(t *testing.T) {
	n := longNames
	origins := []struct {
		origin resolve.Origin
		source string // the start of the preset line's source on the here tab
	}{
		{resolve.Origin{Preset: resolve.OriginHook, PresetHook: n.hook, PresetDetail: strings.Repeat("d", 64)}, "hook hhh"},
		{resolve.Origin{Preset: resolve.OriginConfig}, "config"},
		{resolve.Origin{Preset: resolve.OriginRepo, PresetPath: "/" + strings.Repeat("dir/", 30) + "gig.yaml"}, "repo /dir"},
		{resolve.Origin{Preset: resolve.OriginBuiltin}, "built-in"},
	}
	for _, o := range origins {
		for _, onPresetTab := range []bool{false, true} {
			for _, color := range []bool{false, true} {
				name := fmt.Sprintf("%s/preset tab %v/color %v", o.source, onPresetTab, color)
				t.Run(name, func(t *testing.T) {
					s := New(strings.Repeat("w", 64), longRows(o.origin), []string{n.preset})
					source := o.source
					if onPresetTab {
						s.Handle(KeyRight)
						s.SetTab(n.preset, longRows(resolve.Origin{Preset: resolve.OriginFlag}), "")
						source = "--preset, this launch only"
					}
					frame := plainFrame(t, s, color)
					wantLine(t, frame, 0, " gig · www")
					if onPresetTab {
						wantLine(t, frame, 2, "…•]")
					} else {
						wantLine(t, frame, 2, "[here]")
					}
					wantLine(t, frame, 4, "ROLE", "CLI", "MODEL", "EFFORT")
					wantLine(t, frame, 5, "> rrr", "ccc", "vendor/", "high")
					wantLine(t, frame, 6, "quick", "ccc", "-")
					wantLine(t, frame, 8, " preset   ppp", source)
					// The typed command wraps with continuations but keeps every argument.
					wantLine(t, frame, 9, " typed    gig")
					typed := ""
					for _, line := range frame[9:] {
						if strings.HasPrefix(line, " runs") {
							break
						}
						typed += strings.TrimSuffix(line, "\\")
					}
					if !strings.Contains(typed, "gig "+n.role) || onPresetTab && !strings.Contains(typed, "-p "+n.preset) {
						t.Errorf("typed command lost an argument: %q", typed)
					}
					wantPrefixLine(t, frame, " runs     ccc")
					for _, k := range []string{"↑↓ role", "←→ preset", "m model", "e effort", "x reset", "enter start", "q quit"} {
						wantPrefixLine(t, frame, "", k)
					}

					s.Handle(KeyDown)
					s.Handle('e') // the second row's CLI takes no effort level
					wantPrefixLine(t, plainFrame(t, s, color), "", "takes no effort level")

					s.Handle(KeyUp)
					s.Handle('m')
					s.SetModels(ModelList{Source: "the 24-hour cache", Models: []Model{
						{ID: n.model, Label: strings.Repeat("Label ", 10), Default: true},
						{ID: "vendor/" + strings.Repeat("o", 100), Label: "Other"},
					}})
					models := plainFrame(t, s, color)
					wantLine(t, models, 0, " model for rrr", " on ccc", "2 models, from the 24-hour cache")
					wantLine(t, models, 3, "> vendor/", "current", "the CLI's default")
					wantLine(t, models, 4, "vendor/")
				})
			}
		}
	}
}

// plainFrame renders at 60 columns, checks every line fits, and returns the
// lines without styles.
func plainFrame(t *testing.T, s *State, color bool) []string {
	t.Helper()
	frame := s.Frame(MinWidth, color, nil)
	for i, line := range frame {
		frame[i] = sgr.ReplaceAllString(line, "")
		if strings.Contains(frame[i], "\x1b") {
			t.Errorf("line %d holds a raw escape: %q", i, line)
		}
		if cells := render.DisplayWidth(frame[i]); cells > MinWidth {
			t.Errorf("line %d is %d columns: %q", i, cells, frame[i])
		}
	}
	return frame
}

func wantLine(t *testing.T, frame []string, i int, want ...string) {
	t.Helper()
	for _, w := range want {
		if i >= len(frame) || !strings.Contains(frame[i], w) {
			t.Errorf("line %d lacks %q:\n%s", i, w, strings.Join(frame, "\n"))
		}
	}
}

// wantPrefixLine checks that some line starts with prefix and holds want.
func wantPrefixLine(t *testing.T, frame []string, prefix string, want ...string) {
	t.Helper()
	for _, line := range frame {
		if strings.HasPrefix(line, prefix) && allIn(line, want) {
			return
		}
	}
	t.Errorf("no line starts with %q and holds %q:\n%s", prefix, want, strings.Join(frame, "\n"))
}

func allIn(line string, want []string) bool {
	for _, w := range want {
		if !strings.Contains(line, w) {
			return false
		}
	}
	return true
}

// TestAdvertisedWindowOpensTheMenu checks that the size the menu asks for is
// a window it opens in, and that one column or one line less is refused.
func TestAdvertisedWindowOpensTheMenu(t *testing.T) {
	for roles := 1; roles <= 8; roles++ {
		rows := make([]Row, roles)
		for i := range rows {
			rows[i] = fixtureRows()[0]
			rows[i].Role = fmt.Sprintf("role%d", i)
		}
		for _, measured := range []int{40, 59, 60, 73, 74, 80, 120} {
			need := checkWindow(measured, 0, roles)
			if need == nil {
				t.Fatalf("%d roles: a window of 0 lines fits", roles)
			}
			w, h := need.NeedWidth, need.NeedHeight
			if got := checkWindow(w, h, roles); got != nil {
				t.Errorf("%d roles, measured %d columns: asked for %dx%d, which is refused: %v", roles, measured, w, h, got)
			}
			if lines := len(New("test", rows, nil).Frame(w, false, nil)); lines > h {
				t.Errorf("%d roles: the frame at %d columns has %d lines, more than the %d asked for", roles, w, lines, h)
			}
			if checkWindow(w-1, h, roles) == nil || checkWindow(w, h-1, roles) == nil {
				t.Errorf("%d roles: a window smaller than the %dx%d asked for opens the menu", roles, w, h)
			}
		}
	}
}
