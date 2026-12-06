package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestShorthand_MatchesStart(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts("GIG_FAKE_EXIT=7")
	got := runEnv(t, o, "review")
	if got.exit != 7 {
		t.Fatalf("gig review = %+v, want the agent's exit 7", got)
	}
	argv, pwd := f.argv(), f.read("pwd")
	if want := runEnv(t, o, "start", "review"); got != want {
		t.Errorf("gig review = %+v, gig start review = %+v", got, want)
	}
	f.wantArgv(argv...)
	if want := f.read("pwd"); pwd != want {
		t.Errorf("gig review ran in %q, gig start review ran in %q", pwd, want)
	}
}

func TestShorthand_ShippedRoles(t *testing.T) {
	for _, role := range shippedRoleNames {
		t.Run(role, func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			if got := runEnv(t, f.opts(), role); got != (result{stdout: "out", stderr: "err"}) || !f.ran() {
				t.Errorf("gig %s = %+v, want the agent's output and exit 0", role, got)
			}
		})
	}
}

func TestShorthand_FlagsAndPassthrough(t *testing.T) {
	for _, args := range [][]string{
		{"review", "--cli", "codex", "--", "--resume"},
		{"--cli", "codex", "review", "--", "--resume"},
		{"review", "-c", "codex", "--", "--resume"},
		{"-c", "codex", "review", "--", "--resume"},
		{"-ccodex", "review", "--", "--resume"},
		{"-c=codex", "review", "--", "--resume"},
		{"--json", "review", "--cli", "codex", "--", "--resume"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			f := newFake(t)
			f.agent("codex")
			if got := runEnv(t, f.opts(), args...); got != (result{stdout: "out", stderr: "err"}) {
				t.Fatalf("gig %v = %+v, want the agent's output and exit 0", args, got)
			}
			f.wantArgv("--dangerously-bypass-approvals-and-sandbox", "-m", "gpt-5.6-sol", "-c", "model_reasoning_effort=xhigh", "--resume")
		})
	}
}

func TestShorthand_RegisteredRole(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts()
	roleOK(t, o, "add", "triage", "--by", "t")
	got := runEnv(t, o, "triage")
	if got != (result{stdout: "out", stderr: "err"}) {
		t.Fatalf("gig triage = %+v, want the agent's output and exit 0", got)
	}
	argv := f.argv()
	if want := runEnv(t, o, "start", "triage"); got != want {
		t.Errorf("gig triage = %+v, gig start triage = %+v", got, want)
	}
	f.wantArgv(argv...)
}

func TestShorthand_JSONFailureMatchesStart(t *testing.T) {
	f := newFake(t)
	writeCLI(t, f.home, "ghost", "description: not installed\nstart: [gig-test-no-such-bin]\n")
	o := f.opts()
	want := runEnv(t, o, "start", "review", "--cli", "ghost", "--json")
	if code, _ := errorEnvelope(t, want); want.exit != 1 || code != "operational" {
		t.Fatalf("gig start review = %+v, want an operational error", want)
	}
	if got := runEnv(t, o, "review", "--cli", "ghost", "--json"); got != want {
		t.Errorf("gig review = %+v, gig start review = %+v", got, want)
	}
}

func TestShorthand_StdinGoesToInteractiveAgent(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts()
	o.stdin = "hi\n"
	got := runEnv(t, o, "fast")
	if got != (result{stdout: "out", stderr: "err"}) {
		t.Fatalf("gig fast = %+v, want the agent's output and exit 0", got)
	}
	if stdin := f.read("stdin"); stdin != o.stdin {
		t.Errorf("agent stdin = %q, want %q", stdin, o.stdin)
	}
	argv := f.argv()
	if want := runEnv(t, o, "start", "fast"); got != want {
		t.Errorf("gig fast = %+v, gig start fast = %+v", got, want)
	}
	f.wantArgv(argv...)
}

