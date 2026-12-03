package roles

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeRoleFile writes <root>/roles.d/<name>.yaml.
func writeRoleFile(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, "roles.d", name+".yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func hasWarning(r *Registry, substr string) bool {
	for _, w := range r.Warnings {
		if strings.Contains(w, substr) {
			return true
		}
	}
	return false
}

// A missing roles.d/ is empty: only the shipped roles are known.
func TestLoad_MissingDirIsEmpty(t *testing.T) {
	r := Load(t.TempDir())
	if len(r.Warnings) != 0 {
		t.Errorf("warnings = %v", r.Warnings)
	}
	if !r.Known("review") || r.Known("triage") || r.IsRegistered("review") {
		t.Errorf("known/registered wrong for an empty registry")
	}
	if got := len(r.List()); got != 5 {
		t.Errorf("List() has %d entries, want the 5 shipped", got)
	}
}

func TestLoad_ReadsRolesAndAbout(t *testing.T) {
	root := t.TempDir()
	writeRoleFile(t, root, "fab", "roles:\n  triage: { about: \"sorts things\" }\n  plan: {}\n")
	r := Load(root)
	if len(r.Warnings) != 0 {
		t.Fatalf("warnings = %v", r.Warnings)
	}
	for _, name := range []string{"triage", "plan"} {
		if !r.Known(name) || !r.IsRegistered(name) {
			t.Errorf("%s must be known and registered", name)
		}
	}
	if got := r.Owners("triage"); !reflect.DeepEqual(got, []string{"fab"}) {
		t.Errorf("Owners(triage) = %v", got)
	}
	if got := r.Owners("ghost"); len(got) != 0 {
		t.Errorf("Owners(ghost) = %v", got)
	}
}

// Reading is fail-open per file and per entry, with a warning each.
func TestLoad_FailOpen(t *testing.T) {
	root := t.TempDir()
	writeRoleFile(t, root, "bad", ": : :")
	writeRoleFile(t, root, "bad name", "roles: { x: {} }\n")
	writeRoleFile(t, root, "fab", "roles:\n  review: {}\n  triage: { about: t }\n  \"bad/key\": {}\n")
	writeRoleFile(t, root, "extra", "colour: red\nroles:\n  one: { about: a, colour: red }\n")
	r := Load(root)

	if !r.Known("triage") || !r.Known("one") {
		t.Error("valid entries must survive")
	}
	if r.IsRegistered("review") || r.Known("bad/key") || r.Known("x") {
		t.Error("shipped, invalid and skipped-file roles must not be registered")
	}
	for _, want := range []string{
		"bad.yaml",
		"bad name",
		`roles.d/fab.yaml: "review" is a shipped role; ignored`,
		"bad/key",
		"colour",
	} {
		if !hasWarning(r, want) {
			t.Errorf("no warning mentions %q: %v", want, r.Warnings)
		}
	}
}

func TestLoad_ListOrderingAndOwners(t *testing.T) {
	root := t.TempDir()
	writeRoleFile(t, root, "hexokit", "roles:\n  triage: { about: \"from hexokit\" }\n  operator: {}\n")
	writeRoleFile(t, root, "fab", "roles:\n  triage: {}\n  ship: { about: \"ships\" }\n")
	r := Load(root)

	var names []string
	for _, e := range r.List() {
		names = append(names, e.Name)
	}
	want := []string{"session", "orchestrator", "worker", "review", "quick", "operator", "ship", "triage"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("order = %v, want shipped first then alphabetical %v", names, want)
	}

	session := r.List()[0]
	if session.Source != SourceShipped || !reflect.DeepEqual(session.By, []string{"gig"}) || session.About != "who you talk to" {
		t.Errorf("session = %+v", session)
	}
	var triage Entry
	for _, e := range r.List() {
		if e.Name == "triage" {
			triage = e
		}
	}
	// fab owns triage with no about; hexokit's is the first non-empty one.
	if triage.Source != SourceRegistered || !reflect.DeepEqual(triage.By, []string{"fab", "hexokit"}) || triage.About != "from hexokit" {
		t.Errorf("triage = %+v", triage)
	}
	if got := r.RegisteredNames(); !reflect.DeepEqual(got, []string{"operator", "ship", "triage"}) {
		t.Errorf("RegisteredNames = %v", got)
	}
}

