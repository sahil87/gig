package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// MachineFile is the machine default's file name under the config root.
const MachineFile = "config.yaml"

// KeyPreset is the only key config.yaml carries.
const KeyPreset = "preset"

// Machine is the machine default read from <root>/config.yaml.
type Machine struct {
	Preset      string   // the preset named, "" when none
	Path        string   // the file's path, set even when it does not exist
	Warnings    []string // problems found while reading, without "warning:"
	PathWarning string   // read error presented only by doctor
}

// MachinePath returns where the machine default lives under root.
func MachinePath(root string) string { return filepath.Join(root, MachineFile) }

// ReadMachine reads config.yaml. Reading is fail-open (Constitution III): a
// missing file means no machine default, and a file that cannot be read or
// parsed is skipped with a warning. Keys other than `preset` are ignored with a
// warning.
func ReadMachine(root string) Machine {
	m := Machine{Path: MachinePath(root)}
	data, err := os.ReadFile(m.Path)
	if err != nil {
		switch {
		case PathAbsent(m.Path, err):
		case errors.Is(err, os.ErrNotExist):
			m.PathWarning = err.Error()
		default:
			m.Warnings = append(m.Warnings, fmt.Sprintf("skipping %s: %v", m.Path, err))
		}
		return m
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if !errors.Is(err, io.EOF) { // an empty file is fine
			m.Warnings = append(m.Warnings, fmt.Sprintf("skipping %s: invalid YAML: %s", m.Path, oneLine(err.Error())))
		}
		return m
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		m.Warnings = append(m.Warnings, fmt.Sprintf("skipping %s: expected a mapping with the key %q", m.Path, KeyPreset))
		return m
	}
	pairs := doc.Content[0].Content
	for i := 0; i+1 < len(pairs); i += 2 {
		key, value := pairs[i].Value, pairs[i+1]
		if key != KeyPreset {
			m.Warnings = append(m.Warnings, fmt.Sprintf("%s: key %q ignored", m.Path, key))
			continue
		}
		if err := value.Decode(&m.Preset); err != nil {
			m.Warnings = append(m.Warnings, fmt.Sprintf("%s: key %q ignored: the value must be a preset name", m.Path, key))
		}
	}
	return m
}

// WriteMachinePreset makes name the machine default.
func WriteMachinePreset(root, name string) error {
	data, err := yaml.Marshal(map[string]string{KeyPreset: name})
	if err != nil {
		return err
	}
	return AtomicWrite(MachinePath(root), data)
}

// ClearMachine removes config.yaml, which carries nothing but the preset. It
// reports whether a file was removed; an absent file is success.
func ClearMachine(root string) (bool, error) {
	err := os.Remove(MachinePath(root))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}
