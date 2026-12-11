package events

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file decodes the small part of TOML the toml-block installer must
// understand to decide ownership: a key/value line and its string value. It is
// not a general TOML parser — the file is edited by line span, never
// re-serialized — but a value decoded here is the value a TOML parser would
// read, so a re-quoted or re-escaped command still matches the tool's mark.

// decodeTOMLValueString decodes the TOML string that starts at s[start] and
// returns it with the index just past it. A multiline string is refused: a hooks
// table's value cannot be inspected line by line, so ownership is unknowable.
func decodeTOMLValueString(s string, start int) (string, int, error) {
	if start >= len(s) {
		return "", start, fmt.Errorf("a TOML value is missing")
	}
	switch s[start] {
	case '"':
		if strings.HasPrefix(s[start:], `"""`) {
			return "", start, fmt.Errorf("a multiline TOML string cannot be inspected safely")
		}
		return decodeTOMLBasicString(s, start)
	case '\'':
		if strings.HasPrefix(s[start:], "'''") {
			return "", start, fmt.Errorf("a multiline TOML string cannot be inspected safely")
		}
		return decodeTOMLLiteralString(s, start)
	}
	return "", start, fmt.Errorf("the value is not a TOML string")
}

// decodeTOMLBasicString decodes a single-line basic string per TOML 1.0 (plus
// the 1.1 \e and \xHH escapes, which are harmless to accept).
func decodeTOMLBasicString(s string, start int) (string, int, error) {
	var b strings.Builder
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			return b.String(), i + 1, nil
		case '\\':
			i++
			if i >= len(s) {
				return "", 0, fmt.Errorf("a TOML string ends inside an escape")
			}
			switch s[i] {
			case 'b':
				b.WriteByte('\b')
			case 't':
				b.WriteByte('\t')
			case 'n':
				b.WriteByte('\n')
			case 'f':
				b.WriteByte('\f')
			case 'r':
				b.WriteByte('\r')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'e':
				b.WriteByte(0x1b)
			case 'x', 'u', 'U':
				width := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i]]
				r, next, err := decodeTOMLHexEscape(s, i+1, width)
				if err != nil {
					return "", 0, err
				}
				b.WriteRune(r)
				i = next - 1
			default:
				return "", 0, fmt.Errorf("a TOML string has an invalid escape")
			}
		default:
			if isTOMLControlByte(c) {
				return "", 0, fmt.Errorf("a TOML string holds a control character")
			}
			b.WriteByte(c)
		}
	}
	return "", 0, fmt.Errorf("a TOML string has no end on its line")
}

// decodeTOMLLiteralString decodes a single-line literal string: no escapes, the
// bytes between the quotes verbatim.
func decodeTOMLLiteralString(s string, start int) (string, int, error) {
	for i := start + 1; i < len(s); i++ {
		if s[i] == '\'' {
			return s[start+1 : i], i + 1, nil
		}
		if isTOMLControlByte(s[i]) {
			return "", 0, fmt.Errorf("a TOML string holds a control character")
		}
	}
	return "", 0, fmt.Errorf("a TOML string has no end on its line")
}

// decodeTOMLHexEscape reads width hex digits at s[start:] as a code point.
func decodeTOMLHexEscape(s string, start, width int) (rune, int, error) {
	if start+width > len(s) {
		return 0, 0, fmt.Errorf("a TOML unicode escape is truncated")
	}
	v, err := strconv.ParseUint(s[start:start+width], 16, 32)
	if err != nil {
		return 0, 0, fmt.Errorf("a TOML unicode escape is invalid")
	}
	r := rune(v)
	if !utf8.ValidRune(r) {
		return 0, 0, fmt.Errorf("a TOML unicode escape is not a valid code point")
	}
	return r, start + width, nil
}

// isTOMLControlByte reports a byte a TOML string may not hold raw (tab is the
// one allowed control character).
func isTOMLControlByte(c byte) bool { return (c < 0x20 && c != '\t') || c == 0x7f }

// parseTOMLKeyAt parses a bare or quoted key at the start of s. ok is false when
// s does not start with a key (a blank line, a comment, a continuation line);
// err reports a quoted key that cannot be decoded safely.
func parseTOMLKeyAt(s string) (key, rest string, ok bool, err error) {
	if s == "" {
		return "", "", false, nil
	}
	switch s[0] {
	case '"':
		v, end, derr := decodeTOMLBasicString(s, 0)
		if derr != nil {
			return "", "", false, derr
		}
		return v, s[end:], true, nil
	case '\'':
		v, end, derr := decodeTOMLLiteralString(s, 0)
		if derr != nil {
			return "", "", false, derr
		}
		return v, s[end:], true, nil
	}
	i := 0
	for i < len(s) && isTOMLBareKeyByte(s[i]) {
		i++
	}
	if i == 0 {
		return "", "", false, nil
	}
	return s[:i], s[i:], true, nil
}

func isTOMLBareKeyByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// parseTOMLKeyValue decodes one `key = value` line of a hooks table. ok is false
// for a line that is not a key/value line at all. isString reports whether the
// value was a TOML string (decoded into value); a number, array or inline table
// is a present key with isString false. An invalid escape, an unterminated
// string, a multiline value or trailing garbage is an error: the table's
// contents cannot be read safely.
func parseTOMLKeyValue(line string) (key, value string, isString, ok bool, err error) {
	s := strings.TrimLeft(line, " \t")
	if s == "" || s[0] == '#' {
		return "", "", false, false, nil
	}
	k, rest, kok, kerr := parseTOMLKeyAt(s)
	if !kok {
		return "", "", false, false, kerr
	}
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, "=") {
		return "", "", false, false, nil
	}
	rest = strings.TrimLeft(rest[1:], " \t")
	if rest == "" {
		return "", "", false, false, fmt.Errorf("a TOML key has no value")
	}
	if rest[0] != '"' && rest[0] != '\'' {
		return k, "", false, true, nil
	}
	val, end, derr := decodeTOMLValueString(rest, 0)
	if derr != nil {
		return "", "", false, false, derr
	}
	if after := strings.TrimLeft(rest[end:], " \t"); after != "" && after[0] != '#' {
		return "", "", false, false, fmt.Errorf("unexpected text after a TOML string value")
	}
	return k, val, true, true, nil
}

// parseTOMLTableHeader recognizes a table header line — `[key]` or `[[key]]`,
// with optional whitespace inside the brackets and a trailing comment — and
// returns the dotted key path. It is strict so a multi-line array's continuation
// line is never mistaken for a table boundary.
func parseTOMLTableHeader(line string) (name string, isArray, ok bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "[") {
		return "", false, false
	}
	s = s[1:]
	if strings.HasPrefix(s, "[") {
		isArray = true
		s = s[1:]
	}
	s = strings.TrimLeft(s, " \t")
	var parts []string
	for {
		k, rest, kok, kerr := parseTOMLKeyAt(s)
		if !kok || kerr != nil {
			return "", false, false
		}
		parts = append(parts, k)
		s = strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(s, ".") {
			s = strings.TrimLeft(s[1:], " \t")
			continue
		}
		break
	}
	if isArray {
		if !strings.HasPrefix(s, "]]") {
			return "", false, false
		}
		s = s[2:]
	} else {
		if !strings.HasPrefix(s, "]") {
			return "", false, false
		}
		s = s[1:]
	}
	if s = strings.TrimLeft(s, " \t"); s != "" && s[0] != '#' {
		return "", false, false
	}
	return strings.Join(parts, "."), isArray, true
}