func TestAdd_IsIdempotentAndTouchesOnlyItsFile(t *testing.T) {
	root := t.TempDir()
	other := writeRoleFile(t, root, "hexokit", "roles:\n  operator: {}\n")
	otherBefore, _ := os.ReadFile(other)

	if err := Add(root, "triage", "fab", "sorts things", nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "roles.d", "fab.yaml")
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Add(root, "triage", "fab", "sorts things", nil); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Errorf("re-adding changed the file:\n%s\n---\n%s", first, second)
	}
	if got, _ := os.ReadFile(other); string(got) != string(otherBefore) {
		t.Error("another tool's file was touched")
	}

	// A different about replaces the stored one; other roles in the file stay.
	if err := Add(root, "plan", "fab", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := Add(root, "triage", "fab", "new text", nil); err != nil {
		t.Fatal(err)
	}
	r := Load(root)
	for _, e := range r.List() {
		if e.Name == "triage" && e.About != "new text" {
			t.Errorf("about = %q, want replaced", e.About)
		}
	}
	if !r.IsRegistered("plan") {
		t.Error("plan was lost")
	}
}

func TestAdd_RefusesShippedAndMalformedFile(t *testing.T) {
	root := t.TempDir()
	if err := Add(root, "review", "fab", "", nil); err == nil || !strings.Contains(err.Error(), `"review" is a shipped role and cannot be registered`) {
		t.Errorf("shipped: err = %v", err)
	}
	if exists(filepath.Join(root, "roles.d", "fab.yaml")) {
		t.Error("a refused add must not write")
	}
	path := writeRoleFile(t, root, "fab", ": : :")
	if err := Add(root, "triage", "fab", "", nil); err == nil {
		t.Error("add over a malformed file must fail rather than discard it")
	}
	if got, _ := os.ReadFile(path); string(got) != ": : :" {
		t.Errorf("malformed file was rewritten: %q", got)
	}
}

func TestAdd_RefusesReservedName(t *testing.T) {
	root := t.TempDir()
	reserved := map[string]struct{}{"run": {}}
	const want = `"run" is a gig command and cannot be registered as a role`
	if err := Add(root, "run", "fab", "", reserved); err == nil || err.Error() != want {
		t.Errorf("Add returned %v, want %q", err, want)
	}
	if exists(filepath.Dir(Path(root, "fab"))) {
		t.Error("a refused add must not create roles.d")
	}
}

func TestRemove_DeletesEmptyFile(t *testing.T) {
	root := t.TempDir()
	writeRoleFile(t, root, "fab", "roles:\n  a: {}\n  b: {}\n")
	if err := Remove(root, "a", "fab"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "roles.d", "fab.yaml")
	if !exists(path) || Load(root).IsRegistered("a") || !Load(root).IsRegistered("b") {
		t.Error("removing one role must keep the file and the other role")
	}
	if err := Remove(root, "b", "fab"); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Error("the file must be deleted when its last role goes")
	}
}

func TestRemove_Errors(t *testing.T) {
	root := t.TempDir()
	writeRoleFile(t, root, "fab", "roles:\n  a: {}\n")
	if err := Remove(root, "ghost", "fab"); err == nil || !strings.Contains(err.Error(), `role "ghost" is not registered by "fab"`) {
		t.Errorf("unregistered pair: %v", err)
	}
	if err := Remove(root, "a", "nobody"); err == nil || !strings.Contains(err.Error(), `role "a" is not registered by "nobody"`) {
		t.Errorf("unknown tool: %v", err)
	}
	if err := Remove(root, "review", "fab"); err == nil || !strings.Contains(err.Error(), "shipped") {
		t.Errorf("shipped role: %v", err)
	}
}

// A rewrite must not discard what the reader only skipped: add and rm refuse
// to touch a file whose reading produced any warning, and write nothing.
func TestAddRemove_RefuseFilesTheReaderSkippedPartsOf(t *testing.T) {
	cases := []struct{ name, body string }{
		{"shipped entry", "roles:\n  review: {}\n  triage: {}\n"},
		{"invalid name", "roles:\n  \"bad/key\": {}\n  triage: {}\n"},
		{"unknown top-level key", "colour: red\nroles:\n  triage: {}\n"},
		{"unknown role key", "roles:\n  triage: { colour: red }\n"},
		{"roles not a mapping", "roles: [triage, plan]\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			path := writeRoleFile(t, root, "fab", c.body)
			for op, err := range map[string]error{
				"add": Add(root, "extra", "fab", "", nil),
				"rm":  Remove(root, "triage", "fab"),
			} {
				if err == nil || !strings.Contains(err.Error(), "cannot update "+path) || !strings.Contains(err.Error(), "fix or remove the file first") {
					t.Errorf("%s: err = %v, want a refusal naming the file and what to do", op, err)
				}
			}
			if got, _ := os.ReadFile(path); string(got) != c.body {
				t.Errorf("the file was rewritten:\n%s", got)
			}
		})
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
