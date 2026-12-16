package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/gig/internal/toolkit"
)

type stdioWorker struct {
	tb     testing.TB
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *bytes.Buffer
	banner serveBanner
	nextID uint64
}

func startStdioWorker(tb testing.TB, home, dir string, extraEnv ...string) *stdioWorker {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	tb.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, gigBinary, "serve", "--stdio")
	cmd.WaitDelay = time.Second
	cmd.Dir = dir
	env := []string{
		"NO_COLOR=1",
		"HOME=" + home,
	}
	hasPath := false
	for _, kv := range extraEnv {
		if strings.HasPrefix(kv, "PATH=") {
			hasPath = true
		}
		env = append(env, kv)
	}
	if !hasPath {
		env = append(env, "PATH="+os.Getenv("PATH"))
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		tb.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		tb.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		tb.Fatalf("starting gig serve --stdio: %v", err)
	}
	reader := bufio.NewReaderSize(stdout, 64*1024)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		tb.Fatalf("reading startup banner: %v (stderr=%q)", err, stderr.String())
	}
	var banner serveBanner
	if err := json.Unmarshal(line, &banner); err != nil {
		_ = stdin.Close()
		_ = cmd.Wait()
		tb.Fatalf("parsing startup banner %q: %v", string(line), err)
	}
	w := &stdioWorker{
		tb:     tb,
		cmd:    cmd,
		stdin:  stdin,
		reader: reader,
		stderr: &stderr,
		banner: banner,
	}
	tb.Cleanup(func() {
		if w.stdin != nil {
			_ = w.stdin.Close()
			_ = w.cmd.Wait()
		}
	})
	return w
}

func (w *stdioWorker) call(req serveRequest) serveResponse {
	w.tb.Helper()
	if req.ID == 0 {
		w.nextID++
		req.ID = w.nextID
	}
	data, err := json.Marshal(req)
	if err != nil {
		w.tb.Fatalf("marshal request: %v", err)
	}
	data = append(data, '\n')
	if _, err := w.stdin.Write(data); err != nil {
		w.tb.Fatalf("write request: %v", err)
	}
	return w.readResponse()
}

func (w *stdioWorker) writeRaw(line string) serveResponse {
	w.tb.Helper()
	if _, err := io.WriteString(w.stdin, line); err != nil {
		w.tb.Fatalf("write raw line: %v", err)
	}
	return w.readResponse()
}

func (w *stdioWorker) readResponse() serveResponse {
	w.tb.Helper()
	line, err := w.reader.ReadBytes('\n')
	if err != nil {
		w.tb.Fatalf("read response: %v (stderr=%q)", err, w.stderr.String())
	}
	var resp serveResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		w.tb.Fatalf("unmarshal response %q: %v", string(line), err)
	}
	return resp
}

func (w *stdioWorker) closeAndWait() error {
	w.tb.Helper()
	stdin := w.stdin
	w.stdin = nil
	if err := stdin.Close(); err != nil {
		return err
	}
	return w.cmd.Wait()
}

func TestServeStdio_HiddenAndUsage(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	if help := runEnv(t, opts{home: home}, "--help"); strings.Contains(help.stdout, "serve") {
		t.Errorf("serve must stay hidden from --help: %s", help.stdout)
	}

	dump := runEnv(t, opts{home: home}, "help-dump")
	if dump.exit != 0 {
		t.Fatalf("help-dump failed: exit %d, stderr %q", dump.exit, dump.stderr)
	}
	var doc struct {
		Root struct {
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		} `json:"root"`
	}
	if err := json.Unmarshal([]byte(dump.stdout), &doc); err != nil {
		t.Fatalf("help-dump invalid JSON: %v", err)
	}
	for _, c := range doc.Root.Commands {
		if c.Name == "serve" {
			t.Errorf("help-dump must not list hidden command serve")
		}
	}

	noFlag := runEnv(t, opts{home: home}, "serve")
	if noFlag.exit != toolkit.ExitInvalidArgs || noFlag.stderr == "" {
		t.Errorf("gig serve without --stdio = (exit %d, stderr %q), want exit %d with diagnostic",
			noFlag.exit, noFlag.stderr, toolkit.ExitInvalidArgs)
	}

	extraArg := runEnv(t, opts{home: home}, "serve", "--stdio", "extra")
	if extraArg.exit != toolkit.ExitInvalidArgs {
		t.Errorf("gig serve --stdio extra exit = %d, want %d", extraArg.exit, toolkit.ExitInvalidArgs)
	}
}

