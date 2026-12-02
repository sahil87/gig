package models

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sahil87/gig/internal/clis"
)

func TestCacheTTLIsTwentyFourHours(t *testing.T) {
	if CacheTTL != 24*time.Hour {
		t.Errorf("CacheTTL = %v", CacheTTL)
	}
}

func TestStateDir(t *testing.T) {
	home := t.TempDir()
	abs := t.TempDir()
	for _, test := range []struct {
		name, xdg, want string
		unsetXDG        bool
	}{
		{"absolute XDG_STATE_HOME", abs, filepath.Join(abs, "gig"), false},
		{"unset", "", filepath.Join(home, ".local", "state", "gig"), true},
		{"empty", "", filepath.Join(home, ".local", "state", "gig"), false},
		{"relative is ignored", "relative/state", filepath.Join(home, ".local", "state", "gig"), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("HOME", home)
			t.Setenv("XDG_STATE_HOME", test.xdg)
			if test.unsetXDG {
				os.Unsetenv("XDG_STATE_HOME")
			}
			got, err := StateDir()
			if err != nil || got != test.want {
				t.Errorf("StateDir() = %q, %v, want %q", got, err, test.want)
			}
		})
	}
}

func TestStateDirWithoutAnyHomeIsAnError(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	if got, err := StateDir(); err == nil {
		t.Errorf("StateDir() = %q, want an error with neither HOME nor XDG_STATE_HOME", got)
	}
	// An absolute XDG_STATE_HOME needs no HOME.
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if _, err := StateDir(); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestEntryPathIsOneFilePerCLI(t *testing.T) {
	if got := entryPath("/s/gig", "codex"); got != filepath.Join("/s/gig", "models", "codex.json") {
		t.Errorf("entryPath = %q", got)
	}
}

func sampleEntry(at time.Time) Entry {
	return Entry{
		Schema:    1,
		CLI:       "x",
		FetchedAt: at,
		Discover:  clis.Discover{Argv: []string{"lister", "--json"}},
		Default:   "m1",
		Models:    []Row{{ID: "m1", Label: "One", Efforts: []string{"low"}, Default: false, Source: SourceTool}},
	}
}

func TestEntryRoundTripAndFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gig", "models", "x.json")
	at := time.Date(2026, 12, 2, 9, 14, 3, 0, time.UTC)
	if err := writeEntry(path, sampleEntry(at)); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{`"schema": 1`, `"cli": "x"`, `"fetched_at": "2026-12-02T09:14:03Z"`, `"argv"`, `"default": "m1"`, `"models"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("entry lacks %s:\n%s", want, data)
		}
	}
	got, err := readEntry(path)
	if err != nil || got == nil {
		t.Fatalf("readEntry = %v, %v", got, err)
	}
	if want := sampleEntry(at); !reflect.DeepEqual(*got, want) {
		t.Errorf("round trip = %+v, want %+v", *got, want)
	}
}

func TestWriteEntryIsAtomicAndLeavesNoTempFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gig", "models")
	path := filepath.Join(dir, "x.json")
	for i := 0; i < 3; i++ {
		if err := writeEntry(path, sampleEntry(time.Now())); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 || files[0].Name() != "x.json" {
		t.Errorf("dir holds %v, want only x.json", files)
	}
}

func TestReadEntryMissingIsNotAnError(t *testing.T) {
	if e, err := readEntry(filepath.Join(t.TempDir(), "none.json")); e != nil || err != nil {
		t.Errorf("readEntry = %v, %v, want nil, nil", e, err)
	}
}

func TestReadEntryCorruptOrUnsupportedIsAnError(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"corrupt.json": "{not json",
		"empty.json":   "",
		"future.json":  `{"schema":99,"cli":"x","fetched_at":"2026-12-02T09:14:03Z","models":[]}`,
		"nodate.json":  `{"schema":1,"cli":"x","models":[]}`,
	} {
		path := writeTestFile(t, filepath.Join(dir, name), body)
		if e, err := readEntry(path); err == nil || e != nil {
			t.Errorf("%s: readEntry = %v, %v, want an error", name, e, err)
		} else if !strings.Contains(err.Error(), path) {
			t.Errorf("%s: err = %v, want it to name the file", name, err)
		}
	}
}

func TestFreshnessBoundary(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	spec := clis.Discover{Argv: []string{"lister", "--json"}}
	for _, test := range []struct {
		age  time.Duration
		want bool
	}{
		{0, true},
		{23 * time.Hour, true},
		{24*time.Hour - time.Second, true},
		{24 * time.Hour, false},
		{25 * time.Hour, false},
		{-time.Hour, false}, // from the future: a clock that jumped is not a fresh entry
	} {
		e := sampleEntry(now.Add(-test.age))
		if got := e.fresh(spec, now); got != test.want {
			t.Errorf("age %v: fresh = %v, want %v", test.age, got, test.want)
		}
	}
}

func TestFreshnessNeedsTheSameDiscoverSpec(t *testing.T) {
	now := time.Now()
	e := sampleEntry(now)
	for _, test := range []struct {
		name string
		spec clis.Discover
		want bool
	}{
		{"same", clis.Discover{Argv: []string{"lister", "--json"}}, true},
		{"different argv", clis.Discover{Argv: []string{"lister", "--other"}}, false},
		{"longer argv", clis.Discover{Argv: []string{"lister", "--json", "x"}}, false},
		{"a reader instead", clis.Discover{Reader: "codex"}, false},
		{"empty", clis.Discover{}, false},
	} {
		if got := e.fresh(test.spec, now); got != test.want {
			t.Errorf("%s: fresh = %v, want %v", test.name, got, test.want)
		}
		if got := e.sameSpec(test.spec); got != test.want {
			t.Errorf("%s: sameSpec = %v, want %v", test.name, got, test.want)
		}
	}
	reader := sampleEntry(now)
	reader.Discover = clis.Discover{Reader: "codex"}
	if !reader.fresh(clis.Discover{Reader: "codex"}, now) || reader.fresh(clis.Discover{Reader: "claude"}, now) {
		t.Error("reader specs compare by reader name")
	}
}

func TestWrittenFetchedAtIsWholeSecondsUTC(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	path := script(t, `printf '[{"id":"a"}]'`)
	Lookup([]*clis.Definition{argvDef("x", []string{path}, "")}, Options{})
	dir, _ := StateDir()
	data, err := os.ReadFile(entryPath(dir, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`"fetched_at": "\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ"`).Match(data) {
		t.Errorf("fetched_at is not RFC3339 UTC seconds:\n%s", data)
	}
}
