//go:build unix

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

type ttyCapture struct {
	master, slave *os.File
	mu            sync.Mutex
	output        bytes.Buffer
}

func openMenuTTY(t *testing.T, size pty.Winsize) *ttyCapture {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		slave.Close()
		master.Close()
	})
	if err := pty.Setsize(slave, &size); err != nil {
		t.Fatal(err)
	}
	tty := &ttyCapture{master: master, slave: slave}
	go func() {
		var buf [4096]byte
		for {
			n, err := master.Read(buf[:])
			tty.mu.Lock()
			tty.output.Write(buf[:n])
			tty.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return tty
}

func (tty *ttyCapture) text() string {
	tty.mu.Lock()
	defer tty.mu.Unlock()
	return strings.ReplaceAll(tty.output.String(), "\r\n", "\n")
}

func (tty *ttyCapture) see(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(tty.text(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("terminal missing %q, got %q", want, tty.text())
}

func (tty *ttyCapture) keys(t *testing.T, data string) {
	t.Helper()
	if _, err := tty.master.WriteString(data); err != nil {
		t.Fatal(err)
	}
}

func ttyMode(t *testing.T, tty *os.File) string {
	t.Helper()
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = tty
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("stty -g: %v: %s", err, data)
	}
	return strings.TrimSpace(string(data))
}

var menuWindow = pty.Winsize{Cols: 80, Rows: 24}

type menuProcess struct {
	proc
	input, output *ttyCapture
	initialMode   string
}

func startMenu(t *testing.T, o opts, size pty.Winsize, piped int, args ...string) *menuProcess {
	t.Helper()
	return startMenuWithPrefix(t, o, size, piped, "", args...)
}

func startMenuWithPrefix(t *testing.T, o opts, size pty.Winsize, piped int, prefix string, args ...string) *menuProcess {
	t.Helper()
	stdio := openMenuTTY(t, size)
	if _, err := stdio.slave.WriteString(prefix); err != nil {
		t.Fatal(err)
	}
	stdout := openMenuTTY(t, size)
	initialMode := ttyMode(t, stdio.slave)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, gigBinary, args...)
	if o.dir == "" {
		o.dir = t.TempDir()
	}
	if o.home == "" && !o.noHome {
		o.home = t.TempDir()
	}
	cmd.Dir = o.dir
	path := "/usr/bin:/bin"
	if o.path != "" {
		path = o.path + string(os.PathListSeparator) + path
	}
	cmd.Env = []string{"PATH=" + path, "TERM=xterm", "NO_COLOR=1"}
	if !o.noHome {
		cmd.Env = append(cmd.Env, "HOME="+o.home)
	}
	cmd.Env = append(cmd.Env, o.env...)
	p := &menuProcess{
		proc:  proc{t: t, args: args, cmd: cmd, out: &bytes.Buffer{}, errb: &bytes.Buffer{}},
		input: stdio, output: stdout, initialMode: initialMode,
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.slave, stdout.slave, stdio.slave
	switch piped {
	case 0:
		cmd.Stdin = strings.NewReader("")
	case 1:
		cmd.Stdout = p.out
	case 2:
		cmd.Stderr = p.errb
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *menuProcess) restored(t *testing.T) {
	t.Helper()
	if mode := ttyMode(t, p.input.slave); mode != p.initialMode {
		t.Errorf("terminal mode = %q, want %q", mode, p.initialMode)
	}
}

func TestMenuTerminalFallbacks(t *testing.T) {
	for _, tc := range []struct {
		name string
		pipe int
		size pty.Winsize
		env  []string
		args []string
	}{
		{"stdin pipe", 0, menuWindow, nil, nil},
		{"stdout pipe", 1, menuWindow, nil, nil},
		{"stderr pipe", 2, menuWindow, nil, nil},
		{"dumb", -1, menuWindow, []string{"TERM=dumb"}, nil},
		{"TERM unset", -1, menuWindow, []string{"TERM="}, nil},
		{"narrow", -1, pty.Winsize{Cols: 79, Rows: 24}, nil, nil},
		{"short", -1, pty.Winsize{Cols: 80, Rows: 17}, nil, nil},
		{"explicit roster", -1, menuWindow, nil, []string{"who", "--all"}},
		{"explicit JSON", -1, menuWindow, nil, []string{"who", "--all", "--json"}},
		{"end of options", -1, menuWindow, nil, []string{"--"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir(), env: tc.env}
			want := runEnv(t, o, tc.args...)
			p := startMenu(t, o, tc.size, tc.pipe, tc.args...)
			got := p.wait()
			if tc.pipe != 1 {
				p.output.see(t, want.stdout)
				got.stdout = p.output.text()
			}
			if tc.pipe != 2 && want.stderr != "" {
				p.input.see(t, want.stderr)
			}
			if tc.pipe != 2 {
				got.stderr = p.input.text()
			}
			if got != want {
				t.Errorf("terminal result = %+v, want %+v", got, want)
			}
			p.restored(t)
		})
	}
}

func TestMenuRosterErrorPrecedesRawMode(t *testing.T) {
	o := opts{noHome: true}
	p := startMenu(t, o, menuWindow, -1)
	got := p.wait()
	want := runEnv(t, o)
	p.input.see(t, want.stderr)
	if got.exit != 1 || p.output.text() != "" || p.input.text() != want.stderr {
		t.Errorf("terminal result = %d, %q, %q, want %+v", got.exit, p.output.text(), p.input.text(), want)
	}
	p.restored(t)
}

func TestMenuQuitAndRestore(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		exit       int
	}{
		{"q", "eq", 0}, {"Escape", "\x1b", 0}, {"Ctrl-C", "\x03", 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts{home: t.TempDir(), dir: t.TempDir()}
			want := runEnv(t, o)
			p := startMenu(t, o, menuWindow, -1)
			p.input.see(t, "enter start")
			if p.output.text() != "" {
				t.Fatalf("stdout while menu is open = %q", p.output.text())
			}
			p.input.see(t, "[here]")
			p.input.see(t, "> session")
			p.input.keys(t, tc.keys)
			got := p.wait()
			p.output.see(t, want.stdout)
			p.input.see(t, wantBareRosterHint)
			stderr := p.input.text()
			if got.exit != tc.exit || p.output.text() != want.stdout || !strings.HasSuffix(stderr, wantBareRosterHint) {
				t.Errorf("quit = %d, %q, %q", got.exit, p.output.text(), stderr)
			}
			if !strings.Contains(stderr, "\x1b[?25h") {
				t.Errorf("missing cursor restore: %q", stderr)
			}
			if strings.Contains(stderr, "\x1b[1049") || strings.Contains(stderr, "\x1b[?1049") {
				t.Error("used an alternate screen")
			}
			if tc.name == "q" && !strings.Contains(stderr, " -e ") {
				t.Errorf("effort change did not appear: %q", stderr)
			}
			if strings.Contains(stderr, "\x1b[0m") {
				t.Error("NO_COLOR frame includes styling")
			}
			p.restored(t)
		})
	}
}

