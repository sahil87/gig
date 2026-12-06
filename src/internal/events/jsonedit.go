package events

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The order-preserving JSON editor. A settings file is parsed into an ordered
// tree that keeps every scalar's exact source text; re-encoding uses the file's
// own indent unit, no HTML escaping and the original trailing-newline state.
// A file already formatted as json.Indent would format it round-trips
// byte-for-byte, which is what makes `rm` restore the person's file exactly.

type jkind int

const (
	jScalar jkind = iota
	jObject
	jArray
)

type jnode struct {
	kind    jkind
	raw     string // jScalar: the exact source text
	members []jmember
	elems   []*jnode
}

type jmember struct {
	keyRaw string
	key    string // decoded, for matching
	val    *jnode
}

// jsonQuote renders s as a JSON string with no HTML escaping, so `&&`, `<` and
// `>` survive as written (the hook command carries `>/dev/null 2>&1`).
func jsonQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func strNode(s string) *jnode { return &jnode{kind: jScalar, raw: jsonQuote(s)} }
func rawNode(s string) *jnode { return &jnode{kind: jScalar, raw: s} }
func objNode() *jnode         { return &jnode{kind: jObject} }
func arrNode() *jnode         { return &jnode{kind: jArray} }

// get returns the value of an object member, or nil.
func (n *jnode) get(key string) *jnode {
	if n == nil || n.kind != jObject {
		return nil
	}
	for _, m := range n.members {
		if m.key == key {
			return m.val
		}
	}
	return nil
}

// set replaces a member's value in place or appends it, preserving key order.
func (n *jnode) set(key string, val *jnode) {
	for i := range n.members {
		if n.members[i].key == key {
			n.members[i].val = val
			return
		}
	}
	n.members = append(n.members, jmember{keyRaw: jsonQuote(key), key: key, val: val})
}

// del removes a member; it reports whether the member was present.
func (n *jnode) del(key string) bool {
	for i := range n.members {
		if n.members[i].key == key {
			n.members = append(n.members[:i], n.members[i+1:]...)
			return true
		}
	}
	return false
}

// parser is a small recursive-descent JSON parser that keeps scalar source.
type parser struct {
	data []byte
	i    int
}

func parseJSON(data []byte) (*jnode, error) {
	p := &parser{data: data}
	p.skipWS()
	n, err := p.value()
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.i != len(p.data) {
		return nil, fmt.Errorf("unexpected data after the top-level JSON value at byte %d", p.i)
	}
	return n, nil
}