func TestShorthand_CommandsWinOverRegisteredRoles(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	m := newModelsEnv(t)
	o := f.opts()
	o.path += string(os.PathListSeparator) + m.tools
	writeRoles(t, f.home, "t", "roles: {models: {}, help: {}, completion: {}, __complete: {}, __completeNoDesc: {}}\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"models"}, "CLI"},
		{[]string{"help"}, "Usage:"},
		{[]string{"completion", "zsh"}, "#compdef gig"},
		{[]string{"__complete", ""}, "\n:"},
		{[]string{"__completeNoDesc", ""}, "\n:"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			if got := runEnv(t, o, tc.args...); got.exit != 0 || !strings.Contains(got.stdout, tc.want) {
				t.Errorf("gig %v = %+v, want exit 0 and stdout containing %q", tc.args, got, tc.want)
			}
			f.wantNotRun()
		})
	}
	if got := runEnv(t, o, "start", "models"); got != (result{stdout: "out", stderr: "err"}) || !f.ran() {
		t.Errorf("gig start models = %+v, want the agent's output and exit 0", got)
	}
}

func TestShorthand_LeavesCompletionRequestsAlone(t *testing.T) {
	for _, command := range []string{"__complete", "__completeNoDesc"} {
		t.Run(command, func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			got := runEnv(t, f.opts(), "--version", "review", command, "")
			if got.exit != 0 || !strings.HasSuffix("\n"+got.stdout, "\n:4\n") {
				t.Errorf("gig --version review %s returned %+v, want exit 0 and completion directive :4", command, got)
			}
			f.wantNotRun()
		})
	}
}

func TestShorthand_HelpAndVersion(t *testing.T) {
	for _, tc := range []struct{ args, equivalent []string }{
		{[]string{"sesion", "--help"}, []string{"--help"}},
		{[]string{"sesion", "--version"}, []string{"--version"}},
		{[]string{"review", "--help"}, []string{"start", "--help"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			o := f.opts()
			want := runEnv(t, o, tc.equivalent...)
			if want.exit != 0 || want.stderr != "" || want.stdout == "" {
				t.Fatalf("gig %v returned %+v, want help or version output and exit 0", tc.equivalent, want)
			}
			if got := runEnv(t, o, tc.args...); got != want {
				t.Errorf("gig %v returned %+v, want the same result as gig %v: %+v", tc.args, got, tc.equivalent, want)
			}
			f.wantNotRun()
		})
	}
}

func TestShorthand_LeavesCommandFlagValuesAlone(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		tool, about string
	}{
		{[]string{"--by", "review", "role", "add", "widget"}, "review", ""},
		{[]string{"--about", "review", "role", "add", "widget", "--by", "t"}, "t", "review"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			o := f.opts()
			got := runEnv(t, o, tc.args...)
			if got.exit != 0 || got.stderr != "" || !strings.HasPrefix(got.stdout, `registered role "widget" for `) {
				t.Fatalf("gig %v = %+v, want successful registration", tc.args, got)
			}
			list := roleList(t, o)
			entry := list[len(list)-1]
			if entry.Name != "widget" || len(entry.By) != 1 || entry.By[0] != tc.tool || entry.About != tc.about {
				t.Errorf("role = %+v, want widget registered by %q with about %q", entry, tc.tool, tc.about)
			}
			f.wantNotRun()
		})
	}
}

func TestShorthand_LeavesUnknownRoleToResolvedStart(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts("GIG_FAKE_EXIT=7")
	got := runEnv(t, o, "--json", "typo", "start")
	if got.exit != 7 || got.stdout != "out" || !f.ran() {
		t.Fatalf("gig --json typo start = %+v, want the agent's output and exit 7", got)
	}
	argv := f.argv()
	if want := runEnv(t, o, "start", "--json", "typo"); got != want {
		t.Errorf("gig --json typo start = %+v, gig start --json typo = %+v", got, want)
	}
	f.wantArgv(argv...)
}

func TestShorthand_NoHome(t *testing.T) {
	o := opts{noHome: true}
	want := runEnv(t, o, "start", "review")
	if want.exit != 1 || want.stdout != "" || !strings.Contains(want.stderr, "$HOME") {
		t.Fatalf("gig start review = %+v, want a $HOME error", want)
	}
	if got := runEnv(t, o, "review"); got != want {
		t.Errorf("gig review = %+v, gig start review = %+v", got, want)
	}
	assertNameError(t, runEnv(t, o, "triage"), 2, "", `unknown command "triage" for "gig"`)
}

