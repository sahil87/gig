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
	"github.com/sahil87/gig/internal/proc"
)

// lookupEnv points the state dir and HOME at temp dirs and returns the state
// dir the cache lives in.
func lookupEnv(t *testing.T) string {
	t.Helper()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("HOME", t.TempDir())
	return filepath.Join(state, "gig")
}

// counted writes a script that counts its runs in the returned file, then runs body.
func counted(t *testing.T, body string) (path, counter string) {
	t.Helper()
	counter = filepath.Join(t.TempDir(), "count")
	return script(t, "echo run >> "+counter+"\n"+body), counter
}

func runs(counter string) int {
	data, _ := os.ReadFile(counter)
	return strings.Count(string(data), "run\n")
}

const twoModels = `printf '[{"id":"m1","label":"One","default":true},{"id":"m2"}]'` + "\n"

func TestLookupMissHitRefresh(t *testing.T) {
	state := lookupEnv(t)
	path, counter := counted(t, twoModels)
	def := argvDef("x", []string{path}, "def", "low", "high")

	first := Lookup([]*clis.Definition{def}, Options{})[0]
	if first.From != FromDiscovered || first.Discovery != DiscoveryCommand || first.FetchedAt == "" || !first.Answered || len(first.Warnings) != 0 {
		t.Fatalf("first = %+v", first)
	}
	if !reflect.DeepEqual(ids(first.Models), []string{"m1", "m2", "def"}) || runs(counter) != 1 {
		t.Fatalf("models %v after %d runs", ids(first.Models), runs(counter))
	}
	if _, err := os.Stat(filepath.Join(state, "models", "x.json")); err != nil {
		t.Fatalf("no cache file: %v", err)
	}

	second := Lookup([]*clis.Definition{def}, Options{})[0]
	if second.From != FromCache || second.FetchedAt != first.FetchedAt || runs(counter) != 1 || !second.Answered {
		t.Errorf("second = %+v after %d runs", second, runs(counter))
	}
	if !reflect.DeepEqual(second.Models, first.Models) {
		t.Errorf("cached models %+v differ from discovered %+v", second.Models, first.Models)
	}

	third := Lookup([]*clis.Definition{def}, Options{Refresh: true})[0]
	if third.From != FromDiscovered || runs(counter) != 2 {
		t.Errorf("--refresh: from %q after %d runs", third.From, runs(counter))
	}
}

func TestLookupExpiryUsesTheClock(t *testing.T) {
	state := lookupEnv(t)
	path, counter := counted(t, twoModels)
	def := argvDef("x", []string{path}, "")
	Lookup([]*clis.Definition{def}, Options{})
	if runs(counter) != 1 {
		t.Fatal("setup")
	}
	if a := Lookup([]*clis.Definition{def}, Options{Now: time.Now().Add(23 * time.Hour)})[0]; a.From != FromCache {
		t.Errorf("23 h on: from %q", a.From)
	}
	if a := Lookup([]*clis.Definition{def}, Options{Now: time.Now().Add(25 * time.Hour)})[0]; a.From != FromDiscovered || runs(counter) != 2 {
		t.Errorf("25 h on: from %q after %d runs", a.From, runs(counter))
	}
	_ = state
}

func TestLookupFailureIsNotCachedAndFallsBackToTheDefinition(t *testing.T) {
	state := lookupEnv(t)
	path, _ := counted(t, "echo boom >&2\nexit 3\n")
	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "def", "low")}, Options{})[0]
	if a.From != FromDefinition || a.Answered || a.FetchedAt != "" || a.Err == nil {
		t.Fatalf("answer = %+v", a)
	}
	if !reflect.DeepEqual(ids(a.Models), []string{"def"}) || a.Models[0].Source != SourceDefinition {
		t.Errorf("models = %+v, want the definition's", a.Models)
	}
	if len(a.Warnings) != 1 || !strings.HasPrefix(a.Warnings[0], "x: model discovery failed: ") ||
		!strings.HasSuffix(a.Warnings[0], "; showing the models in its definition") || !strings.Contains(a.Warnings[0], "boom") {
		t.Errorf("warnings = %q", a.Warnings)
	}
	if _, err := os.Stat(filepath.Join(state, "models", "x.json")); !os.IsNotExist(err) {
		t.Errorf("a failure wrote the cache: %v", err)
	}
}

