package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/gig/internal/toolkit"
)

const demoFixtureMain = `package main
import "fmt"
var version string
func main() { fmt.Println("fixture gig") }
`

func demoRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// demoFixture builds a tiny module and uses its own Git history. The test
// still runs the same script as the recipe, from outside that repository.
func demoFixture(t *testing.T, demos map[string]string) string {
	t.Helper()
	root := t.TempDir()
	script := readFile(t, filepath.Join(demoRepoRoot(t), "scripts", "demo.sh"))
	writeFile(t, filepath.Join(root, "scripts", "demo.sh"), script)
	writeFile(t, filepath.Join(root, "src", "go.mod"), "module demo.example/fixture\n\ngo 1.21\n")
	writeFile(t, filepath.Join(root, "src", "cmd", "gig", "main.go"), demoFixtureMain)
	for name, body := range demos {
		writeFile(t, filepath.Join(root, "docs", "demos", name), body)
	}
	demoGit(t, root, "init", "-b", "main")
	return root
}

func demoGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// runDemo runs the script with an isolated caller HOME and captures its
// stdout, stderr and exit code separately, just like runRender does.
func runDemo(t *testing.T, root string, o opts, args ...string) result {
	t.Helper()
	if o.home == "" {
		o.home = t.TempDir()
	}
	goEnv, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	caches := strings.Split(strings.TrimSpace(string(goEnv)), "\n")
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(root, "scripts", "demo.sh")}, args...)...)
	cmd.Dir = t.TempDir()
	cmd.WaitDelay = time.Second
	cmd.Env = []string{
		"HOME=" + o.home,
		"PATH=" + demoPath(t),
		"GOCACHE=" + caches[0],
		"GOMODCACHE=" + caches[1],
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	cmd.Env = append(cmd.Env, o.env...)
	if o.stdinFile != nil {
		cmd.Stdin = o.stdinFile
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("demo.sh %v: %v\n%s", args, ctx.Err(), errb.String())
	}
	r := result{stdout: out.String(), stderr: errb.String()}
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		r.exit = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("demo.sh %v: %v", args, err)
	}
	return r
}

func requireDemoText(t *testing.T, actual string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(actual, fragment) {
			t.Errorf("missing %q in:\n%s", fragment, actual)
		}
	}
}

func TestDemoUsage(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no name", nil},
		{"two names", []string{"x", "second"}},
		{"unknown flag", []string{"x", "--unknown"}},
		{"unknown demo", []string{"unknown"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runDemo(t, root, opts{}, tc.args...)
			if r.exit != toolkit.ExitInvalidArgs || r.stdout != "" {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
			}
			requireDemoText(t, r.stderr, "Usage:")
			if tc.name == "unknown demo" {
				requireDemoText(t, r.stderr, "Available demos:", "  x\n")
			}
		})
	}
}

func TestDemoTranscript(t *testing.T) {
	const commands = "# skipped comment\n\n  # also skipped\n  \ngig\necho output; echo problem >&2; exit 7\nread -r line || echo EOF\n"
	root := demoFixture(t, map[string]string{"x.demo": commands})
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer writer.Close()
	r := runDemo(t, root, opts{stdinFile: input}, "x")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, ".demo/x-after.md", "Before was not produced", "### After (working tree)\n\n```console\n")
	want := "$ gig\nfixture gig\n[exit 0]\n" +
		"$ echo output; echo problem >&2; exit 7\noutput\n[stderr]\nproblem\n[exit 7]\n" +
		"$ read -r line || echo EOF\nEOF\n[exit 0]\n"
	requireDemoText(t, r.stdout, want)
	transcript := readFile(t, filepath.Join(root, ".demo", "x-after.md"))
	requireDemoText(t, transcript, want)
	if strings.Contains(transcript, "skipped") || strings.Count(transcript, "[stderr]") != 1 {
		t.Errorf("unexpected comments or stderr sections in:\n%s", transcript)
	}
}

