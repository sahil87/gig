package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// settingsLimit bounds the read of pi's settings.json.
const settingsLimit = 1 << 20

// piNoThinking is the one effort pi accepts for a model that does not think.
const piNoThinking = "off"

// discoverPi lists the models `pi --offline --list-models` prints: a
// whitespace-aligned table with the header
// `provider model context max-out thinking images`. --offline keeps pi from
// starting its network work. A thinking model's efforts stay empty so Merge
// fills them from the definition's can.effort; a model that does not think
// takes only "off". The default is pi's own settings.
func discoverPi(env environment) ([]Row, string, error) {
	defaultID := piDefault(env)
	stdout, err := runBounded(env, "pi", "--offline", "--list-models")
	if err != nil {
		return nil, defaultID, fmt.Errorf("pi --list-models: %w", err)
	}
	return parsePiTable(stdout), defaultID, nil
}

// parsePiTable reads one row per line with a provider, a model and a thinking
// column of yes or no. The header and any other line are skipped.
func parsePiTable(table []byte) []Row {
	var rows []Row
	for _, line := range bytes.Split(table, []byte("\n")) {
		fields := strings.Fields(string(line))
		if len(fields) < 5 || (fields[4] != "yes" && fields[4] != "no") {
			continue
		}
		row := Row{ID: fields[0] + "/" + fields[1], Source: SourceTool}
		if n, ok := parsePiContext(fields[2]); ok {
			row.ContextWindow = &n
		}
		if fields[4] == "no" {
			row.Efforts = []string{piNoThinking}
		}
		rows = append(rows, row)
	}
	return rows
}

// parsePiContext reads the table's context column: a count with an optional K
// or M suffix (200K, 131.1K, 1.0M) or a plain integer. A dash, zero or
// anything else is no window.
func parsePiContext(column string) (int, bool) {
	scale := 1.0
	switch {
	case strings.HasSuffix(column, "K"):
		scale, column = 1e3, strings.TrimSuffix(column, "K")
	case strings.HasSuffix(column, "M"):
		scale, column = 1e6, strings.TrimSuffix(column, "M")
	}
	value, err := strconv.ParseFloat(column, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return int(math.Round(value * scale)), true
}

// piDefault is <defaultProvider>/<defaultModel> from pi's settings.json, or ""
// when the file is missing, unreadable or malformed or lacks either key. No
// other content of the file is read out.
func piDefault(env environment) string {
	path, err := configPath(env, "PI_CODING_AGENT_DIR", ".pi/agent", "settings.json")
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, settingsLimit))
	if err != nil {
		return ""
	}
	var settings map[string]json.RawMessage
	if json.Unmarshal(data, &settings) != nil {
		return ""
	}
	provider, model := jsonString(settings["defaultProvider"]), jsonString(settings["defaultModel"])
	if provider == "" || model == "" {
		return ""
	}
	return provider + "/" + model
}

// jsonString decodes raw as a string, or "" when it is absent or another type.
func jsonString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}
