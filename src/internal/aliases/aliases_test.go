package aliases

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// knownRoles is what the alias package needs to know about roles in a test:
// the membership test and the diagnostic list.
func knownRoles(names ...string) Roles {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	list := append([]string{}, names...)
	return Roles{Known: func(name string) bool { return set[name] }, Names: list}
}

var shippedRoles = knownRoles("session", "orchestrator", "worker", "review", "fast")

// writeAliases writes <root>/aliases.yaml.
func writeAliases(t *testing.T, root, body string) string {
	t.Helper()
	path := filepath.Join(root, "aliases.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func hasWarning(set *Set, substr string) bool {
	for _, w := range set.Warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

func entryNames(set *Set) []string {
	var names []string
	for _, e := range set.List() {
		names = append(names, e.Name)
	}
	return names
}

// R1: with no file the set is exactly the three shipped aliases.
func TestLoad_ShippedDefaults(t *testing.T) {
	set := Load(t.TempDir(), shippedRoles, nil)
	if len(set.Warnings) != 0 {
		t.Errorf("warnings = %v", set.Warnings)
	}
	want := []Entry{
		{"quick", "fast", SourceShipped},
		{"research", "session", SourceShipped},
		{"think", "session", SourceShipped},
	}
	if got := set.List(); !reflect.DeepEqual(got, want) {
		t.Errorf("List() = %+v, want %+v", got, want)
	}
	if names := set.EffectiveNames(); !reflect.DeepEqual(names, []string{"quick", "research", "think"}) {
		t.Errorf("EffectiveNames() = %v", names)
	}
	if role, ok := set.Lookup("quick"); !ok || role != "fast" {
		t.Errorf("Lookup(quick) = %q, %v", role, ok)
	}
	if _, ok := set.Lookup("session"); ok {
		t.Error("a role name must not be an alias")
	}
	if got := set.ByRole("session"); !reflect.DeepEqual(got, []string{"research", "think"}) {
		t.Errorf("ByRole(session) = %v", got)
	}
	if got := set.ByRole("fast"); !reflect.DeepEqual(got, []string{"quick"}) {
		t.Errorf("ByRole(fast) = %v", got)
	}
	if got := set.ByRole("worker"); len(got) != 0 {
		t.Errorf("ByRole(worker) = %v, want none", got)
	}
}

// R1: a missing root is the shipped defaults only.
func TestLoad_EmptyRootSkipsTheFile(t *testing.T) {
	set := Load("", shippedRoles, nil)
	if len(set.Warnings) != 0 || len(set.EffectiveNames()) != 3 {
		t.Errorf("warnings = %v, effective = %v", set.Warnings, set.EffectiveNames())
	}
}

// R1: the user file adds, repoints and disables.
func TestLoad_Overlay(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  think: null\n  plan: orchestrator\n  quick: worker\n")
	set := Load(root, shippedRoles, nil)
	if len(set.Warnings) != 0 {
		t.Fatalf("warnings = %v", set.Warnings)
	}
	want := []Entry{
		{"plan", "orchestrator", SourceUser},
		{"quick", "worker", SourceUser},
		{"research", "session", SourceShipped},
		{"think", "session", SourceDisabled},
	}
	if got := set.List(); !reflect.DeepEqual(got, want) {
		t.Errorf("List() = %+v, want %+v", got, want)
	}
	if _, ok := set.Lookup("think"); ok {
		t.Error("think is disabled and must not expand")
	}
	if role, ok := set.Lookup("quick"); !ok || role != "worker" {
		t.Errorf("Lookup(quick) = %q, %v, want the user repoint", role, ok)
	}
}

// R2: a file that does not parse is skipped whole with a warning, and the
// shipped defaults still apply.
func TestLoad_MalformedFileIsSkippedWhole(t *testing.T) {
	root := t.TempDir()
	path := writeAliases(t, root, "not: [valid\n")
	set := Load(root, shippedRoles, nil)
	if !hasWarning(set, "skipping "+path+":") {
		t.Errorf("warnings = %v, want a skip naming %s", set.Warnings, path)
	}
	if role, ok := set.Lookup("quick"); !ok || role != "fast" {
		t.Errorf("shipped defaults must survive; Lookup(quick) = %q, %v", role, ok)
	}
}

// R2: a file without the aliases key, or with a non-mapping aliases value, is
// skipped whole.
func TestLoad_WrongShapeIsSkippedWhole(t *testing.T) {
	for name, body := range map[string]string{
		"no key":      "colour: red\n",
		"not mapping": "aliases: [quick]\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := writeAliases(t, root, body)
			set := Load(root, shippedRoles, nil)
			if !hasWarning(set, "skipping "+path+":") {
				t.Errorf("warnings = %v, want a skip naming %s", set.Warnings, path)
			}
			if len(set.EffectiveNames()) != 3 {
				t.Errorf("effective = %v, want the shipped defaults", set.EffectiveNames())
			}
		})
	}
}