func TestServeStdio_RoundTrips(t *testing.T) {
	t.Parallel()
	h := newHookFixture(t)
	writeRoles(t, h.home, "hexokit", "roles: {agent: {about: hexokit agent}}\n")

	repoDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repoDir, "gig.yaml"), "preset: codex\n")

	// Hook records TMUX, TMUX_PANE, and pwd -P on every who call without answering
	// so repo gig.yaml selects the preset when running in repoDir.
	envProbe := h.script("probe",
		`printf 'TMUX=%s\nTMUX_PANE=%s\n' "$TMUX" "$TMUX_PANE" > "$rec/tmux-env"`,
	)
	h.register("probe", envProbe)

	// Isolated PATH containing /bin and /usr/bin (for /bin/sh hooks) but no brew.
	noBrewPath := "/usr/bin:/bin"
	w := startStdioWorker(t, h.home, h.dir,
		"PATH="+noBrewPath,
		"GIG_TEST_FORCE_BREW=1",
		"GIG_HOOK_REC="+h.rec,
		"GIG_TEST_MARK=m1",
		"TMUX=/tmp/fake-tmux,123,0",
		"TMUX_PANE=%99",
	)

	if w.banner.Protocol != 1 || w.banner.Tool != "gig" || w.banner.Version == "" {
		t.Fatalf("unexpected banner: %+v", w.banner)
	}

	// 1. --version
	resp := w.call(serveRequest{Args: []string{"--version"}})
	if resp.ExitCode != 0 || !strings.HasPrefix(string(resp.Stdout), "gig version ") {
		t.Errorf("--version = (exit %d, stdout %q, stderr %q)", resp.ExitCode, resp.Stdout, resp.Stderr)
	}

	// 2. preset ls --json
	resp = w.call(serveRequest{Args: []string{"preset", "ls", "--json"}})
	assertServeEnvelopeOK(t, "preset ls --json", resp)

	// 3. role ls --json
	resp = w.call(serveRequest{Args: []string{"role", "ls", "--json"}})
	assertServeEnvelopeOK(t, "role ls --json", resp)

	// 4. clis --json --full
	resp = w.call(serveRequest{Args: []string{"clis", "--json", "--full"}})
	assertServeEnvelopeOK(t, "clis --json --full", resp)

	// 5. who session --json
	resp = w.call(serveRequest{Args: []string{"who", "session", "--json"}})
	assertServeEnvelopeOK(t, "who session --json", resp)

	// 6. who agent --json with dir and env_unset
	resp = w.call(serveRequest{
		Args:     []string{"who", "agent", "--json"},
		Dir:      repoDir,
		EnvUnset: []string{"TMUX", "TMUX_PANE"},
	})
	assertServeEnvelopeOK(t, "who agent --json", resp)
	if !strings.Contains(string(resp.Stdout), `"preset": "codex"`) && !strings.Contains(string(resp.Stdout), `"preset":"codex"`) {
		t.Errorf("who agent --json did not pick up repo gig.yaml preset codex: %s", resp.Stdout)
	}
	gotEnv, err := os.ReadFile(filepath.Join(h.rec, "tmux-env"))
	if err != nil {
		t.Fatalf("read tmux-env: %v", err)
	}
	if string(gotEnv) != "TMUX=\nTMUX_PANE=\n" {
		t.Errorf("env_unset failed: hook saw %q", string(gotEnv))
	}
	gotPwd, err := os.ReadFile(filepath.Join(h.rec, "pwd-probe"))
	if err != nil {
		t.Fatalf("read pwd-probe: %v", err)
	}
	if strings.TrimSpace(string(gotPwd)) != repoDir {
		t.Errorf("dir chdir failed: hook saw pwd %q, want %q", strings.TrimSpace(string(gotPwd)), repoDir)
	}

	// Verify cwd and env were restored on the next request.
	resp = w.call(serveRequest{Args: []string{"who", "agent", "--json"}})
	assertServeEnvelopeOK(t, "who agent --json after restore", resp)
	gotEnv, err = os.ReadFile(filepath.Join(h.rec, "tmux-env"))
	if err != nil {
		t.Fatalf("read restored tmux-env: %v", err)
	}
	if string(gotEnv) != "TMUX=/tmp/fake-tmux,123,0\nTMUX_PANE=%99\n" {
		t.Errorf("env was not restored after request: hook saw %q", string(gotEnv))
	}
	gotPwd, err = os.ReadFile(filepath.Join(h.rec, "pwd-probe"))
	if err != nil {
		t.Fatalf("read restored pwd-probe: %v", err)
	}
	if strings.TrimSpace(string(gotPwd)) != h.dir {
		t.Errorf("cwd was not restored after request: hook saw %q, want %q", strings.TrimSpace(string(gotPwd)), h.dir)
	}

	// 7. Operational error envelope (exit_code: 1)
	resp = w.call(serveRequest{Args: []string{"who", "session", "--preset", "no-such-preset", "--json"}})
	if resp.ExitCode != toolkit.ExitGeneralError {
		t.Errorf("unknown preset exit = %d, want %d", resp.ExitCode, toolkit.ExitGeneralError)
	}
	if !strings.Contains(string(resp.Stderr), "gig: ") {
		t.Errorf("unknown preset stderr = %q, want gig: prefix", resp.Stderr)
	}
	assertServeEnvelopeError(t, "unknown preset", resp)

	// 8. Usage error (exit_code: 2)
	resp = w.call(serveRequest{Args: []string{"who", "--no-such-flag", "--json"}})
	if resp.ExitCode != toolkit.ExitInvalidArgs {
		t.Errorf("bad flag exit = %d, want %d", resp.ExitCode, toolkit.ExitInvalidArgs)
	}
	assertServeEnvelopeError(t, "bad flag", resp)

	// 9. Recursive serve rejection (exit_code: 2)
	resp = w.call(serveRequest{Args: []string{"serve", "--stdio"}})
	if resp.ExitCode != toolkit.ExitInvalidArgs || !strings.Contains(string(resp.Stderr), "serve cannot be invoked recursively") {
		t.Errorf("recursive serve = (exit %d, stderr %q)", resp.ExitCode, resp.Stderr)
	}

	// 10. Non-existent dir returns exit_code: 1 and keeps worker alive
	resp = w.call(serveRequest{Args: []string{"--version"}, Dir: filepath.Join(h.dir, "does-not-exist")})
	if resp.ExitCode != toolkit.ExitGeneralError || len(resp.Stderr) == 0 {
		t.Errorf("bad dir = (exit %d, stderr %q), want exit 1 with error", resp.ExitCode, resp.Stderr)
	}

	// 11. Malformed JSON line returns exit_code: 2 without killing worker
	resp = w.writeRaw("{not valid json\n")
	if resp.ExitCode != toolkit.ExitInvalidArgs || len(resp.Stderr) == 0 {
		t.Errorf("malformed json = (exit %d, stderr %q), want exit 2", resp.ExitCode, resp.Stderr)
	}

	// 12. Large payload (>128 KiB stdin and >128 KiB stdout)
	bigDesc := strings.Repeat("x", 140*1024)
	bigBody, err := json.Marshal(map[string]any{
		"description": bigDesc,
		"extends":     "claude",
	})
	if err != nil {
		t.Fatal(err)
	}
	resp = w.call(serveRequest{
		Args:  []string{"preset", "put", "bigtest", "--check", "--json"},
		Stdin: bigBody,
	})
	if resp.ExitCode != 0 {
		t.Fatalf("large payload preset put --check exit %d, stderr %q", resp.ExitCode, resp.Stderr)
	}
	if len(resp.Stdout) <= 128*1024 || !strings.Contains(string(resp.Stdout), bigDesc) {
		t.Errorf("large payload stdout len = %d, want >128 KiB containing full description", len(resp.Stdout))
	}

	// 13. update without brew on PATH returns exit_code: 1 and does NOT kill worker (os.Exit audit)
	resp = w.call(serveRequest{Args: []string{"update"}})
	if resp.ExitCode != toolkit.ExitGeneralError {
		t.Errorf("update without brew exit = %d, want %d (stderr=%q)", resp.ExitCode, toolkit.ExitGeneralError, resp.Stderr)
	}
	if lines := strings.Split(strings.TrimSuffix(string(resp.Stderr), "\n"), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "brew") {
		t.Errorf("update without brew stderr = %q, want single-line brew hint", resp.Stderr)
	}
	// Worker must still be alive after update failed.
	resp = w.call(serveRequest{Args: []string{"--version"}})
	if resp.ExitCode != 0 {
		t.Errorf("worker died after update without brew: exit %d, stderr %q", resp.ExitCode, resp.Stderr)
	}

	// 14. Clean EOF shutdown exits 0.
	if err := w.closeAndWait(); err != nil {
		t.Errorf("worker EOF exit = %v, want exit 0 (stderr=%q)", err, w.stderr.String())
	}
}