func TestMenuExternalSignalAndResize(t *testing.T) {
	t.Run("SIGTERM", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.input.see(t, "enter start")
		if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if got := p.wait().exit; got != 143 {
			t.Errorf("SIGTERM exit = %d", got)
		}
		p.input.see(t, "\x1b[?25h")
		p.restored(t)
	})
	t.Run("resize below threshold", func(t *testing.T) {
		p := startMenu(t, opts{}, menuWindow, -1)
		p.input.see(t, "enter start")
		if err := pty.Setsize(p.input.slave, &pty.Winsize{Rows: 17, Cols: 79}); err != nil {
			t.Fatal(err)
		}
		if err := p.cmd.Process.Signal(syscall.SIGWINCH); err != nil {
			t.Fatal(err)
		}
		if got := p.wait().exit; got != 0 {
			t.Errorf("resize exit = %d", got)
		}
		p.output.see(t, "ROLE")
		p.input.see(t, wantBareRosterHint)
		p.restored(t)
	})
}

func trackedMenuHook(t *testing.T, home, preset string) string {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "hook-input")
	h := &hookFixture{t: t, home: home}
	hook := writeFile(t, filepath.Join(t.TempDir(), "hook"), fmt.Sprintf(
		"#!/bin/sh\ncat >> %q\nprintf '%%s\\n' '{\"preset\":%q,\"source\":\"workspace\"}'\n", marker, preset))
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	h.register("picker", hook)
	return marker
}

