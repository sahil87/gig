package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// A pi session id (a v7 UUID, as pi writes them) and a second one.
const (
	piID  = "01a263d2-6b76-7639-bb06-5646fe3c3a76"
	piID2 = "01a263d2-6b76-7639-bb06-5646fe3c3a77"
)

// writePiChat writes one pi session file: the header line pi writes first,
// then a content line the reader must never print.
func writePiChat(t *testing.T, sessions, dirName, id, cwd string) string {
	t.Helper()
	path := filepath.Join(sessions, dirName, "2026-12-11T06-37-44-182Z_"+id+".jsonl")
	return writeFile(t, path, fmt.Sprintf(
		"{\"type\":\"session\",\"version\":3,\"id\":%q,\"timestamp\":\"2026-12-11T06:37:44.182Z\",\"cwd\":%q}\n{\"type\":\"message\",\"content\":%q}\n",
		id, cwd, chatMarker))
}

// --- the shipped definition ---

func TestPi_ListedAmongTheShippedCLIs(t *testing.T) {
	env, _ := clisJSON(t, opts{})
	var found bool
	for _, e := range env.Result {
		if e.Name != "pi" {
			continue
		}
		found = true
		if e.Source != "shipped" || e.Description != "pi coding agent; uses its default model unless a preset names one" {
			t.Errorf("pi = %+v", e)
		}
	}
	if !found {
		t.Errorf("gig clis does not list pi: %v", names(env.Result))
	}
}

func TestPi_WhoDropsAnEmptyModelAndEffort(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args       []string
		start, run []string
	}{
		{"neither", nil, []string{"pi"}, []string{"pi", "-p"}},
		{"effort only", []string{"--effort", "low"}, []string{"pi", "--thinking", "low"}, []string{"pi", "-p", "--thinking", "low"}},
		{"both", []string{"--model", "google-vertex/gemini-3.8-flash", "--effort", "xhigh"},
			[]string{"pi", "--model", "google-vertex/gemini-3.8-flash", "--thinking", "xhigh"},
			[]string{"pi", "-p", "--model", "google-vertex/gemini-3.8-flash", "--thinking", "xhigh"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := whoJSON(t, opts{}, append([]string{"fast", "--cli", "pi"}, tc.args...)...)
			got := env.Result
			if got.CLI != "pi" || !reflect.DeepEqual(got.Command.Start, tc.start) || !reflect.DeepEqual(got.Command.Run, tc.run) {
				t.Errorf("cli %q start %v run %v, want start %v run %v", got.CLI, got.Command.Start, got.Command.Run, tc.start, tc.run)
			}
			if got.Command.Prompt != "stdin" || got.StartPrompt != "argument" || got.SkillPrefix != "/skill:" {
				t.Errorf("prompt %q start_prompt %q skill_prefix %q", got.Command.Prompt, got.StartPrompt, got.SkillPrefix)
			}
			if !got.Can.Run || got.Can.Native || !got.Can.Resume || !got.Can.Fork {
				t.Errorf("can = %+v, want run, resume and fork but not native", got.Can)
			}
			if want := []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}; !reflect.DeepEqual(got.Can.Effort, want) {
				t.Errorf("can.effort = %v", got.Can.Effort)
			}
		})
	}
}

func TestPi_ShipsNoRoleModels(t *testing.T) {
	env, _ := whoJSON(t, opts{}, "worker", "--cli", "pi")
	if env.Result.Model != "" || env.Result.Effort != "" {
		t.Errorf("model %q effort %q, want pi's own defaults (empty)", env.Result.Model, env.Result.Effort)
	}
}

func TestPi_EnvSetsOsc52Clipboard(t *testing.T) {
	wantEnv := map[string]string{"PI_CLIPBOARD_OSC52": "1"}
	who, _ := whoJSON(t, opts{}, "session", "--cli", "pi")
	if !reflect.DeepEqual(who.Result.Env, wantEnv) {
		t.Errorf("who env = %v, want %v", who.Result.Env, wantEnv)
	}
	show := clisShowJSON(t, opts{}, "pi")
	var showEnv map[string]string
	if err := json.Unmarshal(show["env"], &showEnv); err != nil {
		t.Fatalf("unmarshal clis show pi env: %v", err)
	}
	if !reflect.DeepEqual(showEnv, wantEnv) {
		t.Errorf("clis show pi env = %v, want %v", showEnv, wantEnv)
	}
	for _, cmd := range []string{"start", "run"} {
		t.Run(cmd, func(t *testing.T) {
			f := newFake(t)
			f.agent("pi")
			o := f.opts("GIG_FAKE_ENVS=PI_CLIPBOARD_OSC52")
			if r := runEnv(t, o, cmd, "--cli", "pi"); r.exit != 0 {
				t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
			}
			if got, want := f.read("env"), "PI_CLIPBOARD_OSC52=1\n"; got != want {
				t.Errorf("agent env = %q, want %q", got, want)
			}
		})
	}
}