func TestServeStdio_PanicContainment(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(`{"id":42,"args":["--version"]}` + "\n" + `{"id":43,"args":["--version"]}` + "\n")
	var out bytes.Buffer
	err := serveStdioLoop(in, &out, func(req serveRequest) serveResponse {
		panic("boom")
	})
	var exit *exitCodeError
	if !errors.As(err, &exit) || exit.code != toolkit.ExitGeneralError {
		t.Fatalf("serveStdioLoop panic err = %v, want *exitCodeError{code: %d}", err, toolkit.ExitGeneralError)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected banner + 1 panic response, got %d lines: %q", len(lines), out.String())
	}
	var resp serveResponse
	if err := json.Unmarshal([]byte(lines[1]), &resp); err != nil {
		t.Fatalf("unmarshal panic response: %v", err)
	}
	if resp.ID != 42 || resp.ExitCode != toolkit.ExitGeneralError || !strings.Contains(string(resp.Stderr), "boom") {
		t.Errorf("panic response = %+v, want id=42 exit_code=1 stderr containing boom", resp)
	}
}

func TestServeStdio_OversizedLine(t *testing.T) {
	t.Parallel()
	oversized := strings.Repeat("a", maxServeLineBytes+32) + "\n"
	valid := `{"id":7,"args":["--version"]}` + "\n"
	var out bytes.Buffer
	err := serveStdioLoop(strings.NewReader(oversized+valid), &out, func(req serveRequest) serveResponse {
		return serveResponse{ID: req.ID, ExitCode: 0, Stdout: []byte("ok")}
	})
	if err != nil {
		t.Fatalf("serveStdioLoop err = %v, want nil on EOF", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected banner + oversized error + valid response, got %d lines", len(lines))
	}
	var first, second serveResponse
	if err := json.Unmarshal([]byte(lines[1]), &first); err != nil {
		t.Fatalf("unmarshal first: %v", err)
	}
	if first.ExitCode != toolkit.ExitInvalidArgs || len(first.Stderr) == 0 {
		t.Errorf("oversized response = %+v, want exit_code 2 with stderr", first)
	}
	if err := json.Unmarshal([]byte(lines[2]), &second); err != nil {
		t.Fatalf("unmarshal second: %v", err)
	}
	if second.ID != 7 || second.ExitCode != 0 || string(second.Stdout) != "ok" {
		t.Errorf("recovery response = %+v, want id=7 exit_code=0 stdout=ok", second)
	}
}

func BenchmarkServeStdioRoundTrip(b *testing.B) {
	home := b.TempDir()
	dir := b.TempDir()
	w := startStdioWorker(b, home, dir)
	b.ResetTimer()
	for b.Loop() {
		resp := w.call(serveRequest{Args: []string{"role", "ls", "--json"}})
		if resp.ExitCode != 0 {
			b.Fatalf("role ls --json exit %d: %s", resp.ExitCode, resp.Stderr)
		}
	}
	b.StopTimer()
	if err := w.closeAndWait(); err != nil {
		b.Fatalf("worker shutdown: %v", err)
	}
}

func assertServeEnvelopeOK(t *testing.T, label string, resp serveResponse) {
	t.Helper()
	if resp.ExitCode != 0 {
		t.Fatalf("%s: exit %d, stdout %q, stderr %q", label, resp.ExitCode, resp.Stdout, resp.Stderr)
	}
	var env struct {
		Schema int             `json:"schema"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(resp.Stdout, &env); err != nil {
		t.Fatalf("%s: invalid JSON stdout %q: %v", label, resp.Stdout, err)
	}
	if env.Schema != 1 || len(env.Result) == 0 || len(env.Error) != 0 {
		t.Errorf("%s: envelope = (schema=%d, hasResult=%v, error=%s), want schema=1 with result and no error",
			label, env.Schema, len(env.Result) > 0, string(env.Error))
	}
}

func assertServeEnvelopeError(t *testing.T, label string, resp serveResponse) {
	t.Helper()
	var env struct {
		Schema int `json:"schema"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Stdout, &env); err != nil {
		t.Fatalf("%s: invalid error envelope JSON %q: %v", label, resp.Stdout, err)
	}
	if env.Schema != 1 || env.Error == nil || env.Error.Code == "" || env.Error.Message == "" {
		t.Errorf("%s: error envelope = %+v, want schema=1 with error.code and error.message", label, env)
	}
}
