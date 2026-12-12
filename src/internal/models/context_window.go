package models

import (
	"strings"

	"github.com/sahil87/gig/internal/clis"
)

// The built-in family capacities, in tokens, for models whose source reports
// none (claude, agy and gemini print no capacity during discovery).
const (
	claudeContextWindow = 200000
	geminiContextWindow = 1000000
	gptContextWindow    = 258400
	kimiContextWindow   = 262144
)

// DefaultContextWindow is the built-in capacity of a known model family, or
// nil. The match is on the model id after any provider/ prefix, so a
// provider-qualified id resolves like a bare one.
func DefaultContextWindow(cli, modelID string) *int {
	id := strings.ToLower(modelID)
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	var window int
	switch {
	case cli == "claude" && (id == "opus" || id == "sonnet" || id == "haiku" || strings.HasPrefix(id, "claude-")):
		window = claudeContextWindow
	case (cli == "gemini" || cli == "agy") && strings.HasPrefix(id, "gemini-"):
		window = geminiContextWindow
	case (cli == "codex" || cli == "copilot") && strings.HasPrefix(id, "gpt-"):
		window = gptContextWindow
	case cli == "kimi" && strings.HasPrefix(id, "kimi-"):
		window = kimiContextWindow
	default:
		return nil
	}
	return &window
}

// ContextWindowFor resolves the capacity of one model of def without running
// discovery: the cached row for that id (an entry of any age), then the family
// table. A model the CLI does not report and the table does not know is nil.
func ContextWindowFor(def *clis.Definition, model string) *int {
	if model == "" {
		return nil
	}
	for _, row := range Known(def) {
		if row.ID == model && row.ContextWindow != nil {
			return row.ContextWindow
		}
	}
	return DefaultContextWindow(def.Name, model)
}