func TestShorthand_ReportsLoadingWarningOnce(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	path := writeRoles(t, f.home, "broken", "roles: [\n")
	got := runEnv(t, f.opts(), "review")
	if got.exit != 0 || got.stdout != "out" || !f.ran() ||
		strings.Count(got.stderr, "warning: skipping "+path+":") != 1 || !strings.HasSuffix(got.stderr, "\nerr") {
		t.Errorf("gig review = %+v, want one warning followed by the agent's output", got)
	}
}

func TestShorthand_RejectsExtraPositional(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	assertNameError(t, runEnv(t, f.opts(), "review", "extra"), 2, "",
		"accepts at most 1 arg(s) before --, received 2")
	f.wantNotRun()
}

func TestShorthand_UnknownWordDoesNotStartAgent(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	assertNameError(t, runEnv(t, f.opts(), "triage"), 2, "", `unknown command "triage" for "gig"`)
	assertNameError(t, runEnv(t, f.opts(), "sesion"), 2, "",
		`unknown command "sesion" for "gig"; did you mean "session"?`)
	f.wantNotRun()
}

func TestShorthand_UnknownWordReportsLoadingWarningFirst(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	path := writeRoles(t, f.home, "broken", "roles: [\n")
	const message = `unknown command "triage" for "gig"`
	for _, args := range [][]string{{"triage"}, {"triage", "--json"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			got := runEnv(t, f.opts(), args...)
			warning, rest, _ := strings.Cut(got.stderr, "\n")
			if got.exit != 2 || !strings.HasPrefix(warning, "warning: skipping "+path+":") || rest != "gig: "+message+"\n" {
				t.Errorf("gig %v = %+v, want a warning followed by the usage error", args, got)
			}
			if len(args) == 1 {
				if got.stdout != "" {
					t.Errorf("stdout = %q, want empty", got.stdout)
				}
			} else if code, text := errorEnvelope(t, got); code != "usage" || text != message {
				t.Errorf("envelope = (%q, %q), want (usage, %q)", code, text, message)
			}
		})
	}
	f.wantNotRun()
}