// R2: an unknown top-level key is ignored with a warning and the valid entries
// still apply.
func TestLoad_UnknownTopLevelKeyWarns(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "colour: red\naliases:\n  plan: orchestrator\n")
	set := Load(root, shippedRoles, nil)
	if !hasWarning(set, `key "colour" ignored`) {
		t.Errorf("warnings = %v", set.Warnings)
	}
	if role, ok := set.Lookup("plan"); !ok || role != "orchestrator" {
		t.Errorf("Lookup(plan) = %q, %v", role, ok)
	}
}

// R2/R3: bad entries are skipped alone with a warning; the others survive.
func TestLoad_BadEntriesAreSkipped(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, `aliases:
  "bad/name": fast
  "ok-1": "not a role"
  "ok-2": [fast]
  "ok-3": quick
  "ok-5": fast
  review: fast
`)
	set := Load(root, shippedRoles, nil)
	for _, want := range []string{
		`"bad/name" is not a valid alias name`,
		`"ok-1"`,
		`"ok-2" must be a role name or null`,
		`"ok-3" points at "quick", which is not a known role`,
		`"review" is a role`,
	} {
		if !hasWarning(set, want) {
			t.Errorf("warnings = %v, want one containing %q", set.Warnings, want)
		}
	}
	if _, ok := set.Lookup("ok-5"); !ok {
		t.Error("the valid alias ok-5 must survive")
	}
	for _, name := range []string{"bad/name", "ok-1", "ok-2", "ok-3", "review"} {
		if _, ok := set.Lookup(name); ok {
			t.Errorf("%q must not be effective", name)
		}
	}
}

// R3: a registered role wins over a shipped alias silently, and the alias is
// listed as shadowed without a warning.
func TestLoad_ShippedShadowingIsSilent(t *testing.T) {
	root := t.TempDir()
	known := knownRoles("session", "orchestrator", "worker", "review", "fast", "research")
	set := Load(root, known, nil)
	if len(set.Warnings) != 0 {
		t.Errorf("warnings = %v, want none for a shadowed shipped alias", set.Warnings)
	}
	if _, ok := set.Lookup("research"); ok {
		t.Error("a role name shadows the shipped alias")
	}
	var research Entry
	for _, e := range set.List() {
		if e.Name == "research" {
			research = e
		}
	}
	if research != (Entry{"research", "session", SourceShadowed}) {
		t.Errorf("research row = %+v, want a shadowed shipped alias", research)
	}
}

// R3: a reserved command name shadows a shipped alias silently.
func TestLoad_ReservedShadowsShippedAlias(t *testing.T) {
	set := Load(t.TempDir(), shippedRoles, map[string]struct{}{"think": {}})
	if len(set.Warnings) != 0 {
		t.Errorf("warnings = %v", set.Warnings)
	}
	if _, ok := set.Lookup("think"); ok {
		t.Error("a reserved command name must win")
	}
	if got := set.ByRole("session"); !reflect.DeepEqual(got, []string{"research"}) {
		t.Errorf("ByRole(session) = %v", got)
	}
}

// R3: a target that is only an alias is not a role, so it is ineffective.
func TestLoad_NoChains(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  fast-quick: quick\n")
	set := Load(root, shippedRoles, nil)
	if _, ok := set.Lookup("fast-quick"); ok {
		t.Error("an alias must not point at another alias")
	}
	if !hasWarning(set, "not a known role") {
		t.Errorf("warnings = %v", set.Warnings)
	}
}

