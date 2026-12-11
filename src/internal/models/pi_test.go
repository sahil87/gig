package models

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// piRun serves the captured `pi --offline --list-models` table (pi 1.9.0, plus
// one non-thinking row) and fails the test on any other command.
func piRun(t *testing.T, table string) runFunc {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "pi" || !reflect.DeepEqual(args, []string{"--offline", "--list-models"}) {
			t.Fatalf("command = %s %v", name, args)
		}
		return []byte(table), nil
	}
}

func piFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "pi-list-models.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPiRecordedTable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", "")
	env := defaultEnvironment()
	env.run = piRun(t, piFixture(t))
	rows, defaultID, err := discoverPi(env)
	if err != nil || defaultID != "" {
		t.Fatalf("defaultID=%q err=%v", defaultID, err)
	}
	if len(rows) != 15 {
		t.Fatalf("rows = %d, want the 14 captured models and the non-thinking one: %v", len(rows), ids(rows))
	}
	if rows[0].ID != "google-vertex/gemini-3-flash-preview" || rows[13].ID != "google-vertex/gemini-robotics-er-2-preview" {
		t.Errorf("ids %v are not the tool's rows in the tool's order", ids(rows))
	}
	for _, row := range rows[:14] {
		if row.Source != SourceTool || row.Label != "" || len(row.Efforts) != 0 {
			t.Errorf("thinking row = %+v; efforts stay empty so Merge fills them from can.effort", row)
		}
	}
	if plain := rows[14]; plain.ID != "google-vertex/gemini-plain" || !reflect.DeepEqual(plain.Efforts, []string{"off"}) {
		t.Errorf("non-thinking row = %+v, want only off", plain)
	}
}

func TestPiSkipsHeaderAndMalformedLines(t *testing.T) {
	table := "provider model context max-out thinking images\n" +
		"\n" +
		"only-two columns\n" +
		"google-vertex  ok-model  1.0M  65.5K  yes  yes\n" +
		"  indented-provider  other  1M  1K  no  no\n" +
		"warning: something pi printed in the table\n"
	env := defaultEnvironment()
	env.run = piRun(t, table)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", "")
	rows, _, err := discoverPi(env)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); !reflect.DeepEqual(got, []string{"google-vertex/ok-model", "indented-provider/other"}) {
		t.Errorf("ids = %v", got)
	}
}

func TestPiCommandFailureIsAnError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PI_CODING_AGENT_DIR", "")
	env := defaultEnvironment()
	env.run = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("exit status 1") }
	if _, _, err := discoverPi(env); err == nil || !strings.Contains(err.Error(), "pi --list-models") {
		t.Errorf("err = %v, want a failure naming the command", err)
	}
}

func TestPiDefaultFromSettings(t *testing.T) {
	const secret = "credential-must-not-leak"
	for _, tc := range []struct {
		name, settings, want string
	}{
		{"both keys", `{"defaultProvider":"google-vertex","defaultModel":"gemini-4-carbon","apiKey":"` + secret + `"}`, "google-vertex/gemini-4-carbon"},
		{"provider only", `{"defaultProvider":"google-vertex"}`, ""},
		{"model only", `{"defaultModel":"gemini-4-carbon"}`, ""},
		{"wrong types", `{"defaultProvider":1,"defaultModel":["x"]}`, ""},
		{"malformed", `{not json`, ""},
		{"empty", ``, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := t.TempDir()
			writeTestFile(t, filepath.Join(agent, "settings.json"), tc.settings)
			t.Setenv("PI_CODING_AGENT_DIR", agent)
			env := defaultEnvironment()
			env.run = piRun(t, piFixture(t))
			rows, got, err := discoverPi(env)
			if err != nil || got != tc.want || len(rows) == 0 {
				t.Errorf("default = %q, err %v, rows %d; want %q", got, err, len(rows), tc.want)
			}
			if strings.Contains(got, secret) {
				t.Error("settings content surfaced")
			}
		})
	}
}

func TestPiSettingsFollowTheAgentDirElseHome(t *testing.T) {
	home := t.TempDir()
	writeTestFile(t, filepath.Join(home, ".pi", "agent", "settings.json"), `{"defaultProvider":"p","defaultModel":"from-home"}`)
	t.Setenv("HOME", home)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	env := defaultEnvironment()
	env.run = piRun(t, piFixture(t))
	if _, got, err := discoverPi(env); err != nil || got != "p/from-home" {
		t.Errorf("default = %q, %v, want p/from-home", got, err)
	}
	other := t.TempDir()
	writeTestFile(t, filepath.Join(other, "settings.json"), `{"defaultProvider":"q","defaultModel":"from-agent-dir"}`)
	t.Setenv("PI_CODING_AGENT_DIR", other)
	if _, got, err := discoverPi(env); err != nil || got != "q/from-agent-dir" {
		t.Errorf("default = %q, %v, want q/from-agent-dir", got, err)
	}
}

func TestPiMergeFillsEffortsFromTheDefinition(t *testing.T) {
	def := shippedDef(t, "pi")
	found := Found{Models: []Row{{ID: "p/m", Source: SourceTool}, {ID: "p/plain", Efforts: []string{"off"}, Source: SourceTool}}}
	rows := Merge(found, def)
	if got := findRow(rows, "p/m"); got == nil || !reflect.DeepEqual(got.Efforts, def.Can.Effort) {
		t.Errorf("thinking row = %+v, want the definition's efforts", got)
	}
	if got := findRow(rows, "p/plain"); got == nil || !reflect.DeepEqual(got.Efforts, []string{"off"}) {
		t.Errorf("plain row = %+v, want off", got)
	}
}
