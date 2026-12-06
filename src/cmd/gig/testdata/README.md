# gig test fixtures

## `claude_session.jsonl`

Ported from HexoKit's
`app/backend/internal/transcript/testdata/claude_session.jsonl` (same pinned,
sanitized fixture; do not edit its content here). It is a hand-built,
structurally-faithful Claude Code session transcript: the envelope and
content-block shapes were verified against live transcripts on the producing
host with Claude Code `2.1.209` (2026-07-14). All message text, tool inputs and
tool outputs are placeholder `SANITIZED` strings; only the structure mirrors a
real transcript.

gig uses it to pin the metadata/content boundary (Constitution X): a reader may
take the chat id and `cwd` from a transcript, and nothing else may reach stdout,
stderr or gig's state home.

Re-verify and re-pin if a newer Claude Code version changes the transcript
shape.
