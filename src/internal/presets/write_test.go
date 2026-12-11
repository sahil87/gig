package presets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/envelope"
)

// editor loads an Editor over root and cwd, as the commands do.
func editor(t *testing.T, root, cwd string) *Editor {
	t.Helper()
	defs, err := clis.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return &Editor{Root: root, Presets: load(t, root, cwd), CLIs: defs}
}

func isUsage(err error) bool {
	var e *envelope.Error
	return errors.As(err, &e) && e.Code == envelope.CodeUsage
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPut_ValidationClassifiesUsageAndOperationalErrors(t *testing.T) {
	long := strings.Repeat("x", MaxModelLen+1)
	cases := []struct {
		name   string
		preset Preset
		usage  bool // exit 2; otherwise exit 1
		want   string
	}{
		{"unknown CLI", Preset{Roles: map[string]RolePick{"worker": {CLI: "nope"}}}, false, `unknown CLI "nope"`},
		{"unknown role", Preset{Roles: map[string]RolePick{"nonesuch": {CLI: "codex"}}}, false, "not a known role"},
		{"effort", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex", Effort: "ultra"}}}, false, `does not offer effort "ultra"`},
		{"model too long", Preset{Roles: map[string]RolePick{"worker": {Model: long}}}, true, "limit is 128"},
		{"model multi-line", Preset{Roles: map[string]RolePick{"worker": {Model: "a\nb"}}}, true, "one line"},
		{"missing parent", Preset{Extends: "ghost"}, false, `unknown preset "ghost"`},
		{"self cycle", Preset{Extends: "mine"}, false, "cycle"},
		{"bad extends name", Preset{Extends: "a/b"}, true, "not a valid preset name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ed := editor(t, t.TempDir(), t.TempDir())
			_, err := ed.Put("mine", c.preset)
			if err == nil || !strings.Contains(err.Error(), c.want) || isUsage(err) != c.usage {
				t.Errorf("err = %v (usage %v), want %q usage=%v", err, isUsage(err), c.want, c.usage)
			}
			if _, statErr := os.Stat(ed.userPath("mine")); statErr == nil {
				t.Error("a refused put must not write")
			}
		})
	}
	ed := editor(t, t.TempDir(), t.TempDir())
	if _, err := ed.Put("claude", Preset{}); err == nil || isUsage(err) {
		t.Errorf("shipped name: %v", err)
	}
	if _, err := ed.Put("bad/name", Preset{}); err == nil || !isUsage(err) {
		t.Errorf("bad name: %v", err)
	}
}

func TestPut_EffortIsCheckedAgainstTheEffectiveCLI(t *testing.T) {
	ed := editor(t, t.TempDir(), t.TempDir())
	ok := []Preset{
		{Roles: map[string]RolePick{"session": {Effort: "max"}}},                                // session defaults to claude
		{Roles: map[string]RolePick{"worker": {CLI: "kimi", Effort: "whatever"}}},               // kimi lists no efforts
		{Extends: "claude-codex-kimi", Roles: map[string]RolePick{"review": {Effort: "xhigh"}}}, // review follows the worker's codex
	}
	for i, p := range ok {
		if _, err := ed.Put("ok", p); err != nil {
			t.Errorf("case %d: %v", i, err)
		}
	}
	bad := []Preset{
		{Extends: "codex", Roles: map[string]RolePick{"worker": {Effort: "max"}}},
		{Roles: map[string]RolePick{"worker": {CLI: "codex"}, "review": {Effort: "max"}}},
	}
	for i, p := range bad {
		if _, err := ed.Put("bad", p); err == nil || !strings.Contains(err.Error(), "does not offer effort") {
			t.Errorf("case %d: err = %v", i, err)
		}
	}
}

func TestPut_ModelEffortLookup(t *testing.T) {
	for _, tc := range []struct {
		name               string
		preset             Preset
		noLookup, refused  bool
		wantCLI, wantModel string
	}{
		{"no lookup", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex", Model: "pin", Effort: "ultra"}}}, true, true, "", ""},
		{"pinned model", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex", Model: "pin", Effort: "ultra"}}}, false, false, "codex", "pin"},
		{"inherited model", Preset{Extends: "base", Roles: map[string]RolePick{"worker": {Effort: "ultra"}}}, false, false, "codex", "pin"},
		{"definition role", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex"}, "review": {Effort: "ultra"}}}, false, false, "codex", "gpt-5.6-sol"},
		{"parent role", Preset{Roles: map[string]RolePick{"worker": {CLI: "custom"}, "review": {Effort: "ultra"}}}, false, false, "custom", "parent-model"},
		{"own role with no model", Preset{Roles: map[string]RolePick{"worker": {CLI: "custom"}, "fast": {Effort: "ultra"}}}, false, true, "", ""},
		{"listed effort", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex", Effort: "high"}}}, false, false, "", ""},
		{"empty list", Preset{Roles: map[string]RolePick{"worker": {CLI: "kimi", Effort: "ultra"}}}, false, false, "", ""},
		{"no definition", Preset{Extends: "missing-cli", Roles: map[string]RolePick{"worker": {Effort: "ultra"}}}, false, false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "presets", "base.yaml"), "roles:\n  worker: {cli: codex, model: pin}\n")
			writeFile(t, filepath.Join(root, "presets", "missing-cli.yaml"), "roles:\n  worker: {cli: missing}\n")
			writeFile(t, filepath.Join(root, "clis", "custom.yaml"), `description: test CLI with a worker model
start: [custom, --effort, "{effort}"]
can: {effort: [low]}
roles:
  worker: {model: parent-model}
  fast: {effort: low}
`)
			ed := editor(t, root, t.TempDir())
			calls := 0
			if !tc.noLookup {
				ed.ModelEfforts = func(def *clis.Definition, model string) []string {
					calls++
					if def.Name != tc.wantCLI || model != tc.wantModel {
						t.Errorf("lookup = %s/%s, want %s/%s", def.Name, model, tc.wantCLI, tc.wantModel)
					}
					return []string{"ultra"}
				}
			}
			_, err := ed.Put("mine", tc.preset)
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), `does not offer effort "ultra"`) {
					t.Errorf("put = %v, want effort refusal", err)
				}
			} else if err != nil {
				t.Errorf("put: %v", err)
			}
			wantCalls := 0
			if tc.wantModel != "" {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Errorf("lookup calls = %d, want %d", calls, wantCalls)
			}
		})
	}
}

