package events

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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
		return nil, errors.New("unexpected data after the top-level JSON value")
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
		return nil, errors.New("unexpected end of input")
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
		switch p.data[p.i] {
		case '\\':
			if err := p.escape(); err != nil {
				return nil, err
			}
		case '"':
			p.i++
			return &jnode{kind: jScalar, raw: string(p.data[start:p.i])}, nil
		default:
			p.i++
		}
	}
	return nil, errors.New("unterminated string")
}

// escape validates one backslash escape inside a string: ", \\, /, b, f, n, r,
// t or u followed by four hex digits. Anything else is invalid JSON.
func (p *parser) escape() error {
	if p.i+1 >= len(p.data) {
		return errors.New("unterminated escape in string")
	}
	switch p.data[p.i+1] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		p.i += 2
		return nil
	case 'u':
		if p.i+5 >= len(p.data) {
			return errors.New("truncated unicode escape in string")
		}
		for k := 2; k <= 5; k++ {
			if !isHex(p.data[p.i+k]) {
				return errors.New("invalid unicode escape in string")
			}
		}
		p.i += 6
		return nil
	}
	return fmt.Errorf("invalid escape \\%q in string", p.data[p.i+1])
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
		return nil, errors.New("unexpected character")
	case "true", "false", "null":
		return &jnode{kind: jScalar, raw: raw}, nil
	}
	if !numberRE.MatchString(raw) {
		return nil, fmt.Errorf("invalid JSON literal %q", firstWord(raw))
	}
	return &jnode{kind: jScalar, raw: raw}, nil
}

func firstWord(s string) string {
	if len(s) > 24 {
		return s[:24]
	}
	return s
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
			return nil, errors.New("expected an object key")
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		var decoded string
		if err := json.Unmarshal([]byte(key.raw), &decoded); err != nil {
			return nil, fmt.Errorf("invalid object key: %w", err)
		}
		p.skipWS()
		if p.i >= len(p.data) || p.data[p.i] != ':' {
			return nil, errors.New("expected ':' after an object key")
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
			return nil, errors.New("unterminated object")
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			return n, nil
		default:
			return nil, errors.New("expected ',' or '}' in an object")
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
			return nil, errors.New("unterminated array")
		}
		switch p.data[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			return n, nil
		default:
			return nil, errors.New("expected ',' or ']' in an array")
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