func TestDemoTranscriptWithoutTimeout(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
	path := demoPath(t)
	for _, tool := range []string{"timeout", "gtimeout"} {
		if err := os.Remove(filepath.Join(path, tool)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	r := runDemo(t, root, opts{env: []string{"PATH=" + path}}, "x")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "$ gig\nfixture gig\n[exit 0]")
}

func TestDemoRigIsolation(t *testing.T) {
	const configSentinel = "caller-config-sentinel"
	const envSentinel = "caller-env-sentinel"
	root := demoFixture(t, map[string]string{
		"x.demo": "if [ -f \"$HOME/.config/gig/config.yaml\" ]; then cat \"$HOME/.config/gig/config.yaml\"; fi\nenv\nclaude --model test\n",
	})
	home := t.TempDir()
	config := writeFile(t, filepath.Join(home, ".config", "gig", "config.yaml"), configSentinel)
	r := runDemo(t, root, opts{home: home, env: []string{
		"FAKE_API_KEY=" + envSentinel,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
	}}, "x")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "fake claude: --model test\n[exit 0]")
	for _, sentinel := range []string{configSentinel, envSentinel, home, "XDG_CONFIG_HOME="} {
		if strings.Contains(r.stdout, sentinel) {
			t.Errorf("caller data %q reached the transcript", sentinel)
		}
	}
	if readFile(t, config) != configSentinel {
		t.Error("the caller's config changed")
	}
	err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && path != home && path != config && path != filepath.Dir(config) &&
			path != filepath.Dir(filepath.Dir(config)) {
			t.Errorf("unexpected path under caller HOME: %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDemoTranscriptEnvironment(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "env\n"})
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := runDemo(t, root, opts{env: []string{"TMPDIR=" + tmp}}, "x")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	_, commandOutput, foundCommand := strings.Cut(r.stdout, "$ env\n")
	dump, _, foundExit := strings.Cut(commandOutput, "\n[exit 0]\n")
	if !foundCommand || !foundExit {
		t.Fatalf("missing successful env command in:\n%s", r.stdout)
	}
	env := parseDemoEnv(t, dump)
	home := env["HOME"]
	if !strings.HasPrefix(home, tmp+string(os.PathSeparator)) || filepath.Base(home) != "home" {
		t.Fatalf("HOME = %q, want a rig home under %s", home, tmp)
	}
	rig := filepath.Dir(home)
	if pwd := env["PWD"]; pwd != "" && pwd != filepath.Join(rig, "work") {
		t.Errorf("PWD = %q, want the rig's working directory", pwd)
	}
	// Bash contributes these variables even when started with env -i.
	for _, name := range []string{"PWD", "SHLVL", "_"} {
		delete(env, name)
	}
	want := map[string]string{
		"HOME": home, "PATH": filepath.Join(rig, "bin") + ":/usr/bin:/bin",
		"TERM": "xterm-256color", "LANG": "C.UTF-8", "NO_COLOR": "1",
	}
	if !maps.Equal(env, want) {
		t.Errorf("demo environment = %q, want %q", env, want)
	}
	checkDemoScratchEmpty(t, tmp)
}

func parseDemoEnv(t *testing.T, dump string) map[string]string {
	t.Helper()
	env := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSuffix(dump, "\n"), "\n") {
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("invalid env line %q", line)
		}
		env[name] = value
	}
	return env
}

func checkDemoScratchEmpty(t *testing.T, tmp string) {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("leftover scratch entries in %s: %v", tmp, entries)
	}
}