func TestPut_ChainAndDependents(t *testing.T) {
	root := t.TempDir()
	ed := editor(t, root, t.TempDir())
	prev := "claude"
	for _, n := range []string{"l2", "l3", "l4", "l5"} {
		if _, err := ed.Put(n, Preset{Extends: prev}); err != nil {
			t.Fatal(err)
		}
		prev = n
		ed = editor(t, root, t.TempDir()) // reload: the Editor reads a snapshot
	}
	if _, err := ed.Put("l6", Preset{Extends: "l5"}); err == nil || !strings.Contains(err.Error(), "longer than 5") {
		t.Errorf("sixth link: %v", err)
	}
	// Lengthening l2 would put its dependent l5 over the limit.
	_, err := ed.Put("l2", Preset{Extends: "claude-codex-kimi"})
	if err == nil || !strings.Contains(err.Error(), `preset "l5" would become unusable`) {
		t.Errorf("dependents: %v", err)
	}
	if _, err := ed.Put("l2", Preset{Extends: "l5"}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("cycle through a dependent: %v", err)
	}
}

func TestSetField_ShippedNameHintAndCreation(t *testing.T) {
	ed := editor(t, t.TempDir(), t.TempDir())
	if _, err := ed.SetField("claude", "worker.cli", "codex"); err == nil || !strings.Contains(err.Error(), "gig preset cp claude <new>") {
		t.Errorf("shipped: %v", err)
	}
	w, err := ed.SetField("x", "worker.cli", "codex")
	if err != nil || w.View.Roles["worker"].CLI != "codex" || w.View.Source != SourceUser || w.View.Default {
		t.Errorf("created: %+v, %v", w, err)
	}
	if got := read(t, ed.userPath("x")); got != "roles:\n  worker:\n    cli: codex\n" {
		t.Errorf("x.yaml = %q", got)
	}
	if _, err := ed.SetField("x", "worker.cli", ""); err == nil || !isUsage(err) {
		t.Errorf("empty value: %v", err)
	}
}

func TestMove_RepointsAndValidates(t *testing.T) {
	root := t.TempDir()
	ed := editor(t, root, t.TempDir())
	if _, err := ed.Put("base", Preset{Roles: map[string]RolePick{"worker": {CLI: "codex"}}}); err != nil {
		t.Fatal(err)
	}
	ed = editor(t, root, t.TempDir()) // the Editor reads a snapshot
	if _, err := ed.Put("kid", Preset{Extends: "base"}); err != nil {
		t.Fatal(err)
	}
	if err := ed.Use("base"); err != nil {
		t.Fatal(err)
	}
	ed = editor(t, root, t.TempDir())
	w, err := ed.Move("base", "core")
	if err != nil || !w.View.Default || w.View.Name != "core" {
		t.Fatalf("move: %+v, %v", w, err)
	}
	ed = editor(t, root, t.TempDir())
	if kid, _ := ed.Presets.Entry("kid"); kid.Preset.Extends != "core" {
		t.Errorf("kid extends %q", kid.Preset.Extends)
	}
	if ed.Presets.Machine.Preset != "core" {
		t.Errorf("machine default = %q", ed.Presets.Machine.Preset)
	}
	if _, err := os.Stat(ed.userPath("base")); err == nil {
		t.Error("base.yaml must be gone")
	}
	for to, want := range map[string]string{"codex": "shipped preset name", "kid": "already exists"} {
		if _, err := ed.Move("core", to); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("move to %s: %v", to, err)
		}
	}
	if _, err := ed.Move("claude", "mine"); err == nil || !strings.Contains(err.Error(), "shipped preset") {
		t.Errorf("shipped source: %v", err)
	}
	if _, err := ed.Move("ghost", "mine"); err == nil || !strings.Contains(err.Error(), "unknown preset") {
		t.Errorf("missing source: %v", err)
	}
}

