package models

import (
	"reflect"
	"testing"
	"time"
)

func TestKnown(t *testing.T) {
	path, counter := counted(t, twoModels)
	for _, tc := range []struct {
		name      string
		wantCache bool
	}{
		{"current entry", true},
		{"stale entry", true},
		{"missing entry", false},
		{"corrupt entry", false},
		{"other spec", false},
		{"no discover key", false},
		{"no usable state dir", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := lookupEnv(t)
			def := argvDef("x", []string{path}, "def", "high")
			entry := sampleEntry(time.Now())
			entry.Discover = *def.Discover
			switch tc.name {
			case "stale entry":
				entry.FetchedAt = time.Unix(0, 0)
			case "other spec":
				entry.Discover.Argv = []string{path, "--other"}
			case "no discover key":
				def.Discover = nil
			case "no usable state dir":
				t.Setenv("HOME", "")
				t.Setenv("XDG_STATE_HOME", "")
			}
			cache := entryPath(state, def.Name)
			switch tc.name {
			case "missing entry":
			case "corrupt entry":
				writeTestFile(t, cache, "corrupt JSON")
			default:
				if err := writeEntry(cache, entry); err != nil {
					t.Fatal(err)
				}
			}

			want := []Row{{ID: "def", Label: "def", Efforts: []string{"high"}, Source: SourceDefinition}}
			if tc.wantCache {
				want = append([]Row{{ID: "m1", Label: "One", Efforts: []string{"low"}, Default: true, Source: SourceTool}}, want...)
			}
			if got := Known(def); !reflect.DeepEqual(got, want) {
				t.Errorf("Known = %+v, want %+v", got, want)
			}
		})
	}
	if got := runs(counter); got != 0 {
		t.Errorf("Known ran discovery %d times", got)
	}
}