func TestPi_ProcessFacts(t *testing.T) {
	got := processOf(t, clisShowJSON(t, opts{}, "pi"))
	want := processView{Binary: "pi", Comm: []string{"pi"}, Version: []string{"pi", "--version"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("process = %+v, want %+v", got, want)
	}
}

func TestPi_ScreenFactsAndShippedLayouts(t *testing.T) {
	var show struct {
		Result struct {
			Screen struct {
				Layouts []struct {
					Frame         string `json:"frame"`
					Glyph         string `json:"glyph"`
					Indent        int    `json:"indent"`
					WrapMargin    int    `json:"wrap_margin"`
					StatusTop     bool   `json:"status_top"`
					ScrollBorders bool   `json:"scroll_borders"`
				} `json:"layouts"`
				PasteChips []string `json:"paste_chips"`
			} `json:"screen"`
		} `json:"result"`
	}
	r := runEnv(t, opts{}, "clis", "show", "pi", "--json")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if err := json.Unmarshal([]byte(r.stdout), &show); err != nil {
		t.Fatal(err)
	}
	if want := []string{`\[paste#\d+(?:\+\d+lines?|chars?)\]`}; !reflect.DeepEqual(show.Result.Screen.PasteChips, want) {
		t.Errorf("pi paste_chips = %v, want %v", show.Result.Screen.PasteChips, want)
	}
	if len(show.Result.Screen.Layouts) != 1 ||
		show.Result.Screen.Layouts[0].Frame != "divider" ||
		show.Result.Screen.Layouts[0].Glyph != "" ||
		show.Result.Screen.Layouts[0].WrapMargin != 1 ||
		!show.Result.Screen.Layouts[0].StatusTop ||
		!show.Result.Screen.Layouts[0].ScrollBorders {
		t.Errorf("pi layouts = %+v, want single divider layout with wrap_margin=1, status_top=true, scroll_borders=true", show.Result.Screen.Layouts)
	}

	var full struct {
		Result []struct {
			Name   string `json:"name"`
			Screen struct {
				Layouts []struct {
					Frame string `json:"frame"`
				} `json:"layouts"`
			} `json:"screen"`
		} `json:"result"`
	}
	rf := runEnv(t, opts{}, "clis", "--json", "--full")
	if rf.exit != 0 {
		t.Fatalf("exit %d, stderr %q", rf.exit, rf.stderr)
	}
	if err := json.Unmarshal([]byte(rf.stdout), &full); err != nil {
		t.Fatal(err)
	}
	for _, cli := range full.Result {
		if len(cli.Screen.Layouts) == 0 {
			t.Errorf("shipped CLI %q has no screen.layouts", cli.Name)
		}
	}
}

func TestPi_SkillDirs(t *testing.T) {
	env, r := skillsJSON(t, opts{}, "pi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	row := skillsRowOf(t, env, "pi")
	if row == nil {
		t.Fatalf("no pi row: %+v", env.Result)
	}
	home := ""
	if len(row.Dirs) == 2 {
		home = strings.TrimSuffix(row.Dirs[1], "/.agents/skills")
	}
	if want := []string{home + "/.pi/agent/skills", home + "/.agents/skills"}; !reflect.DeepEqual(row.Dirs, want) {
		t.Errorf("dirs = %v, want %v", row.Dirs, want)
	}
	if want := []string{".pi/skills", ".agents/skills"}; !reflect.DeepEqual(row.Project, want) {
		t.Errorf("project = %v, want %v", row.Project, want)
	}
	env, _ = skillsJSON(t, opts{env: []string{"PI_CODING_AGENT_DIR=/x/agent"}}, "pi")
	if row := skillsRowOf(t, env, "pi"); row == nil || row.Dirs[0] != "/x/agent/skills" {
		t.Errorf("PI_CODING_AGENT_DIR dirs = %+v", row)
	}
}

func TestPi_ResumeAndFork(t *testing.T) {
	for flag, want := range map[string][]string{
		"--resume": {"--session", piID},
		"--fork":   {"--fork", piID},
	} {
		env, r := whoJSON(t, opts{}, "worker", flag, "pi:"+piID)
		if r.exit != 0 || env.Result.CLI != "pi" || env.Result.Chat != "pi:"+piID {
			t.Fatalf("%s: cli %q chat %q", flag, env.Result.CLI, env.Result.Chat)
		}
		start := env.Result.Command.Start
		if n := len(start); n < 2 || !reflect.DeepEqual(start[n-2:], want) {
			t.Errorf("%s: start = %v, want it to end with %v", flag, start, want)
		}
	}
	// Only a UUID is a pi chat id.
	for _, ref := range []string{"pi:../x", "pi:not-a-uuid", "pi:" + piID + "x"} {
		r := runEnv(t, opts{}, "who", "--resume", ref)
		if r.exit != 2 {
			t.Errorf("--resume %s: exit %d, stderr %q; want 2", ref, r.exit, r.stderr)
		}
	}
}

// --- chats ---

func TestPiChatPath_Locates(t *testing.T) {
	home := t.TempDir()
	want := writePiChat(t, filepath.Join(home, ".pi", "agent", "sessions"), "--tmp-work--", piID, "/tmp/work")
	o := chatOpts(t, home)
	got, r := chatPathJSON(t, o, "pi:"+piID)
	if r.exit != 0 || got.Path != want || got.Kind != "file" || got.CLI != "pi" || got.Chat != "pi:"+piID {
		t.Errorf("exit %d, got %+v, want path %s", r.exit, got, want)
	}
	if strings.Contains(r.stdout+r.stderr, chatMarker) {
		t.Error("chat content reached the output (Constitution X)")
	}
	// The id compares case-insensitively.
	if got, r := chatPathJSON(t, o, "pi:"+strings.ToUpper(piID)); r.exit != 0 || got.Path != want {
		t.Errorf("upper-case id: exit %d, path %q", r.exit, got.Path)
	}
	human := runEnv(t, o, "chat", "path", "pi:"+piID)
	if human.exit != 0 || strings.TrimSpace(human.stdout) != want {
		t.Errorf("human form: exit %d, stdout %q", human.exit, human.stdout)
	}
}

func TestPiChatPath_Errors(t *testing.T) {
	home := t.TempDir()
	sessions := filepath.Join(home, ".pi", "agent", "sessions")
	writePiChat(t, sessions, "--tmp-work--", piID, "/tmp/work")
	// A file named for piID2 whose header says it is another chat is not piID2.
	liar := filepath.Join(sessions, "--tmp-work--", "2026-12-11T06-37-44-182Z_"+piID2+".jsonl")
	writeFile(t, liar, fmt.Sprintf("{\"type\":\"session\",\"id\":%q,\"cwd\":\"/x\"}\n", piID))
	o := chatOpts(t, home)
	for _, tc := range []struct {
		ref  string
		exit int
	}{
		{"pi:01a263d2-6b76-7639-bb06-5646fe3c3a00", 1}, // well-formed, not there
		{"pi:" + piID2, 1}, // header id differs from the filename
		{"pi:not-a-uuid", 2},
		{"pi:../x", 2},
		{"pi:-" + piID, 2},
	} {
		r := runEnv(t, o, "chat", "path", tc.ref)
		if r.exit != tc.exit || r.stdout != "" {
			t.Errorf("chat path %s: exit %d stdout %q stderr %q, want exit %d", tc.ref, r.exit, r.stdout, r.stderr, tc.exit)
		}
	}
	r := runEnv(t, o, "chat", "path", "pi:01a263d2-6b76-7639-bb06-5646fe3c3a00")
	if !strings.Contains(r.stderr, "chat pi:01a263d2-6b76-7639-bb06-5646fe3c3a00 not found") {
		t.Errorf("stderr = %q", r.stderr)
	}
}

func TestPiChatPath_StoreOverrides(t *testing.T) {
	home := t.TempDir()
	agentDir := t.TempDir()
	sessionDir := t.TempDir()
	inAgent := writePiChat(t, filepath.Join(agentDir, "sessions"), "--a--", piID, "/a")
	inSession := writePiChat(t, sessionDir, "--b--", piID2, "/b")
	writePiChat(t, filepath.Join(home, ".pi", "agent", "sessions"), "--h--", piID, "/h")

	// PI_CODING_AGENT_DIR moves the store to <dir>/sessions.
	o := chatOpts(t, home, "PI_CODING_AGENT_DIR="+agentDir)
	if got, r := chatPathJSON(t, o, "pi:"+piID); r.exit != 0 || got.Path != inAgent {
		t.Errorf("PI_CODING_AGENT_DIR: exit %d, path %q, want %q", r.exit, got.Path, inAgent)
	}
	// PI_CODING_AGENT_SESSION_DIR wins over it.
	o = chatOpts(t, home, "PI_CODING_AGENT_DIR="+agentDir, "PI_CODING_AGENT_SESSION_DIR="+sessionDir)
	if got, r := chatPathJSON(t, o, "pi:"+piID2); r.exit != 0 || got.Path != inSession {
		t.Errorf("PI_CODING_AGENT_SESSION_DIR: exit %d, path %q, want %q", r.exit, got.Path, inSession)
	}
	if r := runEnv(t, o, "chat", "path", "pi:"+piID); r.exit != 1 {
		t.Errorf("a chat in the agent dir must not be found when the session dir is set: exit %d", r.exit)
	}
}

func TestPiChatLS_NewestFirstWithHeaderCwd(t *testing.T) {
	home := t.TempDir()
	sessions := filepath.Join(home, ".pi", "agent", "sessions")
	older := writePiChat(t, sessions, "--home-demo-work--", piID, "/home/demo/work")
	newer := writePiChat(t, sessions, "--home-demo-other--", piID2, "/home/demo/other")
	now := time.Now()
	if err := os.Chtimes(older, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, now, now); err != nil {
		t.Fatal(err)
	}
	o := chatOpts(t, home)
	rows, _, r := chatLSJSON(t, o, "--cli", "pi")
	if r.exit != 0 || len(rows) != 2 {
		t.Fatalf("exit %d, rows %+v, stderr %q", r.exit, rows, r.stderr)
	}
	if rows[0].ID != piID2 || rows[1].ID != piID {
		t.Errorf("order = %s, %s; want newest first", rows[0].ID, rows[1].ID)
	}
	for _, row := range rows {
		if row.CLI != "pi" || row.Chat != "pi:"+row.ID || row.Live != nil {
			t.Errorf("row = %+v, want pi:<id> with live null", row)
		}
	}
	if rows[0].Cwd == nil || *rows[0].Cwd != "/home/demo/other" || rows[1].Cwd == nil || *rows[1].Cwd != "/home/demo/work" {
		t.Errorf("cwds = %v, %v; want the header's cwd, not the directory name", rows[0].Cwd, rows[1].Cwd)
	}
	if strings.Contains(r.stdout+r.stderr, chatMarker) {
		t.Error("chat content reached the output (Constitution X)")
	}

	filtered, _, r := chatLSJSON(t, o, "--cli", "pi", "--cwd", "/home/demo/work")
	if r.exit != 0 || len(filtered) != 1 || filtered[0].ID != piID {
		t.Errorf("--cwd filter: exit %d, rows %+v", r.exit, filtered)
	}
	// The directory name is lossy and never decoded: a cwd that only matches
	// the directory name finds nothing.
	none, _, _ := chatLSJSON(t, o, "--cli", "pi", "--cwd", "/home/demo-work")
	if len(none) != 0 {
		t.Errorf("a cwd decoded from the directory name matched: %+v", none)
	}
}

func TestPiChatLS_SkipsFilesThatAreNotSessions(t *testing.T) {
	home := t.TempDir()
	sessions := filepath.Join(home, ".pi", "agent", "sessions")
	writePiChat(t, sessions, "--w--", piID, "/w")
	writeFile(t, filepath.Join(sessions, "--w--", "notes.txt"), chatMarker)
	writeFile(t, filepath.Join(sessions, "--w--", "2026-12-11T06-37-44-182Z_not-a-uuid.jsonl"), "{\"type\":\"session\",\"id\":\"not-a-uuid\"}\n")
	// A header that is not a session header describes nothing.
	writeFile(t, filepath.Join(sessions, "--w--", "2026-12-11T06-37-44-182Z_"+piID2+".jsonl"), "{\"type\":\"message\",\"id\":\""+piID2+"\"}\n")
	rows, _, r := chatLSJSON(t, chatOpts(t, home), "--cli", "pi")
	if r.exit != 0 || len(rows) != 1 || rows[0].ID != piID {
		t.Errorf("exit %d, rows %+v, want only %s", r.exit, rows, piID)
	}
}

// --- models ---

// piTable is what `pi --offline --list-models` printed on pi 1.9.0 (the rows
// are trimmed to three; one non-thinking row is added).
const piTable = `provider       model                               context  max-out  thinking  images
google-vertex  gemini-3.8-flash                    1.0M     65.5K    yes       yes
google-vertex  gemini-4-carbon                     1.0M     65.5K    yes       yes
google-vertex  gemini-plain                        131.1K   65.5K    no        no
`

func (m *modelsEnv) fakePi(table string) {
	m.t.Helper()
	m.script("pi", "printf '%s\\n' \"$*\" > "+filepath.Join(m.tools, "pi.args")+"\ncat <<'EOF'\n"+table+"EOF\n")
}

func TestPiModels_ReadsTheListModelsTable(t *testing.T) {
	m := newModelsEnv(t)
	m.fakePi(piTable)
	env, r := modelsJSON(t, m.opts(), "pi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	a := findAnswer(t, env, "pi")
	if a.Discovery != "pi" || a.From != "discovered" {
		t.Errorf("answer = %+v", a)
	}
	if got := modelIDs(a.Models); !reflect.DeepEqual(got, []string{"google-vertex/gemini-3.8-flash", "google-vertex/gemini-4-carbon", "google-vertex/gemini-plain"}) {
		t.Errorf("ids = %v", got)
	}
	levels := []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}
	if row := rowOf(a.Models, "google-vertex/gemini-4-carbon"); row == nil || !reflect.DeepEqual(row.Efforts, levels) || row.Source != "tool" {
		t.Errorf("thinking row = %+v, want the seven levels from the definition", row)
	}
	if row := rowOf(a.Models, "google-vertex/gemini-plain"); row == nil || !reflect.DeepEqual(row.Efforts, []string{"off"}) {
		t.Errorf("non-thinking row = %+v, want only off", row)
	}
	// --offline keeps pi from starting its network work (and is the only way
	// gig runs pi to discover).
	if got := strings.TrimSpace(readFile(t, filepath.Join(m.tools, "pi.args"))); got != "--offline --list-models" {
		t.Errorf("pi ran as %q, want --offline --list-models", got)
	}
}

func TestPiModels_DefaultFromSettings(t *testing.T) {
	m := newModelsEnv(t)
	m.fakePi(piTable)
	writeFile(t, filepath.Join(m.home, ".pi", "agent", "settings.json"),
		`{"defaultProvider":"google-vertex","defaultModel":"gemini-4-carbon","apiKey":"credential-must-not-leak"}`)
	env, r := modelsJSON(t, m.opts())
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	a := findAnswer(t, env, "pi")
	if row := rowOf(a.Models, "google-vertex/gemini-4-carbon"); row == nil || !row.Default {
		t.Errorf("default row = %+v", row)
	}
	if strings.Contains(r.stdout+r.stderr, "credential-must-not-leak") {
		t.Error("settings.json content reached the output (Constitution VII)")
	}
}

func TestPiModels_SettingsHonorTheAgentDirAndMissingKeysGiveNoDefault(t *testing.T) {
	m := newModelsEnv(t)
	m.fakePi(piTable)
	agent := t.TempDir()
	writeFile(t, filepath.Join(agent, "settings.json"), `{"defaultProvider":"google-vertex"}`)
	env, r := modelsJSON(t, m.opts("PI_CODING_AGENT_DIR="+agent), "pi")
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	for _, row := range findAnswer(t, env, "pi").Models {
		if row.Default {
			t.Errorf("%s is the default with only a provider set", row.ID)
		}
	}
	// A malformed file is no default and no failure.
	writeFile(t, filepath.Join(agent, "settings.json"), `{not json`)
	_, r = modelsJSON(t, m.opts("PI_CODING_AGENT_DIR="+agent), "pi", "--refresh")
	if r.exit != 0 || r.stderr != "" {
		t.Errorf("malformed settings: exit %d, stderr %q", r.exit, r.stderr)
	}
}

// pi ships no models, so a failed discovery leaves nothing to answer with: the
// failure is a warning on the CLI's own answer (the existing fail-open path) and
// the named form exits 1 only because no CLI answered.
func TestPiModels_FailureIsAWarningNotACrash(t *testing.T) {
	m := newModelsEnv(t)
	m.script("pi", "echo boom >&2\nexit 1\n")
	r := runEnv(t, m.opts(), "models", "pi")
	if r.exit != 1 || !strings.Contains(r.stderr, "warning: pi: model discovery failed") {
		t.Errorf("exit %d, stderr %q; want the discovery warning and no answer", r.exit, r.stderr)
	}
	// Every other CLI still answers.
	env, r := modelsJSON(t, m.opts())
	if r.exit != 0 {
		t.Fatalf("bare form: exit %d, stderr %q", r.exit, r.stderr)
	}
	if a := findAnswer(t, env, "pi"); a.From != "definition" || len(a.Models) != 0 {
		t.Errorf("pi = %+v, want the definition's (empty) answer", a)
	}
	if a := findAnswer(t, env, "codex"); a.From != "discovered" {
		t.Errorf("codex = %+v", a)
	}
}