// Only the named tools are visible to the script. The fixture can exercise
// fallback behavior even on a machine with fab or VHS installed.
func demoPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"bash", "cat", "chmod", "dirname", "env", "git", "go", "ln",
		"mkdir", "mktemp", "mv", "rm", "sed", "tail", "tr", "wc", "timeout", "gtimeout"} {
		binary, err := exec.LookPath(name)
		if err != nil {
			if name == "timeout" || name == "gtimeout" {
				continue
			}
			t.Fatal(err)
		}
		if err := os.Symlink(binary, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func commitDemo(t *testing.T, root string) string {
	t.Helper()
	demoGit(t, root, "add", "src")
	demoGit(t, root, "-c", "user.name=Demo Test", "-c", "user.email=demo@example.com", "commit",
		"--no-gpg-sign", "-m", "base")
	return demoGit(t, root, "rev-parse", "--short", "HEAD")
}

func TestDemoBefore(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
	main := filepath.Join(root, "src", "cmd", "gig", "main.go")
	writeFile(t, main, strings.Replace(demoFixtureMain, "fixture gig", "A", 1))
	sha := commitDemo(t, root)
	demoGit(t, root, "checkout", "-b", "change")
	writeFile(t, main, strings.Replace(demoFixtureMain, "fixture gig", "B", 1))

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"explicit", []string{"x", "--before", "HEAD"}},
		{"default", []string{"x", "--before"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runDemo(t, root, opts{}, tc.args...)
			if r.exit != 0 {
				t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
			}
			requireDemoText(t, r.stdout,
				"### Before ("+sha+")\n\n```console\n$ gig\nA\n[exit 0]",
				"### After (working tree)\n\n```console\n$ gig\nB\n[exit 0]",
			)
			requireDemoText(t, readFile(t, filepath.Join(root, ".demo", "x-before.md")), "$ gig\nA\n[exit 0]")
			checkDemoWorktrees(t, root)
		})
	}
}

func checkDemoWorktrees(t *testing.T, root string) {
	t.Helper()
	list := demoGit(t, root, "worktree", "list")
	if strings.Contains(list, "\n") {
		t.Errorf("leftover demo worktree:\n%s", list)
	}
}

func TestDemoBeforeBuildFailure(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
	main := filepath.Join(root, "src", "cmd", "gig", "main.go")
	writeFile(t, main, "package main\nfunc incomplete(")
	commitDemo(t, root)
	writeFile(t, main, demoFixtureMain)

	tmp := t.TempDir()
	r := runDemo(t, root, opts{env: []string{"TMPDIR=" + tmp}}, "x", "--before", "HEAD")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "Before was not produced", "build failed",
		"### After (working tree)", "fixture gig\n[exit 0]")
	checkDemoWorktrees(t, root)
	checkDemoScratchEmpty(t, tmp)
}

func TestDemoBeforeRejectsOptionAsRef(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
	r := runDemo(t, root, opts{}, "x", "--before", "-HEAD")
	if r.exit != toolkit.ExitInvalidArgs || r.stdout != "" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
	}
	requireDemoText(t, r.stderr, "Usage:", "ref must not start with")
}

// demoDiagnostics are stderr-only lines. The stdout report never carries them.
var demoDiagnostics = []string{"Missing recording prerequisite", "brew install", "Building gig",
	"Could not record", "Could not build", "VHS output"}

func requireNoDemoDiagnostics(t *testing.T, stdout string) {
	t.Helper()
	for _, diagnostic := range demoDiagnostics {
		if strings.Contains(stdout, diagnostic) {
			t.Errorf("diagnostic %q reached stdout:\n%s", diagnostic, stdout)
		}
	}
}

func requireNoDemoGIF(t *testing.T, root, name string) {
	t.Helper()
	for _, pass := range []string{"before", "after"} {
		if _, err := os.Stat(filepath.Join(root, ".demo", name+"-"+pass+".gif")); !os.IsNotExist(err) {
			t.Errorf("unexpected %s GIF or stat error: %v", pass, err)
		}
	}
}