func recordMenuStart(t *testing.T, f *fakeEnv, cli string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\0' \"$a\"; done > \"$GIG_FAKE_REC/argv\"\n" +
		"echo $$ > \"$GIG_FAKE_REC/pid\"\n" +
		"if [ -t 0 ]; then stty -g > \"$GIG_FAKE_REC/mode\"; fi\n"
	if err := os.WriteFile(filepath.Join(f.bin, cli), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMenuLaunchUsesStart(t *testing.T) {
	for _, tc := range []struct {
		name, preset, cli, keys, typed string
		wantHooks                      int
		startArgs                      []string
	}{
		{"here", "codex", "codex", "\r", "typed    gig session", 6, []string{"session"}},
		{"preset tab", "codex", "claude", "\x1b[C\r", "typed    gig session -p claude", 5, []string{"session", "-p", "claude"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			recordMenuStart(t, f, tc.cli)
			marker := trackedMenuHook(t, f.home, tc.preset)
			p := startMenu(t, f.opts(), menuWindow, -1)
			p.input.see(t, "hook picker (workspace)")
			if count := strings.Count(readFile(t, marker), "\n"); count != 5 {
				t.Fatalf("initial roster hook calls = %d", count)
			}
			p.input.keys(t, tc.keys)
			if got := p.wait(); got.exit != 0 {
				t.Fatalf("menu launch exit %d, terminal %q", got.exit, p.input.text())
			}
			p.input.see(t, tc.typed)
			p.input.see(t, "\x1b[?25h")
			if p.output.text() != "" || f.read("pid") != fmt.Sprintf("%d\n", p.pid()) ||
				strings.TrimSpace(f.read("mode")) != p.initialMode {
				t.Errorf("launch stdout %q, pid %q, mode %q (want %q)", p.output.text(), f.read("pid"), f.read("mode"), p.initialMode)
			}
			if count := strings.Count(readFile(t, marker), "\n"); count != tc.wantHooks {
				t.Errorf("menu hook calls = %d, want %d", count, tc.wantHooks)
			}
			argv := f.argv()
			direct := runEnv(t, f.opts(), append([]string{"start"}, tc.startArgs...)...)
			if direct.exit != 0 {
				t.Fatalf("direct start: %+v", direct)
			}
			f.wantArgv(argv...)
		})
	}
}

func TestMenuModelDiscoveryAndOverrides(t *testing.T) {
	f := newFake(t)
	state := filepath.Join(t.TempDir(), "state")
	marker := filepath.Join(t.TempDir(), "discovered")
	discovery := writeFile(t, filepath.Join(f.bin, "discover"), fmt.Sprintf("#!/bin/sh\necho ran >> %q\necho '[{\"id\":\"test model\",\"label\":\"Custom Choice\",\"default\":true}]'\n", marker))
	if err := os.Chmod(discovery, 0o755); err != nil {
		t.Fatal(err)
	}
	recordMenuStart(t, f, "agent")
	writeCLI(t, f.home, "agent", fmt.Sprintf(`start: [agent, --model, "{model}", --effort, "{effort}"]
can: {effort: [low, high]}
discover: {argv: [%q]}
roles: {session: {model: base, effort: low}}
`, discovery))
	writePreset(t, f.home, "agent", "roles: {session: {cli: agent}}\n")
	writeConfig(t, f.home, "preset: agent\n")
	o := f.opts("XDG_STATE_HOME=" + state)

	p := startMenu(t, o, menuWindow, -1)
	p.input.see(t, "typed    gig session")
	p.input.keys(t, "l")
	p.input.see(t, "typed    gig session -p agent")
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 || exists(marker) || exists(state) {
		t.Fatalf("exit %d, discovered %v, state exists %v", got, exists(marker), exists(state))
	}

	p = startMenu(t, o, menuWindow, -1)
	p.input.see(t, "typed    gig session")
	p.input.keys(t, "m")
	p.input.see(t, "from discovery")
	p.input.see(t, "the CLI's default")
	p.input.keys(t, "CHoice\r")
	p.input.see(t, "typed    gig session -m 'test model'")
	p.input.keys(t, "e")
	p.input.see(t, "high*")
	p.input.see(t, "runs     agent --model 'test model' --effort high")
	p.input.keys(t, "\r")
	if got := p.wait().exit; got != 0 {
		t.Fatalf("exit %d, terminal %q", got, p.input.text())
	}
	f.wantArgv("--model", "test model", "--effort", "high")
	if readFile(t, marker) != "ran\n" || !exists(filepath.Join(state, "gig", "models", "agent.json")) {
		t.Fatal("m did not use and cache model discovery")
	}
	p.restored(t)

	p = startMenu(t, o, menuWindow, -1)
	p.input.see(t, "typed    gig session")
	p.input.keys(t, "m")
	p.input.see(t, "from the 24-hour cache")
	p.input.keys(t, "\x03")
	if got := p.wait().exit; got != 130 || readFile(t, marker) != "ran\n" {
		t.Fatalf("cached model picker exit %d, discovery count %q", got, readFile(t, marker))
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	p.restored(t)
}

func TestMenuReservedRoleUsesExplicitStart(t *testing.T) {
	o := opts{home: t.TempDir(), dir: t.TempDir()}
	writeRoles(t, o.home, "legacy", "roles: {who: {}}\n")
	p := startMenu(t, o, menuWindow, -1)
	p.input.see(t, "> session")
	p.input.keys(t, "6")
	p.input.see(t, "typed    gig start who")
	p.input.keys(t, "q")
	if got := p.wait().exit; got != 0 {
		t.Errorf("exit = %d", got)
	}
}

func TestMenuEnterAfterUndersizedResizeDoesNotLaunch(t *testing.T) {
	f := newFake(t)
	recordMenuStart(t, f, "claude")
	p := startMenu(t, f.opts(), pty.Winsize{Cols: 100, Rows: 24}, -1)
	waitForMenuPaints(t, p, 1)
	if err := pty.Setsize(p.input.slave, &pty.Winsize{Cols: 79, Rows: 17}); err != nil {
		t.Fatal(err)
	}
	// This PTY has no foreground group, so the size changes without SIGWINCH.
	// Enter simulates a key reaching gig before the resize notification.
	time.Sleep(3 * time.Millisecond)
	p.input.keys(t, "\r")
	if out := p.wait(); out.exit != 0 {
		t.Fatalf("fallback exit = %d", out.exit)
	}
	if f.ran() {
		t.Fatalf("Enter launched the agent with argv %q", f.argv())
	}
	p.output.see(t, "ROLE")
	p.input.see(t, wantBareRosterHint)
	p.restored(t)
}
