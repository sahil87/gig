package clis

import (
	"strings"
	"testing"
)

func TestShippedDefinitionsAllCarryValidEvents(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"claude": InstallerNestedJSON, "codex": InstallerNestedJSON,
		"gemini": InstallerNestedJSON, "agy": InstallerNamedJSON,
		"copilot": InstallerHookFile, "kimi": InstallerTOMLBlock,
		"opencode": InstallerOpenCodePlugin,
	}
	for name, installer := range want {
		def, err := s.Lookup(name)
		if err != nil {
			t.Fatal(err)
		}
		if def.Events == nil || def.Events.Installer == nil || def.Events.Installer.Reader != installer {
			t.Errorf("%s: events installer = %+v, want %s", name, def.Events, installer)
			continue
		}
		if def.Events.Path == "" || len(def.Events.Moments) == 0 {
			t.Errorf("%s: events needs a path and moments", name)
		}
		if len(def.SortedMoments()) == 0 {
			t.Errorf("%s: no sorted moments", name)
		}
	}
}

func TestEventsValidation(t *testing.T) {
	cases := []struct {
		name, body, wantErr string
	}{
		{"unknown moment", "events:\n  installer: {reader: nested-json}\n  path: ~/.x/settings.json\n  moments:\n    bogus: [{event: X}]\n", "bogus"},
		{"unknown installer", "events:\n  installer: {reader: nope}\n  path: ~/.x\n", "nope"},
		{"empty moment list", "events:\n  installer: {reader: nested-json}\n  path: ~/.x\n  moments:\n    idle: []\n", "idle"},
		{"empty event", "events:\n  installer: {reader: nested-json}\n  path: ~/.x\n  moments:\n    idle: [{matcher: m}]\n", "event"},
		{"bad path", "events:\n  installer: {reader: nested-json}\n  path: relative/path\n", "events.path"},
		{"unknown payload key", "events:\n  installer: {reader: nested-json}\n  path: ~/.x\n  moments:\n    idle: [{event: Stop}]\n  payload: {bogus: 1}\n", "bogus"},
		{"empty events", "events: {}\n", "at least one key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeUser(t, root, "child", "extends: claude\nstart: [a]\n"+c.body)
			s, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			for _, w := range s.Warnings {
				if strings.Contains(w, c.wantErr) {
					found = true
				}
			}
			if !found {
				t.Fatalf("warnings = %v, want one naming %q", s.Warnings, c.wantErr)
			}
			// The child is skipped, so it is not in the set.
			if _, err := s.Lookup("child"); err == nil {
				t.Error("skipped child should not resolve")
			}
		})
	}
}

func TestEventsExtendsMergesPerKeyAndMoment(t *testing.T) {
	root := t.TempDir()
	writeUser(t, root, "child", `extends: claude
start: [a]
events:
  moments:
    idle: [{event: ChildIdle}]
  payload:
    chat_field: thread_id
  note: child note
`)
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	def, err := s.Lookup("child")
	if err != nil {
		t.Fatal(err)
	}
	if def.Events.Installer == nil || def.Events.Installer.Reader != InstallerNestedJSON {
		t.Errorf("installer not inherited: %+v", def.Events.Installer)
	}
	if def.Events.Path == "" {
		t.Error("path not inherited")
	}
	// The child's idle list replaces the parent's for that moment...
	if got := def.Events.Moments[MomentIdle]; len(got) != 1 || got[0].Event != "ChildIdle" {
		t.Errorf("idle = %+v, want the child's single ChildIdle", got)
	}
	// ...other moments are inherited.
	if len(def.Events.Moments[MomentTurnStart]) == 0 {
		t.Error("turn_start not inherited")
	}
	// payload merges per field.
	if def.Events.Payload.ChatField != "thread_id" || len(def.Events.Payload.MidTurnSources) == 0 {
		t.Errorf("payload = %+v, want chat_field merged and mid_turn_sources inherited", def.Events.Payload)
	}
	if def.Events.Note != "child note" {
		t.Errorf("note = %q", def.Events.Note)
	}
}

func TestFullCarriesEvents(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	def, _ := s.Lookup("claude")
	full := def.Full()
	if full.Events == nil || full.Events.Installer == nil {
		t.Fatalf("Full().Events = %+v", full.Events)
	}
	if yv := def.YAMLView(); yv.Events == nil {
		t.Error("YAMLView().Events is nil")
	}
}

func TestEventsExtendsChildCanClearScalars(t *testing.T) {
	root := t.TempDir()
	writeUser(t, root, "child", `extends: agy
start: [a]
events:
  reply: ""
  note: ""
  payload:
    chat_field: ""
    idle_field: ""
    mid_turn_sources: []
`)
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	def, err := s.Lookup("child")
	if err != nil {
		t.Fatal(err)
	}
	if def.Events.Reply != "" || def.Events.Note != "" {
		t.Errorf("reply = %q, note = %q; an explicit empty child value must clear the parent's", def.Events.Reply, def.Events.Note)
	}
	if def.Events.Payload.ChatField != "" || def.Events.Payload.IdleField != "" || len(def.Events.Payload.MidTurnSources) != 0 {
		t.Errorf("payload = %+v; explicit empty child values must clear the parent's fields", def.Events.Payload)
	}
}