func TestShorthand_CommandSuggestionsUseKnownRoles(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	writeRoles(t, f.home, "t", "roles: {triage: {}, whx: {}, aession: {}, help-dump: {}}\n")
	for _, tc := range []struct{ name, message string }{
		{"triag", `unknown command "triag" for "gig"; did you mean "triage"?`},
		{"wh", `unknown command "wh" for "gig"; did you mean "who"?`},
		{"bession", `unknown command "bession" for "gig"; did you mean "session"?`},
		{"help-dum", `unknown command "help-dum" for "gig"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertNameError(t, runEnv(t, f.opts(), tc.name), 2, "", tc.message)
		})
	}
	f.wantNotRun()
}

// R5: an effective alias starts the same agent as its role.
func TestShorthand_AliasMatchesItsRole(t *testing.T) {
	for _, alias := range []string{"quick", "research", "think"} {
		t.Run(alias, func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			o := f.opts()
			if alias == "quick" {
				shorthandAliasEquals(t, f, o, []string{alias}, []string{"start", "fast"})
			} else {
				shorthandAliasEquals(t, f, o, []string{alias}, []string{"start", "session"})
			}
		})
	}
}

// R5: flags may come before or after the alias and -- is preserved.
func TestShorthand_AliasWithFlagsAndPassthrough(t *testing.T) {
	for _, tc := range []struct {
		alias, start []string
	}{
		{[]string{"quick", "--cli", "codex"}, []string{"start", "fast", "--cli", "codex"}},
		{[]string{"--cli", "codex", "quick"}, []string{"start", "fast", "--cli", "codex"}},
		{[]string{"-c", "codex", "think", "--", "--foo"}, []string{"start", "session", "-c", "codex", "--", "--foo"}},
		{[]string{"-c=codex", "research", "--", "--foo"}, []string{"start", "session", "-c=codex", "--", "--foo"}},
		{[]string{"--json", "quick", "-c", "codex", "--", "--foo"}, []string{"start", "--json", "fast", "-c", "codex", "--", "--foo"}},
	} {
		t.Run(strings.Join(tc.alias, " "), func(t *testing.T) {
			f := newFake(t)
			f.agent("codex")
			shorthandAliasEquals(t, f, f.opts(), tc.alias, tc.start)
		})
	}
}

// R5: a completion request expands the alias and completes start's flags.
func TestShorthand_AliasCompletionRequest(t *testing.T) {
	o := opts{home: t.TempDir(), env: []string{"PATH=" + t.TempDir()}}
	for _, request := range []string{"__complete", "__completeNoDesc"} {
		t.Run(request, func(t *testing.T) {
			names, directive, r := completion(t, o, request, "quick", "-c", "")
			if directive != ":4" || r.exit != 0 {
				t.Fatalf("directive %q, exit %d, stderr %q", directive, r.exit, r.stderr)
			}
			for _, want := range []string{"claude", "codex"} {
				if !slices.Contains(names, want) {
					t.Errorf("candidates %q lack %q; the alias must expand to start's CLI override", names, want)
				}
			}
		})
	}
}

// R3: a known role of the same name wins over the shipped alias.
func TestShorthand_RoleWinsOverAlias(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts()
	roleOK(t, o, "add", "quick", "--by", "t")
	shorthandAliasEquals(t, f, o, []string{"quick"}, []string{"start", "quick"})
}

// R3: a tool-registered role that shadows a shipped alias works with no
// warning, and resolves as the registered role (the worker fallback), not as
// the alias's target (session).
func TestShorthand_RegisteredRoleShadowsAliasSilently(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	o := f.opts()
	roleOK(t, o, "add", "research", "--by", "t")
	got := runEnv(t, o, "research")
	if got != (result{stdout: "out", stderr: "err"}) {
		t.Fatalf("gig research = %+v, want the registered role and no warning", got)
	}
	gotArgv := f.read("argv")
	if r := runEnv(t, o, "start", "research"); r.exit != 0 {
		t.Fatalf("gig start research: exit %d, stderr %q", r.exit, r.stderr)
	}
	if wantArgv := f.read("argv"); gotArgv != wantArgv {
		t.Errorf("gig research argv = %q, want the registered role's %q", gotArgv, wantArgv)
	}
	if r := runEnv(t, o, "start", "session"); r.exit != 0 {
		t.Fatalf("gig start session: exit %d, stderr %q", r.exit, r.stderr)
	}
	if f.read("argv") == gotArgv {
		t.Error("gig research resolved like the alias (session); the registered role must win")
	}
}

// shorthandAliasEquals runs both argument lists and requires the same result
// and the same agent argv.
func shorthandAliasEquals(t *testing.T, f *fakeEnv, o opts, aliasArgs, startArgs []string) {
	t.Helper()
	want := runEnv(t, o, startArgs...)
	wantArgv := f.read("argv")
	got := runEnv(t, o, aliasArgs...)
	gotArgv := f.read("argv")
	if got != want || gotArgv != wantArgv {
		t.Errorf("gig %v = %+v (argv %q), want gig %v = %+v (argv %q)", aliasArgs, got, gotArgv, startArgs, want, wantArgv)
	}
}

// R5/R11: a preset named like a Cobra command does not turn the word into an
// alias. The command wins even though Cobra installs help and completion only
// during Execute, after the shorthand rewrite.
func TestShorthand_CommandNamesWinOverAliasesWithPresets(t *testing.T) {
	for _, command := range []string{"help", "completion"} {
		t.Run(command, func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			o := f.opts()
			writePreset(t, o.home, command, "extends: claude\n")
			got := runEnv(t, o, "--json", "-p", command, "quick")
			if got.exit != 2 {
				t.Errorf("gig --json -p %s quick = %+v, want exit 2 before any alias expansion", command, got)
			}
			f.wantNotRun()
		})
	}
}