func (p *parser) skipWS() {
	for p.i < len(p.data) {
		switch p.data[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *parser) value() (*jnode, error) {
	if p.i >= len(p.data) {
		return nil, fmt.Errorf("unexpected end of input at byte %d", p.i)
	}
	switch p.data[p.i] {
	case '{':
		return p.object()
	case '[':
		return p.array()
	case '"':
		return p.str()
	default:
		return p.literal()
	}
}

func (p *parser) str() (*jnode, error) {
	start := p.i
	p.i++ // opening quote
	for p.i < len(p.data) {
		switch b := p.data[p.i]; {
		case b == '\\':
			if err := p.escape(); err != nil {
				return nil, err
			}
		case b == '"':
			p.i++
			return &jnode{kind: jScalar, raw: string(p.data[start:p.i])}, nil
		case b < 0x20:
			// RFC 8259: a raw control character inside a string is invalid.
			return nil, fmt.Errorf("unescaped control character at byte %d", p.i)
		default:
			p.i++
		}
	}
	return nil, fmt.Errorf("unterminated string starting at byte %d", start)
}

// escape validates one backslash escape inside a string: ", \\, /, b, f, n, r,
// t or u followed by four hex digits. Anything else is invalid JSON. Errors
// name the byte offset, never the file's own text.
func (p *parser) escape() error {
	if p.i+1 >= len(p.data) {
		return fmt.Errorf("unterminated escape at byte %d", p.i)
	}
	switch p.data[p.i+1] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		p.i += 2
		return nil
	case 'u':
		if p.i+5 >= len(p.data) {
			return fmt.Errorf("truncated unicode escape at byte %d", p.i)
		}
		for k := 2; k <= 5; k++ {
			if !isHex(p.data[p.i+k]) {
				return fmt.Errorf("invalid unicode escape at byte %d", p.i)
			}
		}
		p.i += 6
		return nil
	}
	return fmt.Errorf("invalid escape at byte %d", p.i)
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// numberRE is the JSON number grammar.
var numberRE = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

func (p *parser) literal() (*jnode, error) {
	start := p.i
	for p.i < len(p.data) {
		switch p.data[p.i] {
		case ' ', '\t', '\n', '\r', ',', '}', ']':
			goto done
		}
		p.i++
	}
done:
	raw := string(p.data[start:p.i])
	switch raw {
	case "":
		return nil, fmt.Errorf("unexpected character at byte %d", start)
	case "true", "false", "null":
		return &jnode{kind: jScalar, raw: raw}, nil
	}
	if !numberRE.MatchString(raw) {
		return nil, fmt.Errorf("invalid JSON literal at byte %d", start)
	}
	return &jnode{kind: jScalar, raw: raw}, nil
}

func (p *parser) object() (*jnode, error) {
	n := objNode()
	p.i++ // {
	p.skipWS()
	if p.i < len(p.data) && p.data[p.i] == '}' {
		p.i++
		return n, nil
	}
	for {
		p.skipWS()
		if p.i >= len(p.data) || p.data[p.i] != '"' {
			return nil, fmt.Errorf("expected an object key at byte %d", p.i)
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		var decoded string
		if err := json.Unmarshal([]byte(key.raw), &decoded); err != nil {
			return nil, fmt.Errorf("invalid object key at byte %d: %w", p.i-len(key.raw), err)
		}
		p.skipWS()
		if p.i >= len(p.data) || p.data[p.i] != ':' {
			return nil, fmt.Errorf("expected ':' after an object key at byte %d", p.i)
		}
		p.i++
		p.skipWS()
		val, err := p.value()
		if err != nil {
			return nil, err
		}
		n.members = append(n.members, jmember{keyRaw: key.raw, key: decoded, val: val})
		p.skipWS()
		if p.i >= len(p.data) {
			return nil, fmt.Errorf("unterminated object at byte %d", p.i)
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			return n, nil
		default:
			return nil, fmt.Errorf("expected ',' or '}' in an object at byte %d", p.i)
		}
	}
}

func (p *parser) array() (*jnode, error) {
	n := arrNode()
	p.i++ // [
	p.skipWS()
	if p.i < len(p.data) && p.data[p.i] == ']' {
		p.i++
		return n, nil
	}
	for {
		p.skipWS()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		n.elems = append(n.elems, v)
		p.skipWS()
		if p.i >= len(p.data) {
			return nil, fmt.Errorf("unterminated array at byte %d", p.i)
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			return n, nil
		default:
			return nil, fmt.Errorf("expected ',' or ']' in an array at byte %d", p.i)
		}
	}
}

// detectIndent returns the indent unit of the first indented line, defaulting
// to two spaces.
func detectIndent(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			i := 0
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			return line[:i]
		}
	}
	return "  "
}

// encodeJSON renders n with unit indentation, optionally adding a trailing
// newline.
func encodeJSON(n *jnode, unit string, trailingNewline bool) []byte {
	var b strings.Builder
	encodeNode(n, unit, 0, &b)
	if trailingNewline {
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func encodeNode(n *jnode, unit string, depth int, b *strings.Builder) {
	pad := strings.Repeat(unit, depth+1)
	closePad := strings.Repeat(unit, depth)
	switch n.kind {
	case jScalar:
		b.WriteString(n.raw)
	case jObject:
		if len(n.members) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, m := range n.members {
			b.WriteString(pad)
			b.WriteString(m.keyRaw)
			b.WriteString(": ")
			encodeNode(m.val, unit, depth+1, b)
			if i < len(n.members)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(closePad)
		b.WriteByte('}')
	case jArray:
		if len(n.elems) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, e := range n.elems {
			b.WriteString(pad)
			encodeNode(e, unit, depth+1, b)
			if i < len(n.elems)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(closePad)
		b.WriteByte(']')
	}
}

// parseEmptyObject is parseJSON with an empty or all-whitespace body as `{}`.
func parseEmptyObject(body string) (*jnode, error) {
	if strings.TrimSpace(body) == "" {
		return objNode(), nil
	}
	n, err := parseJSON([]byte(body))
	if err != nil {
		return nil, err
	}
	if n.kind != jObject {
		return nil, errors.New("the top-level JSON value is not an object")
	}
	return n, nil
}

// canonicalNode renders a node as a key-order-insensitive canonical string that
// keeps every scalar's exact source text, so two nodes are equal exactly when
// they hold the same keys carrying the same typed values (the number 30 and the
// string "30" differ; so does each extra or missing key).
func canonicalNode(n *jnode) string {
	var b strings.Builder
	writeCanonical(&b, n)
	return b.String()
}

func writeCanonical(b *strings.Builder, n *jnode) {
	if n == nil {
		return
	}
	switch n.kind {
	case jScalar:
		b.WriteString(n.raw)
	case jObject:
		members := append([]jmember(nil), n.members...)
		sort.SliceStable(members, func(i, j int) bool { return members[i].key < members[j].key })
		b.WriteByte('{')
		for i, m := range members {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(m.keyRaw)
			b.WriteByte(':')
			writeCanonical(b, m.val)
		}
		b.WriteByte('}')
	case jArray:
		b.WriteByte('[')
		for i, e := range n.elems {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, e)
		}
		b.WriteByte(']')
	}
}
