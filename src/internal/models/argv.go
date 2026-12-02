package models

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

// argvReader runs a definition's discover.argv: a command, run directly (no
// shell) with the caller's environment and working directory, whose stdout is
// a JSON array of {id, label?, efforts?, default?}. Rows without an id are
// dropped, the first default wins, and every row is a tool row.
func argvReader(argv []string) reader {
	return func(env environment) ([]Row, string, error) {
		name := filepath.Base(argv[0])
		stdout, err := runBounded(env, argv[0], argv[1:]...)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", name, err)
		}
		var rows []Row
		if err := json.Unmarshal(stdout, &rows); err != nil {
			return nil, "", fmt.Errorf("%s: invalid JSON: %w", name, err)
		}
		if rows == nil {
			return nil, "", fmt.Errorf("%s: expected a JSON array", name)
		}
		defaultID := ""
		kept := rows[:0]
		for _, row := range rows {
			if row.ID == "" {
				continue
			}
			row.Source = SourceTool
			if row.Default {
				if defaultID == "" {
					defaultID = row.ID
				} else {
					row.Default = false
				}
			}
			kept = append(kept, row)
		}
		return kept, defaultID, nil
	}
}
