// Package chats locates the conversations (chats) an agent CLI keeps. It
// answers "where is this chat" and lists the chats started in a directory,
// reading only the ids and directories, never the conversation content
// (Constitution X). Readers are ported from hexokit's internal/transcript.
package chats

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/sahil87/gig/internal/clis"
	"github.com/sahil87/gig/internal/envelope"
)

// KindFile and KindExport say where a located chat lives.
const (
	KindFile   = "file"
	KindExport = "export"
)

// ErrNotFound is the sentinel for a well-formed reference naming no chat.
var ErrNotFound = errors.New("chat not found")

// hardIDFloor is the code guard every id passes before a path or argv is
// built: no leading dash, nothing path- or glob-bearing, at most 128 bytes.
var hardIDFloor = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// The readers' own id grammars, ported from hexokit. A user definition can
// narrow what its chat.id accepts, but never widen what reaches a path.
var (
	claudeIDRe    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	uuidAnyCaseRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	safeTokenRe   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// headerLimit bounds a metadata header read (sessionId/id and cwd only).
const headerLimit = 1 << 20

// Path is the `gig chat path` result.
type Path struct {
	Chat string `json:"chat"`
	CLI  string `json:"cli"`
	ID   string `json:"id"`
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// Row is one `gig chat ls` row.
type Row struct {
	Chat     string  `json:"chat"`
	CLI      string  `json:"cli"`
	ID       string  `json:"id"`
	Path     string  `json:"path"`
	Cwd      *string `json:"cwd"`
	Modified string  `json:"modified"`
	Live     *bool   `json:"live"`
}

// ParseReference splits `<cli>:<id>` at the first colon. A missing colon or an
// empty side is a usage error.
func ParseReference(ref string) (cli, id string, err error) {
	cli, id, ok := strings.Cut(ref, ":")
	if !ok || cli == "" || id == "" {
		return "", "", envelope.Usage("invalid chat reference %q (want <cli>:<id>)", ref)
	}
	return cli, id, nil
}

// CheckToken applies the hard code floor alone, before any definition is
// loaded: the token is structurally invalid for every CLI or for none.
func CheckToken(id string) error {
	if !hardIDFloor.MatchString(id) {
		return envelope.Usage("invalid chat id %q", id)
	}
	return nil
}

// CheckID applies the guards that stand in front of every path and argv: the
// hard code floor, then the definition's own chat.id grammar when it has one.
// A definition with no chat facts has no grammar to reject.
func CheckID(def *clis.Definition, id string) error {
	if !hardIDFloor.MatchString(id) {
		return envelope.Usage("invalid chat id for %s: %q", def.Name, id)
	}
	if def.Chat != nil && !def.ChatIDMatches(id) {
		return envelope.Usage("invalid chat id for %s: %q", def.Name, id)
	}
	return nil
}

// CheckLocatorID applies CheckID and, when the definition selects a file
// reader, that reader's own ported guard — the same checks `chat path` makes,
// without touching a chat store. Resolution calls it so a widened definition
// cannot admit an id the reader would refuse.
func CheckLocatorID(def *clis.Definition, id string) error {
	if err := CheckID(def, id); err != nil {
		return err
	}
	if def.Chat != nil && def.Chat.Locate != nil && def.Chat.Locate.Reader != "" {
		if r, ok := fileReaders[def.Chat.Locate.Reader]; ok && !r.ValidID(id) {
			return envelope.Usage("invalid chat id for %s: %q", def.Name, id)
		}
	}
	return nil
}

// Locate resolves a chat id to its path. The id is checked against both
// guards — the definition's grammar, then the reader's own — before any
// filesystem access.
func Locate(def *clis.Definition, id string) (Path, error) {
	if err := CheckLocatorID(def, id); err != nil {
		return Path{}, err
	}
	if def.Chat == nil || def.Chat.Locate == nil {
		return Path{}, fmt.Errorf("gig cannot locate %s chats", def.Name)
	}
	var path string
	var err error
	if len(def.Chat.Locate.Export) > 0 {
		path, err = export(def, id)
	} else {
		r, ok := fileReaders[def.Chat.Locate.Reader]
		if !ok {
			return Path{}, fmt.Errorf("gig cannot locate %s chats (unknown reader %q)", def.Name, def.Chat.Locate.Reader)
		}
		path, err = r.Locate(readerRoot(def.Chat.Locate.Reader), id, def.ChatIDMatches)
	}
	if errors.Is(err, ErrNotFound) {
		return Path{}, fmt.Errorf("chat %s:%s not found", def.Name, id)
	}
	if err != nil {
		return Path{}, err
	}
	kind := KindFile
	if len(def.Chat.Locate.Export) > 0 {
		kind = KindExport
	}
	return Path{Chat: def.Name + ":" + id, CLI: def.Name, ID: id, Path: path, Kind: kind}, nil
}

// Listable reports whether a definition's chats can be listed (a file reader).
func Listable(def *clis.Definition) bool {
	return def.Chat != nil && def.Chat.Locate != nil && def.Chat.Locate.Reader != "" &&
		fileReaders[def.Chat.Locate.Reader] != nil
}

// Exporter reports whether a definition locates chats through an export argv.
func Exporter(def *clis.Definition) bool {
	return def.Chat != nil && def.Chat.Locate != nil && len(def.Chat.Locate.Export) > 0
}

// ExportInstalled reports whether an exporter's binary is on PATH, so `chat
// ls` warns about a skipped CLI only when it is actually present.
func ExportInstalled(def *clis.Definition) bool {
	if !Exporter(def) || len(def.Chat.Locate.Export) == 0 {
		return false
	}
	_, err := exec.LookPath(def.Chat.Locate.Export[0])
	return err == nil
}

// List returns the chats of the given listable definitions, newest first. It
// stops header reads once one row past the limit is known, so the work is
// bounded by the limit rather than the whole store, and it never sizes an
// allocation from the limit alone. Each chat reference (cli:id) yields one
// row: a chat named by several sources keeps its newest row and the repeats
// never count toward the limit.
func List(defs []*clis.Definition, cwdFilter string, limit int) ([]Row, bool) {
	type candidate struct {
		def  *clis.Definition
		r    fileReader
		item scanItem
		mod  time.Time
	}
	var candidates []candidate
	for _, def := range defs {
		if !Listable(def) {
			continue
		}
		r := fileReaders[def.Chat.Locate.Reader]
		root := readerRoot(def.Chat.Locate.Reader)
		for _, item := range scanWithCwd(r, root, cwdFilter, def.ChatIDMatches) {
			info, err := os.Stat(item.Path)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			candidates = append(candidates, candidate{def: def, r: r, item: item, mod: info.ModTime()})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].mod.Equal(candidates[j].mod) {
			return candidates[i].item.Path < candidates[j].item.Path
		}
		return candidates[i].mod.After(candidates[j].mod)
	})

	capacity := limit
	if len(candidates) < capacity {
		capacity = len(candidates)
	}
	rows := make([]Row, 0, capacity)
	live := map[string]map[string]bool{}
	seen := map[string]bool{}
	for _, c := range candidates {
		id, cwd := c.item.ID, c.item.Cwd
		if c.item.Header {
			if d, ok := c.r.(describer); ok {
				id, cwd = d.Describe(c.item.Path)
			} else {
				id = ""
			}
		}
		// Both guards apply to every emitted row, so a widened definition can
		// never produce a reference the readers themselves would refuse.
		if id == "" || !hardIDFloor.MatchString(id) || !c.def.ChatIDMatches(id) || !c.r.ValidID(id) {
			continue
		}
		if cwdFilter != "" && (cwd == nil || *cwd != cwdFilter) {
			continue
		}
		// One chat reference, one row: several sources may name the same chat
		// (repeated Kimi index records, two paths to one wire file, two Codex
		// rollouts with one session id). Candidates are newest-first, so the
		// first row kept is the newest, and a repeat is skipped before it can
		// count toward the limit or the truncation notice.
		ref := c.def.Name + ":" + id
		if seen[ref] {
			continue
		}
		seen[ref] = true
		row := Row{
			Chat:     ref,
			CLI:      c.def.Name,
			ID:       id,
			Path:     c.item.Path,
			Cwd:      cwd,
			Modified: c.mod.UTC().Format(time.RFC3339),
		}
		if c.def.Chat.Live != nil && c.def.Chat.Live.Reader == clis.ChatReaderClaude {
			if live[c.def.Name] == nil {
				live[c.def.Name] = claudeLive(readerRoot(clis.ChatReaderClaude))
			}
			v := live[c.def.Name][id]
			row.Live = &v
		}
		if len(rows) == limit {
			// One matching row past the limit proves truncation.
			return rows, true
		}
		rows = append(rows, row)
	}
	return rows, false
}

// scanWithCwd narrows a Claude scan to one project directory when --cwd is
// set (the projects/<slug> directory), and otherwise scans everything.
func scanWithCwd(r fileReader, root, cwdFilter string, accept func(string) bool) []scanItem {
	if cwdFilter == "" {
		return r.Scan(root, accept)
	}
	if _, ok := r.(claudeReader); ok {
		dir := filepath.Join(root, "projects", claudeSlug(cwdFilter))
		var items []scanItem
		for _, name := range listDir(dir) {
			if id, ok := claudeFilenameID(name); ok && accept(id) {
				items = append(items, scanItem{Path: filepath.Join(dir, name), Header: true, ID: id})
			}
		}
		return items
	}
	return r.Scan(root, accept)
}

// scanItem is one candidate file. When Header is set, the reader's Describe
// reads the id and cwd from the file itself (an unreadable file yields no
// row); otherwise ID and Cwd are already known and Scan verified the file.
type scanItem struct {
	Path   string
	ID     string
	Cwd    *string
	Header bool
}

// fileReader locates and lists one CLI's chat files, keeping its own id guard
// in front of every path it builds.
// A Locate resolves may build a path from an id spelled in a filename rather
// than the requested reference, so accept — the definition's chat.id grammar —
// gates every candidate id exactly as Scan does. A Scan enumerates candidates.
// When an id is already known from a filename, an index record or a directory
// name, the reader applies accept before building or opening any path from that
// id, so an excluded candidate is never touched.
type fileReader interface {
	Locate(root, id string, accept func(string) bool) (string, error)
	Scan(root string, accept func(string) bool) []scanItem
	ValidID(id string) bool
}

// describer is the optional header-reading capability: candidates whose id or
// cwd lives inside the file.
type describer interface {
	Describe(path string) (id string, cwd *string)
}

// fileReaders maps a definition's chat.locate.reader to its implementation.
var fileReaders = map[string]fileReader{
	clis.ChatReaderAgy:     agyReader{},
	clis.ChatReaderClaude:  claudeReader{},
	clis.ChatReaderCodex:   codexReader{},
	clis.ChatReaderCopilot: copilotReader{},
	clis.ChatReaderGemini:  geminiReader{},
	clis.ChatReaderKimi:    kimiReader{},
	clis.ChatReaderPi:      piReader{},
}

// readerRoot resolves a reader's root directory to an absolute path. The CLI's
// own home variable is a fact about that CLI (Constitution VI does not apply);
// there is no override for gemini or agy, so those derive from $HOME. pi has
// two: its session directory variable, then its agent directory. A
// relative override resolves against the process's working directory, so the
// paths gig returns are usable from another directory.
func readerRoot(name string) string {
	var dir string
	switch name {
	case clis.ChatReaderClaude:
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
		if dir == "" {
			dir = filepath.Join(homeDir(), ".claude")
		}
	case clis.ChatReaderCodex:
		dir = os.Getenv("CODEX_HOME")
		if dir == "" {
			dir = filepath.Join(homeDir(), ".codex")
		}
	case clis.ChatReaderCopilot:
		dir = os.Getenv("COPILOT_HOME")
		if dir == "" {
			dir = filepath.Join(homeDir(), ".copilot")
		}
	case clis.ChatReaderKimi:
		dir = os.Getenv("KIMI_CODE_HOME")
		if dir == "" {
			dir = filepath.Join(homeDir(), ".kimi-code")
		}
	case clis.ChatReaderPi:
		dir = os.Getenv("PI_CODING_AGENT_SESSION_DIR")
		if dir == "" {
			agent := os.Getenv("PI_CODING_AGENT_DIR")
			if agent == "" {
				agent = filepath.Join(homeDir(), ".pi", "agent")
			}
			dir = filepath.Join(agent, "sessions")
		}
	case clis.ChatReaderGemini:
		dir = filepath.Join(homeDir(), ".gemini")
	case clis.ChatReaderAgy:
		dir = filepath.Join(homeDir(), ".gemini", "antigravity-cli", "brain")
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// openRegularFile refuses pipes and other special files even if a candidate
// is replaced between discovery and open (O_NONBLOCK keeps a FIFO from
// blocking the open).
func openRegularFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("expected a regular file at %s", path)
	}
	return f, nil
}

// regularFile reports whether path opens as a regular file.
func regularFile(path string) bool {
	f, err := openRegularFile(path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// listDir returns the entry names of dir, or nil when it cannot be read. The
// names are literals: no glob metacharacter in a root or an entry is ever
// interpreted (a root from an environment override may contain them).
func listDir(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// readHeader calls fn with successive whitespace-trimmed lines from the first
// at most headerLimit bytes of a regular file, stopping when fn returns true
// or the bound is reached. An unreadable file calls nothing.
func readHeader(path string, fn func(line []byte) bool) {
	f, err := openRegularFile(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanHeader(f, fn)
}

func scanHeader(f *os.File, fn func(line []byte) bool) {
	r := bufio.NewReader(io.LimitReader(f, headerLimit))
	for {
		line, err := r.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 && fn(line) {
			return
		}
		if err != nil {
			return
		}
	}
}

// firstLine calls fn with the first non-empty line, bounded by headerLimit.
func firstLine(path string, fn func(line []byte)) {
	readHeader(path, func(line []byte) bool {
		fn(line)
		return true
	})
}

// stringField reads one JSON string field from a record.
func stringField(line []byte, key string) (string, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return "", false
	}
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || s == "" {
		return "", false
	}
	return s, true
}

func ptr(s string) *string { return &s }

// --- claude ---

type claudeReader struct{}

func (claudeReader) ValidID(id string) bool { return claudeIDRe.MatchString(id) }

func (claudeReader) Locate(root, id string, _ func(string) bool) (string, error) {
	projects := filepath.Join(root, "projects")
	for _, name := range listDir(projects) {
		path := filepath.Join(projects, name, id+".jsonl")
		if regularFile(path) {
			return path, nil
		}
	}
	return "", ErrNotFound
}

func (claudeReader) Scan(root string, accept func(string) bool) []scanItem {
	projects := filepath.Join(root, "projects")
	var items []scanItem
	for _, proj := range listDir(projects) {
		dir := filepath.Join(projects, proj)
		for _, name := range listDir(dir) {
			if id, ok := claudeFilenameID(name); ok && accept(id) {
				items = append(items, scanItem{Path: filepath.Join(dir, name), Header: true, ID: id})
			}
		}
	}
	return items
}

// claudeFilenameID accepts a chat filename whose id passes the reader's guard,
// so a candidate path is never opened for a name the reader would refuse.
func claudeFilenameID(name string) (string, bool) {
	id, ok := strings.CutSuffix(name, ".jsonl")
	if !ok || !hardIDFloor.MatchString(id) || !claudeIDRe.MatchString(id) {
		return "", false
	}
	return id, true
}

// Describe reads the id from the filename and the cwd from the first record
// carrying one. An unreadable file describes nothing.
func (claudeReader) Describe(path string) (string, *string) {
	f, err := openRegularFile(path)
	if err != nil {
		return "", nil
	}
	defer f.Close()
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	var cwd *string
	scanHeader(f, func(line []byte) bool {
		if v, ok := stringField(line, "cwd"); ok {
			cwd = ptr(v)
			return true
		}
		return false
	})
	return id, cwd
}

// claudeSlug is the projects/<slug> directory name: every byte outside
// [A-Za-z0-9] becomes a dash (a multi-byte character becomes one dash per
// byte).
func claudeSlug(dir string) string {
	b := make([]byte, len(dir))
	for i := 0; i < len(dir); i++ {
		c := dir[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b[i] = c
		} else {
			b[i] = '-'
		}
	}
	return string(b)
}

// --- codex ---

type codexReader struct{}

func (codexReader) ValidID(id string) bool { return uuidAnyCaseRe.MatchString(id) }

// codexDayDirs lists the date directories under root/sessions, literally.
func codexDayDirs(root string) []string {
	var days []string
	sessions := filepath.Join(root, "sessions")
	for _, year := range listDir(sessions) {
		ydir := filepath.Join(sessions, year)
		for _, month := range listDir(ydir) {
			mdir := filepath.Join(ydir, month)
			for _, day := range listDir(mdir) {
				days = append(days, filepath.Join(mdir, day))
			}
		}
	}
	return days
}

func (codexReader) Locate(root, id string, accept func(string) bool) (string, error) {
	for _, day := range codexDayDirs(root) {
		for _, name := range listDir(day) {
			// One filename convention for scan and locate: codexRolloutID
			// accepts the literal lowercase rollout- prefix and .jsonl
			// extension. The UUID is compared case-insensitively against the
			// reference, but the floor, the reader guard and the definition's
			// chat.id apply to the UUID as spelled in the filename before any
			// path is built — a spelling the definition excludes is skipped.
			if fid, ok := codexRolloutID(name); ok && strings.EqualFold(fid, id) &&
				hardIDFloor.MatchString(fid) && uuidAnyCaseRe.MatchString(fid) && accept(fid) {
				path := filepath.Join(day, name)
				if regularFile(path) {
					return path, nil
				}
			}
		}
	}
	return "", ErrNotFound
}

// codexRolloutRe splits a rollout filename, which already carries the full
// UUID: rollout-<timestamp>-<uuid>.jsonl. The prefix and the extension are
// literal lowercase; only the UUID is case-insensitive, so a ROLLOUT- file is
// not a rollout — the one convention scan and locate share.
var codexRolloutRe = regexp.MustCompile(`^rollout-.+-(?i:([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}))\.jsonl$`)

// codexRolloutID extracts the id a rollout filename ends with.
func codexRolloutID(name string) (string, bool) {
	m := codexRolloutRe.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Scan applies the hard floor, the reader's grammar and the definition's
// chat.id to the UUID in the filename before any path is stat'ed or opened, so
// an excluded rollout is never touched.
func (codexReader) Scan(root string, accept func(string) bool) []scanItem {
	var items []scanItem
	for _, day := range codexDayDirs(root) {
		for _, name := range listDir(day) {
			id, ok := codexRolloutID(name)
			if !ok || !hardIDFloor.MatchString(id) || !uuidAnyCaseRe.MatchString(id) || !accept(id) {
				continue
			}
			items = append(items, scanItem{Path: filepath.Join(day, name), Header: true, ID: id})
		}
	}
	return items
}

type codexMeta struct {
	Type    string `json:"type"`
	Payload struct {
		ID        string `json:"id"`
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
	} `json:"payload"`
}

// Describe reads the id and cwd from the first session_meta record. A record
// of any other type — or an unreadable file — describes nothing.
func (codexReader) Describe(path string) (string, *string) {
	var id string
	var cwd *string
	firstLine(path, func(line []byte) {
		var meta codexMeta
		if json.Unmarshal(line, &meta) != nil || meta.Type != "session_meta" {
			return
		}
		id = meta.Payload.ID
		if id == "" {
			id = meta.Payload.SessionID
		}
		if meta.Payload.Cwd != "" {
			cwd = ptr(meta.Payload.Cwd)
		}
	})
	return id, cwd
}

// --- gemini ---

type geminiReader struct{}

func (geminiReader) ValidID(id string) bool { return claudeIDRe.MatchString(id) }

// geminiChatDirs lists the tmp/<slug>/chats directories, literally.
func geminiChatDirs(root string) []string {
	var dirs []string
	for _, slug := range listDir(filepath.Join(root, "tmp")) {
		dirs = append(dirs, filepath.Join(root, "tmp", slug, "chats"))
	}
	return dirs
}

func (geminiReader) Locate(root, id string, _ func(string) bool) (string, error) {
	prefix := id
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	suffix := "-" + prefix + ".jsonl"
	for _, dir := range geminiChatDirs(root) {
		for _, name := range listDir(dir) {
			if strings.HasPrefix(name, "session-") && strings.HasSuffix(name, suffix) {
				path := filepath.Join(dir, name)
				if geminiSessionID(path) == id {
					return path, nil
				}
			}
		}
	}
	return "", ErrNotFound
}

func (geminiReader) Scan(root string, _ func(string) bool) []scanItem {
	var items []scanItem
	for _, dir := range geminiChatDirs(root) {
		for _, name := range listDir(dir) {
			if strings.HasPrefix(name, "session-") && strings.HasSuffix(name, ".jsonl") {
				items = append(items, scanItem{Path: filepath.Join(dir, name), Header: true})
			}
		}
	}
	return items
}

func (geminiReader) Describe(path string) (string, *string) {
	return geminiSessionID(path), nil
}

func geminiSessionID(path string) string {
	var id string
	firstLine(path, func(line []byte) {
		id, _ = stringField(line, "sessionId")
	})
	return id
}

// --- kimi ---

type kimiReader struct{}

func (kimiReader) ValidID(id string) bool { return safeTokenRe.MatchString(id) }

// kimiWire is the transcript path inside one session directory.
func kimiWire(sessionDir string) string {
	return filepath.Join(sessionDir, "agents", "main", "wire.jsonl")
}

func (kimiReader) Locate(root, id string, _ func(string) bool) (string, error) {
	// Several index records may name one id; a stale record whose directory is
	// gone must not hide a later, readable one.
	for _, rec := range kimiIndex(root) {
		if rec.SessionID != id {
			continue
		}
		dir, ok := kimiSessionDir(root, rec.SessionDir)
		if !ok {
			continue
		}
		if path := kimiWire(dir); regularFile(path) {
			return path, nil
		}
	}
	sessions := filepath.Join(root, "sessions")
	for _, wdKey := range listDir(sessions) {
		if path := kimiWire(filepath.Join(sessions, wdKey, id)); regularFile(path) {
			return path, nil
		}
	}
	return "", ErrNotFound
}

// Scan enumerates the supported sessions tree and uses the session index only
// to enrich rows (its workDir), so a session missing from the index still
// lists.
func (kimiReader) Scan(root string, accept func(string) bool) []scanItem {
	var items []scanItem
	seen := map[string]bool{}
	// Validated index entries come first: their sessionId is authoritative
	// even when the session directory's basename differs, and they carry a
	// workDir the tree walk cannot see. Both guards run on the known id before
	// a path is built from its record.
	for _, rec := range kimiIndex(root) {
		if !kimiSafeID(rec.SessionID) || !accept(rec.SessionID) {
			continue
		}
		dir, ok := kimiSessionDir(root, rec.SessionDir)
		if !ok {
			continue
		}
		path := kimiWire(dir)
		if seen[path] || !regularFile(path) {
			continue
		}
		var cwd *string
		if rec.WorkDir != "" {
			cwd = ptr(rec.WorkDir)
		}
		items = append(items, scanItem{Path: path, ID: rec.SessionID, Cwd: cwd})
		seen[path] = true
	}
	// Then the unindexed tree, keyed by its directory name.
	sessions := filepath.Join(root, "sessions")
	for _, wdKey := range listDir(sessions) {
		wdDir := filepath.Join(sessions, wdKey)
		for _, sid := range listDir(wdDir) {
			// Both guards run on the known directory name before any path
			// under it is built.
			if !kimiSafeID(sid) || !accept(sid) {
				continue
			}
			path := kimiWire(filepath.Join(wdDir, sid))
			if seen[path] || !regularFile(path) {
				continue
			}
			items = append(items, scanItem{Path: path, ID: sid})
		}
	}
	return items
}

// kimiSafeID is the two guards for a kimi id before any path is built: the
// hard floor (no leading dash, bounded length) and the token shape.
func kimiSafeID(id string) bool {
	return hardIDFloor.MatchString(id) && safeTokenRe.MatchString(id)
}

type kimiIndexRecord struct {
	SessionID  string `json:"sessionId"`
	SessionDir string `json:"sessionDir"`
	WorkDir    string `json:"workDir"`
}

func kimiIndex(root string) []kimiIndexRecord {
	f, err := openRegularFile(filepath.Join(root, "session_index.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var records []kimiIndexRecord
	scanner := bufio.NewScanner(io.LimitReader(f, headerLimit))
	scanner.Buffer(make([]byte, 0, 64*1024), headerLimit)
	for scanner.Scan() {
		var rec kimiIndexRecord
		if json.Unmarshal(scanner.Bytes(), &rec) != nil || rec.SessionID == "" {
			continue
		}
		records = append(records, rec)
	}
	return records
}

// kimiSessionDir resolves an index record's sessionDir into the root's
// coordinate system and applies the containment check. The root is absolute
// (readerRoot), while an index record may carry its directory in the relative
// coordinates the CLI was started from: a relative, clean directory resolves
// against the process working directory — the same base a relative root
// resolved against — so the two are compared like for like. An absolute
// directory keeps today's behavior. The resolved directory must be clean and
// strictly under <root>/sessions/, so an index record cannot point the reader
// outside the sessions tree.
func kimiSessionDir(root, dir string) (string, bool) {
	if dir == "" || filepath.Clean(dir) != dir {
		return "", false
	}
	if !filepath.IsAbs(dir) {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", false
		}
		dir = abs
	}
	prefix := filepath.Join(root, "sessions") + string(os.PathSeparator)
	if len(dir) <= len(prefix) || dir[:len(prefix)] != prefix {
		return "", false
	}
	return dir, true
}

// --- agy ---

type agyReader struct{}

func (agyReader) ValidID(id string) bool { return uuidAnyCaseRe.MatchString(id) }

func (agyReader) Locate(root, id string, _ func(string) bool) (string, error) {
	path := filepath.Join(root, strings.ToLower(id), ".system_generated", "logs", "transcript.jsonl")
	if regularFile(path) {
		return path, nil
	}
	return "", ErrNotFound
}

func (agyReader) Scan(root string, accept func(string) bool) []scanItem {
	var items []scanItem
	for _, name := range listDir(root) {
		if !hardIDFloor.MatchString(name) || !uuidAnyCaseRe.MatchString(name) || !accept(name) {
			continue
		}
		path := filepath.Join(root, name, ".system_generated", "logs", "transcript.jsonl")
		if regularFile(path) {
			items = append(items, scanItem{Path: path, ID: name})
		}
	}
	return items
}
