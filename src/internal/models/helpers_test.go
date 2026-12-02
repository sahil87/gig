package models

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sahil87/gig/internal/clis"
)

func findRow(rows []Row, id string) *Row {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func ids(rows []Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeExecutable(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// script writes an executable /bin/sh script into a fresh temp dir.
func script(t *testing.T, body string) string {
	t.Helper()
	return writeExecutable(t, filepath.Join(t.TempDir(), "disc.sh"), "#!/bin/sh\n"+body)
}

// shippedDef returns one of the shipped CLI definitions.
func shippedDef(t *testing.T, name string) *clis.Definition {
	t.Helper()
	set, err := clis.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d, err := set.Lookup(name)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// argvDef is a definition whose discovery runs argv, naming roleModel in its
// worker role and offering the given efforts.
func argvDef(name string, argv []string, roleModel string, efforts ...string) *clis.Definition {
	d := &clis.Definition{
		Name:  name,
		Roles: map[string]clis.RoleEntry{},
		Can:   clis.Can{Effort: efforts},
	}
	if argv != nil {
		d.Discover = &clis.Discover{Argv: argv}
	}
	if roleModel != "" {
		d.Roles["worker"] = clis.RoleEntry{Model: roleModel}
	}
	return d
}
