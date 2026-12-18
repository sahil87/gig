package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/hooks"
	"github.com/sahil87/gig/internal/presets"
	"github.com/sahil87/gig/internal/resolve"
)

func TestEnvCheckListsDistinctMissingNamesInOrder(t *testing.T) {
	t.Setenv("GIG_DOCTOR_ALPHA", "")
	t.Setenv("GIG_DOCTOR_ZULU", "")
	t.Setenv("GIG_DOCTOR_SET", "test-value")
	def := &clis.Definition{Name: "agent", Env: map[string]string{
		"D": "$GIG_DOCTOR_SET", "A": "$GIG_DOCTOR_ZULU", "B": "$GIG_DOCTOR_ALPHA", "C": "$GIG_DOCTOR_ZULU",
	}}
	got := envCheck(def, []string{"worker", "review"})
	want := Check{"env:agent", Fail, "Unset: $GIG_DOCTOR_ALPHA, $GIG_DOCTOR_ZULU. worker, review resolve to it here"}
	if got != want {
		t.Errorf("env check = %+v, want %+v", got, want)
	}
}

func TestEnvCheckIgnoresToggleLiterals(t *testing.T) {
	t.Setenv("GIG_DOCTOR_KEY", "")
	def := &clis.Definition{Name: "mixed", Env: map[string]string{
		"PI_CLIPBOARD_OSC52": "1",
		"API_KEY":            "$GIG_DOCTOR_KEY",
	}}
	got := envCheck(def, []string{"session"})
	want := Check{"env:mixed", Fail, "Unset: $GIG_DOCTOR_KEY. session resolves to it here"}
	if got != want {
		t.Errorf("env check = %+v, want %+v", got, want)
	}
}

func TestModelCacheChecksOnlyItsDirectory(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	path := filepath.Join(state, "gig", "models")
	if got := modelCache(); got != (Check{"model-cache", OK, path + " (absent)"}) {
		t.Fatalf("absent cache check = %+v", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cache was created or cannot be checked: %v", err)
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := modelCache(); got != (Check{"model-cache", OK, path}) {
		t.Errorf("writable cache check = %+v", got)
	}
}

func TestHereReportsConfigAndRepoAfterEachHook(t *testing.T) {
	root, cwd := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "gig.yaml"), []byte("preset: codex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ps, err := presets.Load(root, cwd)
	if err != nil {
		t.Fatal(err)
	}
	session := &resolve.Outcome{
		Decision: resolve.Decision{Role: "session", Preset: "codex", Origin: resolve.Origin{Preset: resolve.OriginRepo}},
		Hooks: []hooks.Record{
			{Answer: hooks.Answer{Hook: "old", Preset: "gone", Source: "old context"}, Kind: hooks.RecordUndefined},
			{Answer: hooks.Answer{Hook: "broken"}, Kind: hooks.RecordFailed, Reason: "exited with status 5"},
		},
	}
	here := buildHere(session, ps, []hooks.Hook{{Name: "old"}, {Name: "broken"}})
	want := []HereSource{
		{Source: "hook", Name: "old", Outcome: `named "gone" (not defined)`, Detail: "old context"},
		{Source: "hook", Name: "broken", Outcome: "failed: exited with status 5"},
		{Source: "config", Outcome: "names no preset"},
		{Source: "repo", Outcome: `named "codex"`, Used: true},
		{Source: "built-in", Outcome: `named "claude"`},
	}
	if here.Preset != "codex" || len(here.Sources) != len(want) {
		t.Fatalf("Here = %+v", here)
	}
	for i, source := range here.Sources {
		if source != want[i] {
			t.Errorf("source %d = %+v, want %+v", i, source, want[i])
		}
	}
}
