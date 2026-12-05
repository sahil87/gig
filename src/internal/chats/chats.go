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

// CheckID applies the two guards that stand in front of every path and argv:
// the hard code floor and the definition's own chat.id grammar.
func CheckID(def *clis.Definition, id string) error {
	if !hardIDFloor.MatchString(id) || !def.ChatIDMatches(id) {
		return envelope.Usage("invalid chat id for %s: %q", def.Name, id)
	}
	return nil
}

// Locate resolves a chat id to its path.
func Locate(def *clis.Definition, id string) (Path, error) {
	if def.Chat == nil || def.Chat.Locate == nil {
		return Path{}, fmt.Errorf("gig cannot locate %s chats", def.Name)
	}
	if err := CheckID(def, id); err != nil {
		return Path{}, err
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
		path, err = r.Locate(readerRoot(def.Chat.Locate.Reader), id)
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
// bounded by the limit rather than the whole store.
func List(defs []*clis.Definition, cwdFilter string, limit int) ([]Row, bool) {
	type candidate struct {
		def  *clis.Definition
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
		for _, item := range scanWithCwd(r, root, cwdFilter) {
			info, err := os.Stat(item.Path)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			candidates = append(candidates, candidate{def: def, item: item, mod: info.ModTime()})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].mod.Equal(candidates[j].mod) {
			return candidates[i].item.Path < candidates[j].item.Path
		}
		return candidates[i].mod.After(candidates[j].mod)
	})

	live := map[string]map[string]bool{}
	rows := make([]Row, 0, limit)
	for _, c := range candidates {
		id, cwd := c.item.ID, c.item.Cwd
		if c.item.Header {
			id, cwd = fileReaders[c.def.Chat.Locate.Reader].Describe(c.item.Path)
		}
		if id == "" || !c.def.ChatIDMatches(id) {
			continue
		}
		if cwdFilter != "" && (cwd == nil || *cwd != cwdFilter) {
			continue
		}
		row := Row{
			Chat:     c.def.Name + ":" + id,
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
func scanWithCwd(r fileReader, root, cwdFilter string) []scanItem {
	if cwdFilter == "" {
		return r.Scan(root)
	}
	if _, ok := r.(claudeReader); ok {
		var items []scanItem
		for _, m := range glob(filepath.Join(root, "projects", claudeSlug(cwdFilter), "*.jsonl")) {
			items = append(items, scanItem{Path: m, Header: true})
		}
		return items
	}
	return r.Scan(root)
}

// scanItem is one candidate file. When Header is set, Describe reads the
// id and cwd from it; otherwise ID and Cwd are already known.
type scanItem struct {
	Path   string
	ID     string
	Cwd    *string
	Header bool
}

// fileReader locates and lists one CLI's chat files.
type fileReader interface {
	Locate(root, id string) (string, error)
	Scan(root string) []scanItem
	Describe(path string) (id string, cwd *string)
}

// fileReaders maps a definition's chat.locate.reader to its implementation.
var fileReaders = map[string]fileReader{
	clis.ChatReaderAgy:    agyReader{},
	clis.ChatReaderClaude: claudeReader{},
	clis.ChatReaderCodex:  codexReader{},
	clis.ChatReaderGemini: geminiReader{},
	clis.ChatReaderKimi:   kimiReader{},
}

// readerRoot resolves a reader's root directory. The CLI's own home variable
// is a fact about that CLI (Constitution VI does not apply); there is no
// override for gemini or agy, so those derive from $HOME.
func readerRoot(name string) string {
	switch name {
	case clis.ChatReaderClaude:
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			return dir
		}
		return filepath.Join(homeDir(), ".claude")
	case clis.ChatReaderCodex:
		if dir := os.Getenv("CODEX_HOME"); dir != "" {
			return dir
		}
		return filepath.Join(homeDir(), ".codex")
	case clis.ChatReaderKimi:
		if dir := os.Getenv("KIMI_CODE_HOME"); dir != "" {
			return dir
		}
		return filepath.Join(homeDir(), ".kimi-code")
	case clis.ChatReaderGemini:
		return filepath.Join(homeDir(), ".gemini")
	case clis.ChatReaderAgy:
		return filepath.Join(homeDir(), ".gemini", "antigravity-cli", "brain")
	}
	return ""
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

// readHeader calls fn with successive whitespace-trimmed lines from the first
// at most headerLimit bytes of a regular file, stopping when fn returns true
// or the bound is reached.
func readHeader(path string, fn func(line []byte) bool) {
	f, err := openRegularFile(path)
	if err != nil {
		return
	}
	defer f.Close()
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

func glob(pattern string) []string {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	return matches
}

func ptr(s string) *string { return &s }

// --- claude ---

type claudeReader struct{}

func (claudeReader) Locate(root, id string) (string, error) {
	for _, m := range glob(filepath.Join(root, "projects", "*", id+".jsonl")) {
		if f, err := openRegularFile(m); err == nil {
			f.Close()
			return m, nil
		}
	}
	return "", ErrNotFound
}

func (claudeReader) Scan(root string) []scanItem {
	var items []scanItem
	for _, m := range glob(filepath.Join(root, "projects", "*", "*.jsonl")) {
		items = append(items, scanItem{Path: m, Header: true})
	}
	return items
}

func (claudeReader) Describe(path string) (string, *string) {
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	var cwd *string
	readHeader(path, func(line []byte) bool {
		if v, ok := stringField(line, "cwd"); ok {
			cwd = ptr(v)
			return true
		}
		return false
	})
	return id, cwd
}

// claudeSlug is the projects/<slug> directory name: every byte outside
// [A-Za-z0-9] becomes a dash.
func claudeSlug(dir string) string {
	var b strings.Builder
	for _, r := range dir {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// --- codex ---

type codexReader struct{}

func (codexReader) Locate(root, id string) (string, error) {
	for _, m := range glob(filepath.Join(root, "sessions", "*", "*", "*", "rollout-*-"+strings.ToLower(id)+".jsonl")) {
		if f, err := openRegularFile(m); err == nil {
			f.Close()
			return m, nil
		}
	}
	return "", ErrNotFound
}

func (codexReader) Scan(root string) []scanItem {
	var items []scanItem
	for _, m := range glob(filepath.Join(root, "sessions", "*", "*", "*", "rollout-*.jsonl")) {
		items = append(items, scanItem{Path: m, Header: true})
	}
	return items
}

type codexMeta struct {
	Payload struct {
		ID        string `json:"id"`
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
	} `json:"payload"`
}

func (codexReader) Describe(path string) (string, *string) {
	var id string
	var cwd *string
	firstLine(path, func(line []byte) {
		var meta codexMeta
		if json.Unmarshal(line, &meta) != nil {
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

func (geminiReader) Locate(root, id string) (string, error) {
	prefix := id
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	for _, m := range glob(filepath.Join(root, "tmp", "*", "chats", "session-*-"+prefix+".jsonl")) {
		if geminiSessionID(m) == id {
			return m, nil
		}
	}
	return "", ErrNotFound
}

func (geminiReader) Scan(root string) []scanItem {
	var items []scanItem
	for _, m := range glob(filepath.Join(root, "tmp", "*", "chats", "session-*.jsonl")) {
		items = append(items, scanItem{Path: m, Header: true})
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

func (kimiReader) Locate(root, id string) (string, error) {
	if dir := kimiSessionDir(root, id); dir != "" {
		path := filepath.Join(dir, "agents", "main", "wire.jsonl")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	for _, m := range glob(filepath.Join(root, "sessions", "*", id, "agents", "main", "wire.jsonl")) {
		if f, err := openRegularFile(m); err == nil {
			f.Close()
			return m, nil
		}
	}
	return "", ErrNotFound
}

func (kimiReader) Scan(root string) []scanItem {
	var items []scanItem
	for _, rec := range kimiIndex(root) {
		dir := rec.SessionDir
		if !underRoot(root, dir) {
			continue
		}
		path := filepath.Join(dir, "agents", "main", "wire.jsonl")
		if _, err := os.Stat(path); err != nil {
			continue
		}
		var cwd *string
		if rec.WorkDir != "" {
			cwd = ptr(rec.WorkDir)
		}
		items = append(items, scanItem{Path: path, ID: rec.SessionID, Cwd: cwd})
	}
	return items
}

func (kimiReader) Describe(path string) (string, *string) {
	return filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(path))))), nil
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

func kimiSessionDir(root, id string) string {
	for _, rec := range kimiIndex(root) {
		if rec.SessionID == id && underRoot(root, rec.SessionDir) {
			return rec.SessionDir
		}
	}
	return ""
}

// underRoot reports whether dir is a clean path exactly under root/sessions.
func underRoot(root, dir string) bool {
	prefix := filepath.Join(root, "sessions") + string(os.PathSeparator)
	return dir != "" && filepath.Clean(dir) == dir && len(dir) > len(prefix) && dir[:len(prefix)] == prefix
}

// --- agy ---

type agyReader struct{}

func (agyReader) Locate(root, id string) (string, error) {
	path := filepath.Join(root, strings.ToLower(id), ".system_generated", "logs", "transcript.jsonl")
	if f, err := openRegularFile(path); err == nil {
		f.Close()
		return path, nil
	}
	return "", ErrNotFound
}

func (agyReader) Scan(root string) []scanItem {
	var items []scanItem
	for _, m := range glob(filepath.Join(root, "*", ".system_generated", "logs", "transcript.jsonl")) {
		items = append(items, scanItem{Path: m, ID: filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(m))))})
	}
	return items
}

func (agyReader) Describe(path string) (string, *string) {
	return filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(path)))), nil
}