// R8: add writes a sorted mapping and never touches unrelated entries.
func TestAdd_WritesSortedFile(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  think: null\n")
	if err := Add(root, "plan", "orchestrator", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	want := "aliases:\n  plan: orchestrator\n  think: null\n"
	if got := readFile(t, Path(root)); got != want {
		t.Errorf("aliases.yaml =\n%s\nwant:\n%s", got, want)
	}
	if err := Add(root, "zeta", "worker", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, Path(root)); got != "aliases:\n  plan: orchestrator\n  think: null\n  zeta: worker\n" {
		t.Errorf("keys must be sorted:\n%s", got)
	}
}

// R8: re-adding the same mapping writes nothing.
func TestAdd_Idempotent(t *testing.T) {
	root := t.TempDir()
	if err := Add(root, "plan", "orchestrator", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, Path(root))
	info, err := os.Stat(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := Add(root, "plan", "orchestrator", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, Path(root)); got != before {
		t.Errorf("re-adding changed the file:\n%s\n---\n%s", before, got)
	}
	if after, _ := os.Stat(Path(root)); !after.ModTime().Equal(info.ModTime()) {
		t.Error("re-adding rewrote the file")
	}
}

// R8: adding a shipped alias with its shipped target removes the user entry
// and deletes the file, which re-enables it.
func TestAdd_ShippedTargetRemovesTheEntry(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  quick: null\n")
	if err := Add(root, "quick", "fast", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) {
		t.Errorf("aliases.yaml still exists: %v", err)
	}
	if role, ok := Load(root, shippedRoles, nil).Lookup("quick"); !ok || role != "fast" {
		t.Errorf("quick = %q, %v, want the re-enabled shipped alias", role, ok)
	}
}

// R8: a refused add writes nothing.
func TestAdd_Refusals(t *testing.T) {
	root := t.TempDir()
	reserved := map[string]struct{}{"who": {}}
	known := knownRoles("session", "orchestrator", "worker", "review", "fast", "triage")
	for _, tc := range []struct{ name, role, want string }{
		{"who", "session", `"who" is a gig command and cannot be an alias`},
		{"review", "fast", `"review" is a role and cannot be an alias`},
		{"triage", "fast", `"triage" is a role and cannot be an alias`},
		{"plan", "nope", `"nope" is not a known role (known: session, orchestrator, worker, review, fast, triage)`},
	} {
		err := Add(root, tc.name, tc.role, known, reserved)
		if err == nil || err.Error() != tc.want {
			t.Errorf("Add(%s, %s) = %v, want %q", tc.name, tc.role, err, tc.want)
		}
	}
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) {
		t.Errorf("a refused add must not write: %v", err)
	}
}

// R9: rm removes a user alias, disables a shipped one, and refuses a name that
// is neither.
func TestRemove(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  plan: orchestrator\n  quick: worker\n")
	if err := Remove(root, "plan", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if err := Remove(root, "quick", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, Path(root)), "aliases:\n  quick: null\n"; got != want {
		t.Errorf("after removing plan and quick, file =\n%s\nwant:\n%s", got, want)
	}
	if role, ok := Load(root, shippedRoles, nil).Lookup("quick"); ok {
		t.Errorf("quick still expands to %q", role)
	}
}

// R9: removing a user-only alias that was the last entry deletes the file.
func TestRemove_DeletesEmptyFile(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  plan: orchestrator\n")
	if err := Remove(root, "plan", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(root)); !os.IsNotExist(err) {
		t.Errorf("aliases.yaml still exists: %v", err)
	}
}

// R9: an already-disabled shipped alias needs no write.
func TestRemove_AlreadyDisabled(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, "aliases:\n  think: null\n")
	before := readFile(t, Path(root))
	info, _ := os.Stat(Path(root))
	if err := Remove(root, "think", shippedRoles, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, Path(root)); got != before {
		t.Errorf("file changed to %q", got)
	}
	if after, _ := os.Stat(Path(root)); !after.ModTime().Equal(info.ModTime()) {
		t.Error("an already-disabled alias was rewritten")
	}
}

// R9: a name that is neither shipped nor a user entry is refused.
func TestRemove_NotAnAlias(t *testing.T) {
	err := Remove(t.TempDir(), "nope", shippedRoles, nil)
	if err == nil || err.Error() != `"nope" is not an alias` {
		t.Errorf("Remove(nope) = %v", err)
	}
}

// R10: a file the reader skipped parts of is never rewritten.
func TestWrites_RefuseToRewriteSkippedContent(t *testing.T) {
	for name, body := range map[string]string{
		"unknown key":     "colour: red\n",
		"bad entry":       "aliases:\n  x: quick\n",
		"malformed":       "not: [valid\n",
		"wrong shape":     "aliases: [quick]\n",
		"bad value":       "aliases:\n  x: [fast]\n",
		"invalid alias":   "aliases:\n  \"bad/name\": fast\n",
		"second document": "aliases:\n  plan: orchestrator\n---\naliases:\n  triage: worker\n",
		"duplicate alias": "aliases:\n  plan: orchestrator\n  plan: worker\n",
		"duplicate key":   "aliases: {plan: orchestrator}\naliases: {triage: worker}\n",
		"typed value":     "aliases:\n  study: false\n",
	} {
		t.Run(name, func(t *testing.T) {
			for _, op := range []struct {
				name string
				fn   func(string) error
			}{
				{"add", func(root string) error { return Add(root, "plan", "orchestrator", shippedRoles, nil) }},
				{"rm", func(root string) error { return Remove(root, "quick", shippedRoles, nil) }},
			} {
				root := t.TempDir()
				path := writeAliases(t, root, body)
				err := op.fn(root)
				if err == nil || !strings.HasPrefix(err.Error(), "cannot update "+path+": ") || !strings.HasSuffix(err.Error(), "; fix or remove the file first") {
					t.Errorf("%s = %v, want the cannot-update message", op.name, err)
				}
				if got := readFile(t, path); got != body {
					t.Errorf("%s changed the file to %q", op.name, got)
				}
			}
		})
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// R2: a second YAML document is not silently dropped; the file is skipped
// whole so a later rewrite cannot erase it.
func TestLoad_SecondDocumentSkipsTheWholeFile(t *testing.T) {
	root := t.TempDir()
	path := writeAliases(t, root, "aliases:\n  plan: orchestrator\n---\naliases:\n  triage: worker\n")
	set := Load(root, shippedRoles, nil)
	if !hasWarning(set, "skipping "+path+": multiple YAML documents") {
		t.Errorf("warnings = %v, want a whole-file skip for a second document", set.Warnings)
	}
	if _, ok := set.Lookup("plan"); ok {
		t.Error("a skipped whole file must not contribute entries")
	}
}

// R2/R10: a duplicate key at either level is a reader warning, so add and rm
// refuse to rewrite the file.
func TestLoad_DuplicateKeysWarn(t *testing.T) {
	for name, body := range map[string]string{
		"alias":     "aliases:\n  plan: orchestrator\n  plan: worker\n",
		"top level": "aliases: {plan: orchestrator}\naliases: {triage: worker}\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeAliases(t, root, body)
			set := Load(root, shippedRoles, nil)
			if !hasWarning(set, "repeated") && !hasWarning(set, "duplicate") {
				t.Errorf("warnings = %v, want a duplicate/repeated-key warning", set.Warnings)
			}
		})
	}
}

// R1/R2: keys must be plain strings and values plain strings or null. Alias,
// anchor, bool and other typed nodes are skipped alone with a warning.
func TestLoad_NodeTypesAreChecked(t *testing.T) {
	root := t.TempDir()
	writeAliases(t, root, `aliases:
  study: false
  plain: session
  "anchored-value": &v session
  &k plan: worker
  "alias-value": *v
  ? [sequence-key]
  : worker
`)
	set := Load(root, shippedRoles, nil)
	for _, want := range []string{
		`"study" must be a role name or null`,
		`"anchored-value" must be a role name or null`,
		`"alias-value" must be a role name or null`,
		"must be a plain string",
	} {
		if !hasWarning(set, want) {
			t.Errorf("warnings = %v, want one containing %q", set.Warnings, want)
		}
	}
	for _, name := range []string{"study", "anchored-value", "alias-value"} {
		if _, ok := set.Lookup(name); ok {
			t.Errorf("%q must not be effective", name)
		}
	}
	if role, ok := set.Lookup("plain"); !ok || role != "session" {
		t.Errorf("the valid sibling plain = %q, %v, want session", role, ok)
	}
}

// R10: a whole-file parse refusal carries the same "skipping <path>:" text
// that `gig alias ls` warns with.
func TestRefuseUpdate_UsesTheSameSkipWarningAsLoad(t *testing.T) {
	root := t.TempDir()
	path := writeAliases(t, root, "not: [valid\n")
	set := Load(root, shippedRoles, nil)
	if len(set.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one", set.Warnings)
	}
	err := Add(root, "plan", "orchestrator", shippedRoles, nil)
	want := "cannot update " + path + ": " + set.Warnings[0] + "; fix or remove the file first"
	if err == nil || err.Error() != want {
		t.Errorf("Add = %v, want %q", err, want)
	}
}

// R2: the enclosing types are checked too. A document or aliases value that is
// not a plain mapping, an alias-node key, and a custom-tagged key all skip the
// whole file, so a rewrite refuses instead of acting on what it half-read.
func TestLoad_EnclosingTypesAreChecked(t *testing.T) {
	for name, body := range map[string]string{
		"alias node key":  "other: &aliases word\n*aliases: {plan: worker}\n",
		"tagged key":      "!other aliases: {plan: worker}\n",
		"aliases as set":  "aliases: !!set {quick: null}\n",
		"tagged document": "!other\nplan: worker\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := writeAliases(t, root, body)
			set := Load(root, shippedRoles, nil)
			if !hasWarning(set, "skipping "+path+":") {
				t.Errorf("warnings = %v, want a whole-file skip naming %s", set.Warnings, path)
			}
			if _, ok := set.Lookup("plan"); ok {
				t.Error("a skipped whole file must not contribute entries")
			}
			if role, ok := set.Lookup("quick"); !ok || role != "fast" {
				t.Errorf("quick = %q, %v, want the shipped default to survive", role, ok)
			}
			err := Add(root, "extra", "worker", shippedRoles, nil)
			if err == nil || !strings.HasPrefix(err.Error(), "cannot update "+path+": skipping "+path+":") {
				t.Errorf("Add = %v, want the cannot-update refusal carrying the skip warning", err)
			}
			if got := readFile(t, path); got != body {
				t.Errorf("a refused add changed the file to %q", got)
			}
		})
	}
}
