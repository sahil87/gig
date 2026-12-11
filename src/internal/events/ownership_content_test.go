package events

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

// TestOwnershipSurvivesACLIRewrite is the generic, enforced rule: every
// installer that shares a file with the person or the CLI decides ownership from
// the entry's own content, so a CLI rewrite — comments dropped, entries
// reordered — must leave present/current/install/remove working.
//
// The whole-file JS installers (opencode-plugin, pi-extension) are exempt from
// the comment-stripping half: they write a file only gig writes, whose first-line
// mark is in a file no CLI rewrites. hook-file's owned file is likewise gig's, but
// its JSON arrays are still reordered here so the entry-level comparison is
// exercised.
func TestOwnershipSurvivesACLIRewrite(t *testing.T) {
	argv := []string{"true"}
	cases := []struct {
		name     string
		reader   string
		pathFor  func(dir string) string
		seed     func(t *testing.T, path string)
		rewrite  func(t *testing.T, path string)
		contents func(t *testing.T, path string) string
	}{
		{
			name:    "nested-json",
			reader:  clis.InstallerNestedJSON,
			pathFor: func(dir string) string { return filepath.Join(dir, "settings.json") },
			seed: func(t *testing.T, path string) {
				writeTOML(t, path, `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "echo mine"}]}]}}`+"\n")
			},
			rewrite:  rewriteJSON,
			contents: func(t *testing.T, path string) string { return readTOML(t, path) },
		},
		{
			name:    "named-json",
			reader:  clis.InstallerNamedJSON,
			pathFor: func(dir string) string { return filepath.Join(dir, "hooks.json") },
			seed: func(t *testing.T, path string) {
				writeTOML(t, path, `{"mine": {"Stop": [{"type": "command", "command": "echo mine"}]}}`+"\n")
			},
			rewrite:  rewriteJSON,
			contents: func(t *testing.T, path string) string { return readTOML(t, path) },
		},
		{
			name:    "hook-file",
			reader:  clis.InstallerHookFile,
			pathFor: func(dir string) string { return filepath.Join(dir, "hooks") },
			seed: func(t *testing.T, dir string) {
				writeTOML(t, filepath.Join(dir, "mine.json"), `{"version": 1, "hooks": {"Stop": [{"type": "command", "command": "echo mine"}]}}`+"\n")
			},
			rewrite: func(t *testing.T, dir string) {
				for _, name := range []string{"gig-alpha.json", "gig-beta.json"} {
					rewriteJSON(t, filepath.Join(dir, name))
				}
			},
			contents: func(t *testing.T, dir string) string {
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				var b strings.Builder
				for _, e := range entries {
					b.WriteString(readTOML(t, filepath.Join(dir, e.Name())))
				}
				return b.String()
			},
		},
		{
			name:    "toml-block",
			reader:  clis.InstallerTOMLBlock,
			pathFor: func(dir string) string { return filepath.Join(dir, "config.toml") },
			seed: func(t *testing.T, path string) {
				writeTOML(t, path, "default_model = \"kimi-k2\"\n"+tomlTable("Stop", "", "echo mine"))
			},
			rewrite:  rewriteTOML,
			contents: func(t *testing.T, path string) string { return readTOML(t, path) },
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := c.pathFor(dir)
			c.seed(t, path)
			def := genericDef(c.reader, path)
			inst, err := For(def)
			if err != nil {
				t.Fatal(err)
			}
			want := len(BuildEntries(def, "alpha", argv))
			for _, tool := range []string{"alpha", "beta"} {
				if _, err := inst.Install(def, tool, argv, false); err != nil {
					t.Fatalf("install %s: %v", tool, err)
				}
			}

			c.rewrite(t, path)

			snap, err := inst.Present(def)
			if err != nil {
				t.Fatal(err)
			}
			if snap.Problems[problemAll] != "" {
				t.Fatalf("rewritten config refused: %s", snap.Problems[problemAll])
			}
			if got := strings.Join(snap.Tools, ","); got != "alpha,beta" {
				t.Errorf("Present Tools = %q, want alpha,beta", got)
			}
			for _, tool := range []string{"alpha", "beta"} {
				if !inst.CurrentFrom(snap, def, tool, argv) {
					t.Errorf("%s is not current after the rewrite", tool)
				}
			}

			if _, err := inst.Install(def, "alpha", argv, false); err != nil {
				t.Fatalf("re-install alpha: %v", err)
			}
			text := c.contents(t, path)
			if got := strings.Count(text, "gig-events:alpha"); got != want {
				t.Errorf("after re-install, alpha appears %d times, want %d", got, want)
			}
			if got := strings.Count(text, "gig-events:beta"); got != want {
				t.Errorf("re-install touched beta: %d marks, want %d", got, want)
			}
			if !strings.Contains(text, "echo mine") {
				t.Error("re-install lost the person's hook")
			}

			res, err := inst.Remove(def, "alpha", false)
			if err != nil {
				t.Fatalf("remove alpha: %v", err)
			}
			if res.Removed != want {
				t.Errorf("Removed = %d, want %d", res.Removed, want)
			}
			text = c.contents(t, path)
			if got := strings.Count(text, "gig-events:alpha"); got != 0 {
				t.Errorf("remove left %d alpha marks", got)
			}
			if got := strings.Count(text, "gig-events:beta"); got != want {
				t.Errorf("remove touched beta: %d marks, want %d", got, want)
			}
			if !strings.Contains(text, "echo mine") {
				t.Error("remove lost the person's hook")
			}
			snap, err = inst.Present(def)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(snap.Tools, ","); got != "beta" {
				t.Errorf("Present after remove = %q, want beta", got)
			}
		})
	}
}

// genericDef builds a definition for the generic rewrite test.
func genericDef(reader, path string) *clis.Definition {
	return &clis.Definition{
		Name: "x",
		Events: &clis.Events{
			Installer: &clis.EventInstaller{Reader: reader},
			Path:      path,
			Moments: map[string][]clis.EventHook{
				"tool_start": {{Event: "PreToolUse", Matcher: "Bash"}},
				"idle":       {{Event: "Stop"}},
			},
		},
	}
}

// rewriteJSON reorders a JSON config the way another writer might: arrays are
// reversed and object keys are re-emitted in sorted order.
func rewriteJSON(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%s is not JSON: %v", path, err)
	}
	out, err := json.MarshalIndent(reverseArrays(v), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func reverseArrays(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[len(x)-1-i] = reverseArrays(e)
		}
		return out
	case map[string]any:
		for k, e := range x {
			x[k] = reverseArrays(e)
		}
		return x
	default:
		return v
	}
}

// rewriteTOML strips comments and moves every table below the top-level keys in
// reverse order, the way kimi-code rewrites config.toml.
func rewriteTOML(t *testing.T, path string) {
	t.Helper()
	lines := strings.Split(readTOML(t, path), "\n")
	outside, err := tomlOutsideMultiline(lines)
	if err != nil {
		t.Fatal(err)
	}
	var top, cur []string
	var blocks [][]string
	started := false
	for i, line := range lines {
		if outside[i] && strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue // a rewrite drops every comment
		}
		if outside[i] {
			if _, _, ok := parseTOMLTableHeader(line); ok {
				if started {
					blocks = append(blocks, cur)
				}
				started, cur = true, nil
			}
		}
		if started {
			cur = append(cur, line)
		} else {
			top = append(top, line)
		}
	}
	if started {
		blocks = append(blocks, cur)
	}
	out := top
	for i := len(blocks) - 1; i >= 0; i-- {
		out = append(out, blocks[i]...)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}
