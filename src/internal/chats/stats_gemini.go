package chats

// googlePlannerResponse is the agy transcript step that carries a model call's
// token counts.
const googlePlannerResponse = "PLANNER_RESPONSE"

type googleStatsLine struct {
	Type      string `json:"type"`
	Model     string `json:"model"`
	CreatedAt string `json:"created_at"`
	Timestamp string `json:"timestamp"`
	// agy's flat counts.
	InputTokens     int `json:"input_tokens"`
	CacheReadTokens int `json:"cache_read_tokens"`
	OutputTokens    int `json:"output_tokens"`
	// gemini's per-message summary.
	Tokens *struct {
		Input    int `json:"input"`
		Output   int `json:"output"`
		Thoughts int `json:"thoughts"`
		Tool     int `json:"tool"`
		Total    int `json:"total"`
	} `json:"tokens"`
}

// parseGoogleStats reads an agy transcript (PLANNER_RESPONSE steps with flat
// counts) or a gemini chat (type "gemini" records with a tokens summary): the
// latest record carrying usage. Neither records timing, so tps is null.
func parseGoogleStats(data []byte) (measurement, bool) {
	var m measurement
	var have bool
	forEachLine(data, func(line []byte) {
		var l googleStatsLine
		if !decodeLine(line, &l) {
			return
		}
		var used, out int
		switch {
		case l.Type == googlePlannerResponse:
			used, out = l.InputTokens+l.CacheReadTokens+l.OutputTokens, l.OutputTokens
		case l.Type == "gemini" && l.Tokens != nil:
			t := l.Tokens
			used, out = t.Total, t.Output+t.Thoughts
			if used <= 0 {
				used = t.Input + t.Output + t.Thoughts + t.Tool
			}
		default:
			return
		}
		if used <= 0 {
			return
		}
		observed := parseTime(l.CreatedAt)
		if observed.IsZero() {
			observed = parseTime(l.Timestamp)
		}
		m = measurement{Model: l.Model, Used: used, Output: intPtr(out), ObservedAt: observed}
		have = true
	})
	return m, have
}
