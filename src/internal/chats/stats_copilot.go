package chats

type copilotStatsLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Data      struct {
		Usage *struct {
			Model              string  `json:"model"`
			InputTokens        int     `json:"inputTokens"`
			OutputTokens       int     `json:"outputTokens"`
			ReasoningTokens    int     `json:"reasoningTokens"`
			MaxPromptTokens    int     `json:"maxPromptTokens"`
			Duration           float64 `json:"duration"`
			TimeToFirstTokenMs float64 `json:"timeToFirstTokenMs"`
		} `json:"usage"`
	} `json:"data"`
}

// parseCopilotStats reads an events log: the latest session.usage_record. The
// record names the prompt capacity and its own timing, so it needs nothing
// else.
func parseCopilotStats(data []byte) (measurement, bool) {
	var m measurement
	var have bool
	forEachLine(data, func(line []byte) {
		var l copilotStatsLine
		if !decodeLine(line, &l) || l.Type != "session.usage_record" || l.Data.Usage == nil {
			return
		}
		u := l.Data.Usage
		used := u.InputTokens + u.OutputTokens
		if used <= 0 {
			return
		}
		out := u.OutputTokens + u.ReasoningTokens
		m = measurement{
			Model:      u.Model,
			Used:       used,
			Capacity:   max(u.MaxPromptTokens, 0),
			Output:     intPtr(out),
			TPS:        tokensPerSecond(out, copilotGenerationSeconds(u.Duration, u.TimeToFirstTokenMs)),
			ObservedAt: parseTime(l.Timestamp),
		}
		have = true
	})
	return m, have
}

// copilotGenerationSeconds is the time spent generating: the request duration
// less the wait for the first token when that is known and shorter.
func copilotGenerationSeconds(durationMs, firstTokenMs float64) float64 {
	if firstTokenMs > 0 && durationMs > firstTokenMs {
		return (durationMs - firstTokenMs) / 1000
	}
	return durationMs / 1000
}
