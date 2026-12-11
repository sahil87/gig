package models

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/gig/internal/clis"
)

// agyRun serves stdout as the output of `agy models` and fails on any other command.
func agyRun(t *testing.T, stdout string) func(context.Context, string, ...string) ([]byte, error) {
	t.Helper()
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "agy" || !reflect.DeepEqual(args, []string{"models"}) {
			t.Fatalf("command = %s %v", name, args)
		}
		return []byte(stdout), nil
	}
}

func agyFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "agy-models.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestAgyRecordedFixture parses `agy models` as recorded from agy 1.5.28: 30
// ids fold into 12 rows, one per family or standalone model.
func TestAgyRecordedFixture(t *testing.T) {
	env := defaultEnvironment()
	env.run = agyRun(t, agyFixture(t))
	rows, defaultID, err := discoverAgy(env)
	if err != nil || defaultID != "" {
		t.Fatalf("defaultID=%q err=%v, want no default and no error", defaultID, err)
	}
	lmh := []string{"low", "medium", "high"}
	lmhx := []string{"low", "medium", "high", "xhigh"}
	want := []Row{
		{ID: "gemini-4-carbon", Label: "Gemini 4 Carbon", Efforts: lmh},
		{ID: "gemini-4-neon", Label: "Gemini 4 Neon", Efforts: lmhx},
		{ID: "gemini-4-hydrogen", Label: "Gemini 4 Hydrogen", Efforts: lmhx},
		{ID: "gemini-4-argon", Label: "Gemini 4 Argon", Efforts: lmh},
		{ID: "gemini-3.8-flash", Label: "Gemini 3.8 Flash", Efforts: lmh},
		{ID: "gemini-3.7-flash", Label: "Gemini 3.7 Flash", Efforts: lmh},
		{ID: "gemini-3.6-flash", Label: "Gemini 3.6 Flash", Efforts: lmh},
		{ID: "gemini-3.5-flash", Label: "Gemini 3.5 Flash", Efforts: []string{"low", "medium"}},
		{ID: "gemini-3.1-pro-low-thinking", Label: "Gemini 3.1 Pro (Low)", Efforts: []string{}},
		{ID: "gemini-3.1-flash-lite-preview", Label: "Gemini 3.1 Flash Lite", Efforts: []string{}},
		{ID: "gemini-3-flash-preview", Label: "Gemini 3 Flash", Efforts: []string{}},
		{ID: "gemini-pro-orchestrator", Label: "Orchestrator", Efforts: []string{}},
	}
	for i := range want {
		want[i].Source = SourceTool
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows %v, want %d", len(rows), ids(rows), len(want))
	}
	for i := range want {
		if rows[i].ID != want[i].ID || rows[i].Label != want[i].Label || rows[i].Source != want[i].Source ||
			rows[i].Default || len(rows[i].Efforts) != len(want[i].Efforts) ||
			(len(want[i].Efforts) > 0 && !reflect.DeepEqual(rows[i].Efforts, want[i].Efforts)) {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

// TestAgyBareIdMergesIntoItsFamily: `gemini-3.5-flash` is the family's own id
// (labelled High), so it adds no row and no `high` effort.
func TestAgyBareIdMergesIntoItsFamily(t *testing.T) {
	env := defaultEnvironment()
	env.run = agyRun(t, agyFixture(t))
	rows, _, err := discoverAgy(env)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, row := range rows {
		if row.ID == "gemini-3.5-flash" {
			count++
		}
	}
	flash := findRow(rows, "gemini-3.5-flash")
	if count != 1 || flash == nil || !reflect.DeepEqual(flash.Efforts, []string{"low", "medium"}) {
		t.Errorf("gemini-3.5-flash rows = %d, row = %+v, want one row with low, medium", count, flash)
	}
}

// TestAgyEffortsFollowTheVocabularyNotTheListing: variants listed out of order
// still give efforts in none, low, medium, high, xhigh, max order, and the
// label comes from the first variant listed.
func TestAgyEffortsFollowTheVocabularyNotTheListing(t *testing.T) {
	env := defaultEnvironment()
	env.run = agyRun(t, "m-max\tM (Max)\nm-none\tM (None)\nm-xhigh\tM (XHigh)\nm-high\tM (High)\nm-low\tM (Low)\nm-medium\tM (Medium)\n")
	rows, _, err := discoverAgy(env)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if rows[0].ID != "m" || rows[0].Label != "M" ||
		!reflect.DeepEqual(rows[0].Efforts, []string{"none", "low", "medium", "high", "xhigh", "max"}) {
		t.Errorf("row = %+v", rows[0])
	}
}

// TestAgyLabelKeepsATrailerThatIsNotTheLevel: only a trailing " (<Level>)"
// that names the variant's own level is dropped from the label.
func TestAgyLabelKeepsATrailerThatIsNotTheLevel(t *testing.T) {
	env := defaultEnvironment()
	env.run = agyRun(t, "fam-low\tFam (Preview)\nfam-high\tFam (High)\n")
	rows, _, err := discoverAgy(env)
	if err != nil || len(rows) != 1 || rows[0].Label != "Fam (Preview)" {
		t.Errorf("rows = %+v err=%v, want the label verbatim", rows, err)
	}
}

// TestAgyIgnoresTheBannerBlanksAndTablessLines: the stderr banner is not in
// stdout, but a stray line without a tab is never a row either.
func TestAgyIgnoresTheBannerBlanksAndTablessLines(t *testing.T) {
	env := defaultEnvironment()
	env.run = agyRun(t, "Fetching available models...\n\n   \nnotab\nonly-id-low\tOnly (Low)\n\nstandalone\tStandalone\n")
	rows, _, err := discoverAgy(env)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); !reflect.DeepEqual(got, []string{"only-id", "standalone"}) {
		t.Errorf("rows = %v, want only-id and standalone", got)
	}
	if rows[1].Label != "Standalone" || len(rows[1].Efforts) != 0 {
		t.Errorf("standalone row = %+v", rows[1])
	}
}

func TestAgyReaderIsRegisteredAndValidated(t *testing.T) {
	if clis.ReaderAgy != "agy" {
		t.Fatalf("ReaderAgy = %q", clis.ReaderAgy)
	}
	found := false
	for _, name := range clis.Readers {
		found = found || name == clis.ReaderAgy
	}
	if !found {
		t.Errorf("clis.Readers = %v, want it to list agy", clis.Readers)
	}
	env := defaultEnvironment()
	env.run = agyRun(t, "m-low\tM (Low)\nm-high\tM (High)\n")
	got, err := discoverWith(clis.Discover{Reader: clis.ReaderAgy}, env)
	if err != nil || got.Default != "" || !reflect.DeepEqual(ids(got.Models), []string{"m"}) {
		t.Errorf("discoverWith = %+v err=%v", got, err)
	}
}

func TestAgyProcessFailures(t *testing.T) {
	t.Run("non-zero exit carries stderr", func(t *testing.T) {
		bin := t.TempDir()
		writeExecutable(t, filepath.Join(bin, "agy"), "#!/bin/sh\necho 'sign in first' >&2\nexit 7\n")
		t.Setenv("PATH", bin)
		rows, _, err := discoverAgy(defaultEnvironment())
		if err == nil || !strings.Contains(err.Error(), "agy models") ||
			!strings.Contains(err.Error(), "exit status 7") || !strings.Contains(err.Error(), "sign in first") || len(rows) != 0 {
			t.Errorf("rows=%v err=%v", rows, err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		bin := t.TempDir()
		writeExecutable(t, filepath.Join(bin, "agy"), "#!/bin/sh\n/bin/sleep 1\n")
		t.Setenv("PATH", bin)
		env := defaultEnvironment()
		env.timeout = 20 * time.Millisecond
		_, _, err := discoverAgy(env)
		if err == nil || !strings.Contains(err.Error(), "agy models") || !strings.Contains(err.Error(), "timed out after 20ms") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("binary absent", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, _, err := discoverAgy(defaultEnvironment())
		if err == nil || !strings.Contains(err.Error(), "agy models") || !strings.Contains(err.Error(), "executable file not found") {
			t.Errorf("err = %v", err)
		}
	})
}

// TestDiscoveryTimeoutPerReader: agy's listing is a network fetch that took
// 4 s, so its reader gets 10 s; every other reader and discover.argv keep 3 s.
func TestDiscoveryTimeoutPerReader(t *testing.T) {
	for _, test := range []struct {
		name string
		spec clis.Discover
		want time.Duration
	}{
		{"agy reader", clis.Discover{Reader: clis.ReaderAgy}, 10 * time.Second},
		{"codex reader", clis.Discover{Reader: clis.ReaderCodex}, DiscoveryTimeout},
		{"claude reader", clis.Discover{Reader: clis.ReaderClaude}, DiscoveryTimeout},
		{"kimi reader", clis.Discover{Reader: clis.ReaderKimi}, DiscoveryTimeout},
		{"argv", clis.Discover{Argv: []string{"tool", "models"}}, DiscoveryTimeout},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := discoveryEnvironment(test.spec).timeout; got != test.want {
				t.Errorf("timeout = %v, want %v", got, test.want)
			}
		})
	}
	if DiscoveryTimeout != 3*time.Second {
		t.Errorf("DiscoveryTimeout = %v, want it unchanged at 3s", DiscoveryTimeout)
	}
}
