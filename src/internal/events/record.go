package events

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/sahil87/gig/internal/config"
	"github.com/sahil87/gig/internal/hooks"
)

const (
	recordDirName = "events.d"
	recordExt     = ".yaml"
	recordKeyArgv = "argv"
)

// RecordPath is where a tool's install registration lives under root.
func RecordPath(root, tool string) string {
	return filepath.Join(root, recordDirName, tool+recordExt)
}

// ReadRecords reads every events.d record, mapping tool to its argv. Reading is
// fail-open: a missing directory is empty, and an unreadable or malformed file
// (including a non-regular one, which is refused without blocking) is skipped
// with a warning.
func ReadRecords(root string) (map[string][]string, []string) {
	out := map[string][]string{}
	dir := filepath.Join(root, recordDirName)
	files, err := os.ReadDir(dir)
	if err != nil {
		return out, nil
	}
	var warnings []string
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), recordExt) || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		name := strings.TrimSuffix(f.Name(), recordExt)
		path := filepath.Join(dir, f.Name())
		argv, err := readRecord(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skipping %s: %v", path, err))
			continue
		}
		out[name] = argv
	}
	return out, warnings
}

func readRecord(path string) ([]string, error) {
	// A FIFO or oversized file at a record's name is refused without blocking,
	// the same way a config file is.
	body, exists, err := readConfig(path)
	if err != nil {
		return nil, err
	}
	if !exists || strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("no %q list", recordKeyArgv)
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader([]byte(body))).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no %q list", recordKeyArgv)
		}
		line, _, _ := strings.Cut(err.Error(), "\n")
		return nil, fmt.Errorf("invalid YAML: %s", line)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a mapping with the key %q", recordKeyArgv)
	}
	pairs := doc.Content[0].Content
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i].Value != recordKeyArgv {
			continue
		}
		return hooks.ArgvList(pairs[i+1])
	}
	return nil, fmt.Errorf("no %q list", recordKeyArgv)
}

// WriteRecord stores tool's argv atomically.
func WriteRecord(root, tool string, argv []string) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(struct {
		Argv []string `yaml:"argv"`
	}{argv}); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return config.AtomicWrite(RecordPath(root, tool), buf.Bytes())
}

// RemoveRecord deletes tool's record; it reports whether a file was removed.
func RemoveRecord(root, tool string) (bool, error) {
	err := os.Remove(RecordPath(root, tool))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