func TestRemove_RefusesExtendedAndClearsTheDefault(t *testing.T) {
	root := t.TempDir()
	ed := editor(t, root, t.TempDir())
	if _, err := ed.Put("core", Preset{}); err != nil {
		t.Fatal(err)
	}
	ed = editor(t, root, t.TempDir()) // the Editor reads a snapshot
	if _, err := ed.Put("kid", Preset{Extends: "core"}); err != nil {
		t.Fatal(err)
	}
	if err := ed.Use("core"); err != nil {
		t.Fatal(err)
	}
	ed = editor(t, root, t.TempDir())
	if _, err := ed.Remove("core"); err == nil || !strings.Contains(err.Error(), "kid") {
		t.Errorf("extended: %v", err)
	}
	warnings, err := ed.Remove("kid")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("remove kid: %v, %v", warnings, err)
	}
	ed = editor(t, root, t.TempDir())
	warnings, err = ed.Remove("core")
	if err != nil || len(warnings) != 1 || warnings[0] != `machine default "core" cleared` {
		t.Errorf("remove core: %v, %v", warnings, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "config.yaml")); statErr == nil {
		t.Error("config.yaml must be cleared")
	}
	for _, name := range []string{"claude", "ghost"} {
		if _, err := ed.Remove(name); err == nil {
			t.Errorf("remove %s must fail", name)
		}
	}
}

func TestUse_RefusesRepoOnlyAndUnknown(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "")
	gig := writeFile(t, filepath.Join(repo, "gig.yaml"), "presets:\n  team: {}\n")
	ed := editor(t, root, repo)
	err := ed.Use("team")
	if err == nil || !strings.Contains(err.Error(), "defined only in "+gig) ||
		!strings.Contains(err.Error(), "the machine default must be a user or shipped preset") {
		t.Errorf("repo-only: %v", err)
	}
	if err := ed.Use("ghost"); err == nil || !strings.Contains(err.Error(), "unknown preset") {
		t.Errorf("unknown: %v", err)
	}
	if err := ed.Use("codex"); err != nil {
		t.Errorf("shipped: %v", err)
	}
	if err := ed.ClearUse(); err != nil {
		t.Errorf("clear: %v", err)
	}
	if err := ed.ClearUse(); err != nil {
		t.Errorf("clear when absent: %v", err)
	}
}

func TestExtendsRepoOnlyParentIsRefusedWithReason(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(repo, ".git", "HEAD"), "")
	gig := writeFile(t, filepath.Join(repo, "gig.yaml"), "presets:\n  team: {}\n")
	ed := editor(t, root, repo)
	_, err := ed.Put("mine", Preset{Extends: "team"})
	if err == nil || !strings.Contains(err.Error(), "defined only in "+gig) {
		t.Errorf("err = %v", err)
	}
}

// stubRoles is a role registry with one registered role.
type stubRoles struct{}

func (stubRoles) Known(name string) bool    { return name == "triage" || name == "worker" }
func (stubRoles) RegisteredNames() []string { return []string{"triage"} }

// R3: a registered role is a valid preset key; an unknown one is refused with
// the known roles listed, registered ones after the shipped ones.
func TestPut_AcceptsRegisteredRoles(t *testing.T) {
	ed := editor(t, t.TempDir(), t.TempDir())
	ed.Roles = stubRoles{}
	if _, err := ed.Put("mine", Preset{Roles: map[string]RolePick{"triage": {CLI: "codex"}}}); err != nil {
		t.Fatalf("a registered role must be accepted: %v", err)
	}
	_, err := ed.Put("other", Preset{Roles: map[string]RolePick{"x": {CLI: "codex"}}})
	want := `roles.x: "x" is not a known role (known: session, orchestrator, worker, review, fast, triage)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(ed.userPath("other")); statErr == nil {
		t.Error("a refused put must not write")
	}
}

// R3: with no registry only the shipped roles are known.
func TestPut_NoRegistryKnowsOnlyShippedRoles(t *testing.T) {
	ed := editor(t, t.TempDir(), t.TempDir())
	_, err := ed.Put("mine", Preset{Roles: map[string]RolePick{"x": {CLI: "codex"}}})
	want := `roles.x: "x" is not a known role (known: session, orchestrator, worker, review, fast)`
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}