func TestLookupStaleEntryServedOnFailureAndLeftAlone(t *testing.T) {
	state := lookupEnv(t)
	path, _ := counted(t, "exit 1\n")
	spec := clis.Discover{Argv: []string{path}}
	old := time.Now().UTC().Add(-30 * time.Hour).Truncate(time.Second)
	e := Entry{Schema: 1, CLI: "x", FetchedAt: old, Discover: spec, Models: []Row{{ID: "cached", Efforts: []string{}, Source: SourceTool}}}
	if err := writeEntry(entryPath(state, "x"), e); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(entryPath(state, "x"))

	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "def")}, Options{})[0]
	if a.From != FromStaleCache || !a.Answered || a.FetchedAt != old.Format(time.RFC3339) {
		t.Fatalf("answer = %+v", a)
	}
	if !reflect.DeepEqual(ids(a.Models), []string{"cached", "def"}) {
		t.Errorf("models = %v, want the cached rows merged with the definition's", ids(a.Models))
	}
	want := "x: model discovery failed: "
	if len(a.Warnings) != 1 || !strings.HasPrefix(a.Warnings[0], want) || !strings.HasSuffix(a.Warnings[0], "; using models cached at "+old.Format(time.RFC3339)) {
		t.Errorf("warnings = %q", a.Warnings)
	}
	if after, _ := os.ReadFile(entryPath(state, "x")); string(after) != string(before) {
		t.Error("the stale entry was rewritten")
	}
}

func TestLookupAStaleEntryForAnotherSpecIsNotUsed(t *testing.T) {
	state := lookupEnv(t)
	path, _ := counted(t, "exit 1\n")
	e := Entry{Schema: 1, CLI: "x", FetchedAt: time.Now().Add(-30 * time.Hour), Discover: clis.Discover{Argv: []string{"/else"}}, Models: []Row{{ID: "cached"}}}
	writeEntry(entryPath(state, "x"), e)
	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "def")}, Options{})[0]
	if a.From != FromDefinition || a.Answered || findRow(a.Models, "cached") != nil {
		t.Errorf("answer = %+v", a)
	}
}

func TestLookupMergesOnEveryReadSoDefinitionEditsShowAtOnce(t *testing.T) {
	lookupEnv(t)
	path, counter := counted(t, twoModels)
	Lookup([]*clis.Definition{argvDef("x", []string{path}, "old-model")}, Options{})
	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "new-model", "high")}, Options{})[0]
	if a.From != FromCache || runs(counter) != 1 {
		t.Fatalf("from %q after %d runs", a.From, runs(counter))
	}
	if findRow(a.Models, "new-model") == nil || findRow(a.Models, "old-model") != nil {
		t.Errorf("models = %v, want the edited definition's model without a refresh", ids(a.Models))
	}
	if m2 := findRow(a.Models, "m2"); !reflect.DeepEqual(m2.Efforts, []string{"high"}) {
		t.Errorf("m2 = %+v, want the edited can.effort", m2)
	}
}