func TestDemoMissingRecordingTools(t *testing.T) {
	root := demoFixture(t, map[string]string{
		"menu.tape": "Type \"gig\"\nEnter\n",
		"both.tape": "Type \"gig\"\nEnter\n",
		"both.demo": "gig\n",
	})
	sha := commitDemo(t, root)
	const missing = "the recording tools are missing (vhs, ttyd, ffmpeg)."
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"menu", []string{"menu"}, []string{
			"Before was not produced. Use --before",
			"After was not produced: " + missing,
		}},
		{"both", []string{"both"}, []string{
			"### After (working tree)", "$ gig\nfixture gig\n[exit 0]",
			"After evidence is incomplete: " + missing,
		}},
		{"menu before", []string{"menu", "--before", "HEAD"}, []string{
			"Before was not produced: " + missing,
			"After was not produced: " + missing,
		}},
		{"both before", []string{"both", "--before", "HEAD"}, []string{
			"### Before (" + sha + ")", "Before evidence is incomplete: " + missing,
			"### After (working tree)", "After evidence is incomplete: " + missing,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			r := runDemo(t, root, opts{env: []string{"TMPDIR=" + tmp}}, tc.args...)
			if r.exit != 1 {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
			}
			requireDemoText(t, r.stderr, "vhs", "ttyd", "ffmpeg", "brew install vhs", "author")
			requireDemoText(t, r.stdout, tc.want...)
			requireNoDemoDiagnostics(t, r.stdout)
			if strings.Contains(r.stdout, "gh pr edit") {
				t.Errorf("attach line without recordings:\n%s", r.stdout)
			}
			requireNoDemoGIF(t, root, tc.args[0])
			checkDemoWorktrees(t, root)
			checkDemoScratchEmpty(t, tmp)
		})
	}
}

func TestDemoRecordingFailure(t *testing.T) {
	root := demoFixture(t, map[string]string{
		"menu.tape": "Type \"gig\"\nEnter\n",
		"both.tape": "Type \"gig\"\nEnter\n",
		"both.demo": "gig\n",
	})
	commitDemo(t, root)
	path := fakeRecordingPath(t)
	writeFile(t, filepath.Join(path, "vhs"), "#!/bin/sh\necho 'VHS output: render failed' >&2\nexit 1\n")
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"menu before", []string{"menu", "--before", "HEAD"}, []string{
			"Before was not produced: the base recording failed.",
			"After was not produced: the recording failed.",
		}},
		{"both", []string{"both"}, []string{
			"### After (working tree)", "$ gig\nfixture gig\n[exit 0]",
			"After evidence is incomplete: the recording failed.",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runDemo(t, root, opts{env: []string{"PATH=" + path}}, tc.args...)
			if r.exit != 1 {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
			}
			requireDemoText(t, r.stderr, "VHS output: render failed", "Could not record")
			requireDemoText(t, r.stdout, tc.want...)
			requireNoDemoDiagnostics(t, r.stdout)
			if strings.Contains(r.stdout, "gh pr edit") {
				t.Errorf("attach line names a GIF that was not produced:\n%s", r.stdout)
			}
			requireNoDemoGIF(t, root, tc.args[0])
			checkDemoWorktrees(t, root)
		})
	}
}

func TestDemoAfterBuildFailure(t *testing.T) {
	root := demoFixture(t, map[string]string{"x.demo": "gig\n", "menu.tape": "Type \"gig\"\nEnter\n"})
	sha := commitDemo(t, root)
	writeFile(t, filepath.Join(root, "src", "cmd", "gig", "main.go"), "package main\nfunc incomplete(")

	t.Run("transcript", func(t *testing.T) {
		tmp := t.TempDir()
		r := runDemo(t, root, opts{env: []string{"TMPDIR=" + tmp}}, "x", "--before", "HEAD")
		if r.exit != 1 {
			t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
		}
		requireDemoText(t, r.stderr, "Could not build the working tree.")
		requireDemoText(t, r.stdout, ".demo/x-before.md", "### Before ("+sha+")\n\n```console\n$ gig\nfixture gig\n[exit 0]",
			"After was not produced: the working-tree build failed.")
		requireNoDemoDiagnostics(t, r.stdout)
		if strings.Contains(r.stdout, "### After") {
			t.Errorf("After section without After evidence:\n%s", r.stdout)
		}
		checkDemoWorktrees(t, root)
		checkDemoScratchEmpty(t, tmp)
	})

	// The Before recording still runs when only the working tree is broken.
	t.Run("recording", func(t *testing.T) {
		r := runDemo(t, root, opts{env: []string{"PATH=" + fakeRecordingPath(t)}}, "menu", "--before", "HEAD")
		if r.exit != 1 {
			t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
		}
		requireDemoText(t, r.stdout, "### Before ("+sha+")", "![menu before](./.demo/menu-before.gif)",
			"After was not produced: the working-tree build failed.",
			"gh pr edit --attach ./.demo/menu-before.gif\n")
		requireNoDemoDiagnostics(t, r.stdout)
		if strings.Contains(r.stdout, "menu-after.gif") {
			t.Errorf("report names an After GIF that was not produced:\n%s", r.stdout)
		}
		checkDemoWorktrees(t, root)
	})
}

func TestDemoSetupFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason string
		setup  func(t *testing.T, root string) []string
	}{
		{"scratch", "the scratch directory could not be created", func(t *testing.T, root string) []string {
			return []string{"TMPDIR=" + filepath.Join(t.TempDir(), "missing")}
		}},
		{"output", "the .demo output directory could not be created", func(t *testing.T, root string) []string {
			writeFile(t, filepath.Join(root, ".demo"), "not a directory\n")
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := demoFixture(t, map[string]string{"x.demo": "gig\n"})
			commitDemo(t, root)
			r := runDemo(t, root, opts{env: tc.setup(t, root)}, "x", "--before", "HEAD")
			if r.exit != 1 {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", r.exit, r.stdout, r.stderr)
			}
			if strings.TrimSpace(r.stderr) == "" {
				t.Error("the filesystem diagnostic is missing from stderr")
			}
			requireDemoText(t, r.stdout, "Before was not produced: "+tc.reason+".",
				"After was not produced: "+tc.reason+".")
			requireNoDemoDiagnostics(t, r.stdout)
			checkDemoWorktrees(t, root)
		})
	}
}

func fakeRecordingPath(t *testing.T) string {
	t.Helper()
	path := demoPath(t)
	const fakeVHS = `#!/bin/bash
set -eu
output=$(sed -n 's/^Output //p' "$1")
env > "$output.env"
mkdir -p "$HOME/.cache/rod"
printf '%s\n' "$HOME" > "$HOME/.cache/rod/${output##*/}.marker"
# Keep a copy for the test, and use its own content as the nonempty GIF fixture.
cat "$1" > "$output"
`
	for _, tool := range []string{"vhs", "ttyd", "ffmpeg"} {
		script := "#!/bin/sh\nexit 0\n"
		if tool == "vhs" {
			script = fakeVHS
		}
		file := writeFile(t, filepath.Join(path, tool), script)
		if err := os.Chmod(file, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestDemoRecording(t *testing.T) {
	root := demoFixture(t, map[string]string{"menu.tape": "Type \"gig\"\nEnter\n"})
	sha := commitDemo(t, root)
	o := opts{env: []string{"PATH=" + fakeRecordingPath(t), "FAKE_API_KEY=caller-env-sentinel"}}

	r := runDemo(t, root, o, "menu")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "### After (working tree)", "![menu after](./.demo/menu-after.gif)",
		"gh pr edit --attach ./.demo/menu-after.gif\n")
	tape := readFile(t, filepath.Join(root, ".demo", "menu-after.gif"))
	requireDemoText(t, tape, "Output .demo/menu-after.gif\n", "Hide\nType ", "export HOME=",
		"PATH=", "/bin:/usr/bin:/bin", "PS1='$ '", "clear", "Show\nSource docs/demos/menu.tape")
	if strings.Contains(tape, "caller-env-sentinel") {
		t.Error("the wrapper includes the caller's environment")
	}

	r = runDemo(t, root, o, "menu", "--before", "HEAD")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "### Before ("+sha+")", "![menu before](./.demo/menu-before.gif)",
		"![menu after](./.demo/menu-after.gif)",
		"gh pr edit --attach ./.demo/menu-before.gif --attach ./.demo/menu-after.gif\n")
	requireDemoText(t, readFile(t, filepath.Join(root, ".demo", "menu-before.gif")), "Output .demo/menu-before.gif\n")
	checkDemoWorktrees(t, root)
}

func TestDemoRecordingEnvironment(t *testing.T) {
	root := demoFixture(t, map[string]string{"menu.tape": "Type \"gig\"\nEnter\n"})
	tmp := t.TempDir()
	r := runDemo(t, root, opts{env: []string{
		"PATH=" + fakeRecordingPath(t), "TMPDIR=" + tmp,
		"NO_COLOR=1", "FAKE_API_KEY=caller-env-sentinel", "OLDPWD=/caller/path",
	}}, "menu")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	output := filepath.Join(root, ".demo", "menu-after.gif")
	env := parseDemoEnv(t, readFile(t, output+".env"))
	if home := env["HOME"]; !strings.HasPrefix(home, tmp+string(os.PathSeparator)) || filepath.Base(home) != "home" {
		t.Errorf("VHS HOME = %q, want a rig home under %s", home, tmp)
	}
	for _, name := range []string{"NO_COLOR", "FAKE_API_KEY", "OLDPWD"} {
		if _, present := env[name]; present {
			t.Errorf("VHS inherited %s", name)
		}
	}
	requireDemoText(t, readFile(t, output), `cd "${HOME%/home}/work" && unset OLDPWD && clear`)
}

func TestDemoPersistentBrowserCache(t *testing.T) {
	root := demoFixture(t, map[string]string{
		"menu.tape": "Type \"gig\"\nEnter\n",
		"x.demo":    "gig\n",
	})
	commitDemo(t, root)
	cache := filepath.Join(t.TempDir(), "cache home")
	mkdir(t, cache)
	o := opts{env: []string{"PATH=" + fakeRecordingPath(t), "XDG_CACHE_HOME=" + cache}}
	r := runDemo(t, root, o, "x")
	if r.exit != 0 {
		t.Fatalf("transcript exit = %d, stderr = %s", r.exit, r.stderr)
	}
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("transcript created browser cache entries: %v", entries)
	}

	r = runDemo(t, root, o, "menu", "--before", "HEAD")
	if r.exit != 0 {
		t.Fatalf("recording exit = %d, stderr = %s", r.exit, r.stderr)
	}
	for _, pass := range []string{"before", "after"} {
		marker := filepath.Join(cache, "rod", "menu-"+pass+".gif.marker")
		home := strings.TrimSpace(readFile(t, marker))
		if filepath.Base(home) != "home" || filepath.Base(filepath.Dir(home)) != pass {
			t.Errorf("%s marker contains %q, want the %s rig's home", marker, home, pass)
		}
	}
}

func preserveDemoTranscript(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, ".demo")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Cleanup(func() {
			if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
				t.Error(err)
			}
		})
	} else if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "roster-after.md")
	previous, err := os.ReadFile(file)
	switch {
	case err == nil:
		t.Cleanup(func() {
			if err := os.WriteFile(file, previous, 0o644); err != nil {
				t.Error(err)
			}
		})
	case os.IsNotExist(err):
		t.Cleanup(func() {
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
				t.Error(err)
			}
		})
	default:
		t.Fatal(err)
	}
}

func TestDemoSeedRoster(t *testing.T) {
	root := demoRepoRoot(t)
	preserveDemoTranscript(t, root)
	r := runDemo(t, root, opts{}, "roster")
	if r.exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", r.exit, r.stderr)
	}
	requireDemoText(t, r.stdout, "### After (working tree)", "$ gig who worker\n",
		"$ gig who --all\nROLE", "MODEL", "EFFORT", "\nworker ", "\nreview ", "$ gig clis\n")
	_, usage, found := strings.Cut(r.stdout, "$ gig who --all worker\n")
	if !found {
		t.Fatalf("usage example is missing from:\n%s", r.stdout)
	}
	requireDemoText(t, usage, "[stderr]\n", "[exit 2]")
}
