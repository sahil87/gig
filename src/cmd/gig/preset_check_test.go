package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPresetPutCheck_PreviewsWithoutSaving(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing=%t", existing), func(t *testing.T) {
			m := newModelsEnv(t)
			o := m.opts()
			o.stdin = " \t\r\n" + `{"description":"Draft` + "\u00a0" +
				`✓","extends":"claude","roles":{"worker":{"cli":"codex"}}}` + "\r\n\t "
			path := presetPath(m.home, "mine")
			if existing {
				writePreset(t, m.home, "mine", "# hand-written\nroles: {worker: {cli: agy}}\n")
				writeConfig(t, m.home, "preset: mine\n")
			}
			root := filepath.Dir(configPath(m.home))
			beforeConfig, beforeState := snapshotFiles(t, root), snapshotFiles(t, m.state)
			check, _ := presetOK(t, o, "put", "mine", "--check")
			doc := decodePresetDocument(t, check)
			if doc.Name != "mine" || doc.Source != "user" || doc.Path != path ||
				doc.Default != existing || doc.Editable == nil || !*doc.Editable ||
				doc.Description != "Draft\u00a0✓" || doc.Applies["worker"].CLI != "codex" {
				t.Errorf("preview does not describe the draft: %s", check.Result)
			}
			human := runEnv(t, o, "preset", "put", "mine", "--check")
			if human.exit != 0 || human.stderr != "" || human.stdout != "preset \"mine\" is valid; nothing saved\n" {
				t.Errorf("human preview = %+v", human)
			}
			if !reflect.DeepEqual(beforeConfig, snapshotFiles(t, root)) ||
				!reflect.DeepEqual(beforeState, snapshotFiles(t, m.state)) {
				t.Error("--check changed config or state")
			}
			put, _ := presetOK(t, o, "put", "mine")
			if string(check.Result) != string(put.Result) {
				t.Errorf("preview = %s, saved = %s", check.Result, put.Result)
			}
		})
	}
}

func TestPresetPutCheck_RefusesLikePut(t *testing.T) {
	for _, tc := range []struct {
		label, name, stdin, message string
		exit                        int
	}{
		{"shipped name", "claude", "{}", "shipped preset", 1},
		{"unknown CLI", "mine", `{"roles":{"worker":{"cli":"ghost"}}}`, "unknown CLI", 1},
		{"unknown role", "mine", `{"roles":{"ghost":{"cli":"codex"}}}`, "not a known role", 1},
		{"unknown parent", "mine", `{"extends":"ghost"}`, "extends unknown preset", 1},
		{"cycle", "mine", `{"extends":"mine"}`, "extends cycle", 1},
		{"effort not offered", "mine", `{"roles":{"worker":{"cli":"codex","effort":"bogus"}}}`, "does not offer effort", 1},
		{"malformed JSON", "mine", "{", "invalid preset JSON", 2},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m := newModelsEnv(t)
			o := m.opts()
			o.stdin = tc.stdin
			root := filepath.Dir(configPath(m.home))
			beforeConfig, beforeState := snapshotFiles(t, root), snapshotFiles(t, m.state)
			put := runEnv(t, o, "preset", "put", tc.name, "--json")
			if put.exit != tc.exit || !strings.Contains(put.stderr, tc.message) || put.stdout == "" {
				t.Fatalf("ordinary put = %+v, want exit %d and %q", put, tc.exit, tc.message)
			}
			check := runEnv(t, o, "preset", "put", tc.name, "--check", "--json")
			if check != put {
				t.Errorf("--check = %+v, ordinary put = %+v", check, put)
			}
			if !reflect.DeepEqual(beforeConfig, snapshotFiles(t, root)) ||
				!reflect.DeepEqual(beforeState, snapshotFiles(t, m.state)) {
				t.Error("refusal changed config or state")
			}
		})
	}
}

func TestPresetPut_RejectsTrailingData(t *testing.T) {
	for _, stdin := range []string{"{}]", "{}}", "{} {}"} {
		t.Run(stdin, func(t *testing.T) {
			for _, checkOnly := range []bool{false, true} {
				m := newModelsEnv(t)
				o := m.opts()
				o.stdin = stdin
				path := writePreset(t, m.home, "mine", mineBody)
				args := []string{"put", "mine"}
				if checkOnly {
					args = append(args, "--check")
				}
				assertPresetErrorField(t, o, args, 2, "invalid preset JSON: unexpected data after the object", "")
				if got := readFile(t, path); got != mineBody {
					t.Errorf("%v changed mine.yaml to %q", args, got)
				}
			}
		})
	}
}

func TestPresetPut_RejectsNonJSONBytes(t *testing.T) {
	const trailing = "invalid preset JSON: unexpected data after the object"
	const leading = "stdin must be one JSON object"
	for _, tc := range []struct {
		name, stdin, message string
	}{
		{"leading form feed", "\f{}", leading},
		{"trailing form feed", "{}\f", trailing},
		{"leading nonbreaking space", "\u00a0{}", leading},
		{"trailing nonbreaking space", "{}\u00a0", trailing},
		{"invalid UTF-8 in description", "{\"description\":\"\xff\"}", "invalid preset JSON: input contains invalid UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, checkOnly := range []bool{false, true} {
				m := newModelsEnv(t)
				o := m.opts()
				o.stdin = tc.stdin
				path := writePreset(t, m.home, "mine", mineBody)
				args := []string{"put", "mine"}
				if checkOnly {
					args = append(args, "--check")
				}
				assertPresetErrorField(t, o, args, 2, tc.message, "")
				if got := readFile(t, path); got != mineBody {
					t.Errorf("%v changed mine.yaml to %q", args, got)
				}
			}
		})
	}
}