func TestLookupACLIWithoutDiscoveryIsAnsweredFromItsDefinition(t *testing.T) {
	state := lookupEnv(t)
	a := Lookup([]*clis.Definition{argvDef("plain", nil, "m")}, Options{Refresh: true})[0]
	if a.From != FromDefinition || a.Discovery != DiscoveryNone || !a.Answered || len(a.Warnings) != 0 || a.Err != nil || a.FetchedAt != "" {
		t.Errorf("answer = %+v", a)
	}
	if _, err := os.Stat(filepath.Join(state, "models")); !os.IsNotExist(err) {
		t.Errorf("a CLI without discovery touched the state dir: %v", err)
	}
	if a.Models == nil {
		t.Error("models must be an empty list, never nil")
	}
	if none := Lookup([]*clis.Definition{argvDef("bare", nil, "")}, Options{})[0]; none.Models == nil || len(none.Models) != 0 {
		t.Errorf("models = %#v, want []", none.Models)
	}
}

func TestLookupDiscoveryNamesTheReaderOrCommand(t *testing.T) {
	lookupEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	claude := shippedDef(t, "claude")
	a := Lookup([]*clis.Definition{claude}, Options{})[0]
	if a.Discovery != "claude" || a.From != FromDiscovered {
		t.Errorf("claude = %+v", a)
	}
}

func TestLookupKeepsRequestOrder(t *testing.T) {
	lookupEnv(t)
	path, _ := counted(t, twoModels)
	got := Lookup([]*clis.Definition{argvDef("b", []string{path}, ""), argvDef("a", nil, ""), argvDef("c", []string{path}, "")}, Options{})
	var names []string
	for _, a := range got {
		names = append(names, a.CLI)
	}
	if !reflect.DeepEqual(names, []string{"b", "a", "c"}) {
		t.Errorf("order = %v", names)
	}
}

func TestLookupRunsDiscoveriesConcurrently(t *testing.T) {
	lookupEnv(t)
	slow, _ := counted(t, "sleep 1\nprintf '[]'\n")
	defs := []*clis.Definition{
		argvDef("a", []string{slow}, ""), argvDef("b", []string{slow}, ""), argvDef("c", []string{slow}, ""),
	}
	start := time.Now()
	answers := Lookup(defs, Options{})
	if elapsed := time.Since(start); elapsed > 2200*time.Millisecond {
		t.Errorf("three 1 s discoveries took %v, want about one second (concurrent)", elapsed)
	}
	for _, a := range answers {
		if a.From != FromDiscovered {
			t.Errorf("%s: %+v", a.CLI, a)
		}
	}
}

func TestLookupASlowCLITimesOutAndOthersStillAnswer(t *testing.T) {
	lookupEnv(t)
	slow, _ := counted(t, "sleep 10\n")
	good, _ := counted(t, twoModels)
	start := time.Now()
	got := Lookup([]*clis.Definition{argvDef("slow", []string{slow}, "d"), argvDef("good", []string{good}, "")}, Options{})
	if time.Since(start) > 6*time.Second {
		t.Error("the slow discovery was not bounded")
	}
	if got[0].From != FromDefinition || !strings.Contains(got[0].Warnings[0], "timed out after 3s") {
		t.Errorf("slow = %+v", got[0])
	}
	if got[1].From != FromDiscovered || !got[1].Answered {
		t.Errorf("good = %+v", got[1])
	}
}

func TestLookupPartialRowsWithAnErrorAreShownButNotCached(t *testing.T) {
	state := lookupEnv(t)
	directory := t.TempDir()
	writeTestFile(t, filepath.Join(directory, "settings.json"), `{broken`)
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	a := Lookup([]*clis.Definition{shippedDef(t, "claude")}, Options{})[0]
	if findRow(a.Models, "opus") == nil {
		t.Errorf("models = %v, want the aliases the reader returned", ids(a.Models))
	}
	if a.Answered || len(a.Warnings) != 1 || !strings.Contains(a.Warnings[0], "settings.json") {
		t.Errorf("answer = %+v, want a failure with one warning naming settings.json", a)
	}
	if _, err := os.Stat(filepath.Join(state, "models", "claude.json")); !os.IsNotExist(err) {
		t.Errorf("a failed discovery was cached: %v", err)
	}
}

