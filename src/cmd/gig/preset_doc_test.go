package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type appliedPresetRole struct {
	CLI    string `json:"cli"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type presetDocumentResult struct {
	presetEntry
	Editable *bool                        `json:"editable"`
	Applies  map[string]appliedPresetRole `json:"applies"`
	Options  map[string]struct {
		Efforts []string `json:"efforts"`
	} `json:"options"`
}

func decodePresetDocument(t *testing.T, env presetEnvelope) presetDocumentResult {
	t.Helper()
	var doc presetDocumentResult
	if err := json.Unmarshal(env.Result, &doc); err != nil {
		t.Fatalf("decode preset document: %v\n%s", err, env.Result)
	}
	if doc.Editable == nil || doc.Applies == nil || doc.Options == nil {
		t.Errorf("preset document is missing editable, applies or options: %s", env.Result)
	}
	return doc
}

func TestPresetDocument_ShowMatchesWho(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	if r := runEnv(t, o, "role", "add", "docs", "--by", "fab"); r.exit != 0 {
		t.Fatalf("register docs: %+v", r)
	}
	env, _ := presetOK(t, o, "show", "claude-codex-kimi")
	doc := decodePresetDocument(t, env)
	want := presetEntry{
		Name: "claude-codex-kimi", Source: "shipped", Extends: "claude",
		Description: "Session and orchestrator on Claude Code; worker and review on Codex; fast on Kimi",
		Roles:       map[string]map[string]string{"worker": {"cli": "codex"}, "fast": {"cli": "kimi"}},
	}
	if !reflect.DeepEqual(doc.presetEntry, want) || (doc.Editable != nil && *doc.Editable) {
		t.Errorf("shipped document = %+v, want %+v with editable false", doc, want)
	}
	names := []string{"session", "orchestrator", "worker", "review", "fast", "docs"}
	if len(doc.Applies) != len(names) || len(doc.Options) != len(names) {
		t.Errorf("expected applies and options for all six roles: %+v", doc)
	}
	for _, name := range names {
		who, _ := whoJSON(t, o, name, "--preset", "claude-codex-kimi")
		pick := who.Result
		if got, ok := doc.Applies[name]; !ok || got != (appliedPresetRole{pick.CLI, pick.Model, pick.Effort}) {
			t.Errorf("applies.%s = %+v, want %q/%q/%q", name, got, pick.CLI, pick.Model, pick.Effort)
		}
	}
}

func TestPresetDocument_RepoAndUnresolvableRole(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	o.dir = gitRepo(t)
	path := writeFile(t, filepath.Join(o.dir, "gig.yaml"), "presets:\n  team: {extends: claude}\n")
	env, _ := presetOK(t, o, "show", "team")
	doc := decodePresetDocument(t, env)
	if doc.Source != "repo" || doc.Path != path || (doc.Editable != nil && *doc.Editable) {
		t.Errorf("repo document = %+v", doc)
	}

	path = writePreset(t, m.home, "mine", "roles:\n  review: {cli: missing-cli}\n")
	env, r := presetOK(t, o, "show", "mine")
	doc = decodePresetDocument(t, env)
	if doc.Source != "user" || doc.Path != path || doc.Editable == nil || !*doc.Editable {
		t.Errorf("user document = %+v", doc)
	}
	if _, ok := doc.Applies["review"]; ok || len(doc.Applies) != 4 {
		t.Errorf("applies = %+v, want four resolvable roles", doc.Applies)
	}
	if _, ok := doc.Options["review"]; ok || len(doc.Options) != 4 {
		t.Errorf("options = %+v, want four resolvable roles", doc.Options)
	}
	if !anyWarning(env.Warnings, "review", "missing-cli") || !strings.Contains(r.stderr, "warning: ") ||
		!strings.Contains(r.stderr, "review") || !strings.Contains(r.stderr, "missing-cli") {
		t.Errorf("missing role diagnostic: warnings %v, stderr %q", env.Warnings, r.stderr)
	}
}

func TestPresetDocument_OptionsOnlyReadConfigAndCache(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	script := m.good("discover")
	m.cli("custom", script)
	m.writeEntryFor("custom", fmt.Sprintf(`{"argv":[%q]}`, script), 48*time.Hour,
		modelRow{ID: "def-model", Efforts: []string{"high", "max"}, Source: "tool"},
		modelRow{ID: "pinned", Efforts: []string{"low", "turbo", "max", "turbo"}, Source: "tool"})
	hook := m.script("record-hook", "printf '%s\\n' '{\"preset\":\"codex\"}'")
	writeFile(t, hookFilePath(m.home, "record-hook"), fmt.Sprintf("argv: [%q]\n", hook))
	writePreset(t, m.home, "base", "roles:\n  worker: {cli: custom}\n  review: {model: pinned}\n  fast: {cli: kimi}\n")
	writePreset(t, m.home, "mine", "extends: base\n")
	root := filepath.Dir(configPath(m.home))
	beforeConfig, beforeState := snapshotFiles(t, root), snapshotFiles(t, m.state)

	env, _ := presetOK(t, o, "show", "mine")
	doc := decodePresetDocument(t, env)
	for role, want := range map[string][]string{
		"worker": {"low", "medium", "high", "max"},
		"review": {"low", "medium", "high", "turbo", "max"},
		"fast":   {},
	} {
		if got := doc.Options[role].Efforts; !reflect.DeepEqual(got, want) {
			t.Errorf("options.%s.efforts = %#v, want %#v", role, got, want)
		}
	}
	if m.runs("record-hook") != 0 || m.runs("discover") != 0 {
		t.Error("preset show ran a hook or discovery")
	}
	if !reflect.DeepEqual(beforeConfig, snapshotFiles(t, root)) ||
		!reflect.DeepEqual(beforeState, snapshotFiles(t, m.state)) {
		t.Error("preset show changed config or state")
	}
}

func TestPresetDocument_CachedOptionsRequireDeclaredEfforts(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	script := m.good("discover")
	spec := fmt.Sprintf(`{"argv":[%q]}`, script)
	def := fmt.Sprintf("extends: kimi\ndiscover: {argv: [%q]}\n", script)
	writeCLI(t, m.home, "no-effort", def)
	writeCLI(t, m.home, "run-effort", def+"run: [kimi, --effort, \"{effort}\"]\n")
	for _, name := range []string{"no-effort", "run-effort"} {
		m.writeEntryFor(name, spec, 48*time.Hour, modelRow{ID: "cached", Efforts: []string{"high", "max"}, Source: "tool"})
	}
	o.stdin = `{"roles":{"worker":{"cli":"no-effort","model":"cached"},"review":{"cli":"run-effort","model":"cached"}}}`
	written, _ := presetOK(t, o, "put", "mine")
	shown, _ := presetOK(t, o, "show", "mine")
	for _, env := range []presetEnvelope{written, shown} {
		doc := decodePresetDocument(t, env)
		for _, role := range []string{"worker", "review"} {
			if got := doc.Options[role].Efforts; !reflect.DeepEqual(got, []string{}) {
				t.Errorf("%s CLI declares no effort levels but offered %#v", role, got)
			}
		}
	}
	if m.runs("discover") != 0 {
		t.Error("preset commands ran model discovery")
	}
}

func TestPresetDocument_DeclaredEffortsMatchRefusal(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	writeCLI(t, m.home, "legacy", "start: [legacy]\ncan: {effort: [low, high]}\n")
	writePreset(t, m.home, "mine", "roles: {review: {cli: legacy}}\n")
	env, _ := presetOK(t, o, "show", "mine")
	doc := decodePresetDocument(t, env)
	want := []string{"low", "high"}
	if got := doc.Options["review"].Efforts; !reflect.DeepEqual(got, want) {
		t.Errorf("options.review.efforts = %#v, want %v", got, want)
	}
	assertPresetErrorField(t, o, []string{"set", "mine", "review.effort", "bogus"}, 1,
		fmt.Sprintf(`roles.review.effort: CLI "legacy" does not offer effort "bogus" (offers: %s)`, strings.Join(want, ", ")),
		"roles.review.effort")
}

func TestPresetDocument_RepairUsesUpdatedWarnings(t *testing.T) {
	for _, broken := range []string{"extends: absent\n", "extends: [\n"} {
		t.Run(strings.TrimSpace(broken), func(t *testing.T) {
			m := newModelsEnv(t)
			o := m.opts()
			o.stdin = `{"extends":"claude"}`
			path := writePreset(t, m.home, "mine", broken)
			writePreset(t, m.home, "child", "extends: mine\n")
			unrelatedChain := writePreset(t, m.home, "unrelated-chain", "extends: missing\n")
			unrelatedFile := writePreset(t, m.home, "unrelated-file", "extends: [\n")

			check, checkResult := presetOK(t, o, "put", "mine", "--check")
			if got := readFile(t, path); got != broken {
				t.Errorf("--check changed mine.yaml to %q", got)
			}
			written, writeResult := presetOK(t, o, "put", "mine")
			shown, showResult := presetOK(t, o, "show", "mine")
			if len(shown.Warnings) != 2 || !anyWarning(shown.Warnings, unrelatedChain) ||
				!anyWarning(shown.Warnings, unrelatedFile) {
				t.Fatalf("expected warnings for both unrelated presets, got %v", shown.Warnings)
			}
			if !reflect.DeepEqual(check.Warnings, shown.Warnings) || checkResult.stderr != showResult.stderr {
				t.Errorf("preview warnings = %v, stderr %q, want show warnings %v and stderr %q",
					check.Warnings, checkResult.stderr, shown.Warnings, showResult.stderr)
			}
			if !reflect.DeepEqual(written.Warnings, shown.Warnings) || writeResult.stderr != showResult.stderr {
				t.Errorf("write warnings = %v, stderr %q, want show warnings %v and stderr %q",
					written.Warnings, writeResult.stderr, shown.Warnings, showResult.stderr)
			}
		})
	}
}

func TestPresetDocument_WritesMatchShow(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	o.stdin = `{"extends":"claude","roles":{"worker":{"cli":"codex"}}}`
	for _, tc := range []struct {
		args      []string
		name      string
		cli       string
		isDefault bool
	}{
		{[]string{"put", "mine"}, "mine", "codex", false},
		{[]string{"set", "mine", "worker.cli", "agy"}, "mine", "agy", false},
		{[]string{"unset", "mine", "worker.cli"}, "mine", "claude", false},
		{[]string{"cp", "mine", "copy"}, "copy", "claude", false},
		{[]string{"mv", "copy", "moved"}, "moved", "claude", true},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			if tc.isDefault {
				presetOK(t, o, "use", "copy")
			}
			env, _ := presetOK(t, o, tc.args...)
			doc := decodePresetDocument(t, env)
			show, _ := presetOK(t, o, "show", tc.name)
			if doc.Name != tc.name || doc.Default != tc.isDefault || doc.Editable == nil || !*doc.Editable ||
				doc.Applies["worker"].CLI != tc.cli || string(env.Result) != string(show.Result) {
				t.Errorf("%v result = %s, want worker %s and the document from show: %s",
					tc.args, env.Result, tc.cli, show.Result)
			}
		})
	}
}

func TestPresetDocument_HumanOutput(t *testing.T) {
	m := newModelsEnv(t)
	o := m.opts()
	o.stdin = "{}"
	saved := fmt.Sprintf("saved preset %q (%s)\n", "mine", presetPath(m.home, "mine"))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"show", "claude-codex-kimi"}, "# claude-codex-kimi (shipped)\n" +
			"description: Session and orchestrator on Claude Code; worker and review on Codex; fast on Kimi\n" +
			"extends: claude\nroles:\n  worker:\n    cli: codex\n  fast:\n    cli: kimi\n"},
		{[]string{"put", "mine"}, saved},
		{[]string{"set", "mine", "worker.cli", "codex"}, saved},
		{[]string{"unset", "mine", "worker.cli"}, saved},
		{[]string{"cp", "mine", "copy"}, fmt.Sprintf("saved preset %q (%s)\n", "copy", presetPath(m.home, "copy"))},
		{[]string{"mv", "copy", "moved"}, fmt.Sprintf("renamed preset %q to %q (%s)\n", "copy", "moved", presetPath(m.home, "moved"))},
	} {
		r := runEnv(t, o, append([]string{"preset"}, tc.args...)...)
		if r.exit != 0 || r.stderr != "" || r.stdout != tc.want {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want stdout %q", tc.args, r.exit, r.stdout, r.stderr, tc.want)
		}
	}
}