func TestLookupACorruptEntryIsAMissWithAWarning(t *testing.T) {
	state := lookupEnv(t)
	path, counter := counted(t, twoModels)
	file := writeTestFile(t, entryPath(state, "x"), "{nope")
	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "")}, Options{})[0]
	if a.From != FromDiscovered || runs(counter) != 1 || len(a.Warnings) != 1 || !strings.Contains(a.Warnings[0], file) {
		t.Errorf("answer = %+v after %d runs", a, runs(counter))
	}
	if e, err := readEntry(file); err != nil || e == nil {
		t.Errorf("the corrupt entry was not replaced: %v", err)
	}
}

func TestLookupAnUnwritableStateDirWarnsAndStillAnswers(t *testing.T) {
	blocker := writeTestFile(t, filepath.Join(t.TempDir(), "file"), "x")
	t.Setenv("XDG_STATE_HOME", blocker)
	t.Setenv("HOME", t.TempDir())
	path, _ := counted(t, twoModels)
	a := Lookup([]*clis.Definition{argvDef("x", []string{path}, "")}, Options{})[0]
	if a.From != FromDiscovered || !a.Answered || findRow(a.Models, "m1") == nil {
		t.Errorf("answer = %+v", a)
	}
	if len(a.Warnings) == 0 || !strings.Contains(strings.Join(a.Warnings, "\n"), "cache") {
		t.Errorf("warnings = %q, want one about the cache", a.Warnings)
	}
}

func TestLookupStopsDiscoveryWhenItsContextEnds(t *testing.T) {
	state := lookupEnv(t)
	marks := t.TempDir()
	// The discovery and a process it started in the background both mark
	// a file after a second, unless they are killed first.
	slow := script(t, "(sleep 1; echo late > "+filepath.Join(marks, "background")+") &\nsleep 1\necho late > "+filepath.Join(marks, "discovery")+"\n"+twoModels)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	got := Lookup([]*clis.Definition{argvDef("slow", []string{slow}, "d")}, Options{Context: ctx})[0]
	if elapsed := time.Since(start); elapsed > 700*time.Millisecond {
		t.Errorf("Lookup returned %v after its context ended", elapsed)
	}
	if got.Answered || got.Err == nil {
		t.Errorf("a cancelled discovery answered: %+v", got)
	}
	time.Sleep(1500 * time.Millisecond)
	for _, name := range []string{"discovery", "background"} {
		if _, err := os.Stat(filepath.Join(marks, name)); err == nil {
			t.Errorf("the %s process outlived the cancelled lookup", name)
		}
	}
	if _, err := os.Stat(filepath.Join(state, "models", "slow.json")); err == nil {
		t.Error("a cancelled discovery was cached")
	}
}

func TestLookupStartsNoDiscoveryAfterItsReaperStopped(t *testing.T) {
	lookupEnv(t)
	path, counter := counted(t, twoModels)
	reaper := &proc.Reaper{}
	reaper.Stop(time.Second)
	got := Lookup([]*clis.Definition{argvDef("x", []string{path}, "")}, Options{Reaper: reaper})[0]
	if runs(counter) != 0 || got.Answered {
		t.Errorf("discovery ran %d times after the reaper stopped: %+v", runs(counter), got)
	}
}

func TestLookupCountsItsDiscoveryProcess(t *testing.T) {
	lookupEnv(t)
	slow := script(t, "sleep 1\n"+twoModels)
	reaper := &proc.Reaper{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		Lookup([]*clis.Definition{argvDef("slow", []string{slow}, "")}, Options{Context: ctx, Reaper: reaper})
		close(done)
	}()
	time.Sleep(200 * time.Millisecond)
	if reaper.Stop(50 * time.Millisecond) {
		t.Error("Stop reported no process while discovery was running")
	}
	cancel()
	if !reaper.Stop(time.Second) {
		t.Error("the killed discovery process was not reaped within a second")
	}
	<-done
}
