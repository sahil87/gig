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
// read, so a re-quoted, re-escaped or multiline value still matches the tool's
// mark.

// decodeTOMLValueString decodes the single-line TOML string that starts at
// s[start] and returns it with the index just past it. A multiline string is
// refused here; decodeTOMLMultilineString handles those across lines.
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
	for i := start + 1; i < len(s); {
		switch c := s[i]; c {
		case '"':
			return b.String(), i + 1, nil
		case '\\':
			r, next, err := decodeTOMLBasicEscape(s, i)
			if err != nil {
				return "", 0, err
			}
			b.WriteRune(r)
			i = next
		default:
			if isTOMLControlByte(c) {
				return "", 0, fmt.Errorf("a TOML string holds a control character")
			}
			b.WriteByte(c)
			i++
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

// decodeTOMLBasicEscape decodes the escape whose backslash is at s[i].
func decodeTOMLBasicEscape(s string, i int) (rune, int, error) {
	if i+1 >= len(s) {
		return 0, 0, fmt.Errorf("a TOML string ends inside an escape")
	}
	switch s[i+1] {
	case 'b':
		return '\b', i + 2, nil
	case 't':
		return '\t', i + 2, nil
	case 'n':
		return '\n', i + 2, nil
	case 'f':
		return '\f', i + 2, nil
	case 'r':
		return '\r', i + 2, nil
	case '"':
		return '"', i + 2, nil
	case '\\':
		return '\\', i + 2, nil
	case 'e':
		return 0x1b, i + 2, nil
	case 'x', 'u', 'U':
		width := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i+1]]
		return decodeTOMLHexEscape(s, i+2, width)
	}
	return 0, 0, fmt.Errorf("a TOML string has an invalid escape")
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

// decodeTOMLMultilineString decodes the multiline string whose opening delimiter
// starts at lines[lineIdx][start:] and returns its value and the index of the
// line that closes it. CRLF is normalized to LF, a newline right after the
// opening delimiter is trimmed, and a basic string's line-ending backslash trims
// the whitespace that follows.
func decodeTOMLMultilineString(lines []string, lineIdx, start int) (string, int, error) {
	s := strings.Join(lines[lineIdx:], "\n")
	if start+3 > len(s) {
		return "", 0, fmt.Errorf("a multiline TOML string is truncated")
	}
	delim := s[start : start+3]
	basic := delim == `"""`
	if !basic && delim != "'''" {
		return "", 0, fmt.Errorf("the value is not a TOML multiline string")
	}
	quote := delim[0]
	i := start + 3
	var b strings.Builder
	// A newline immediately after the opening delimiter is not content.
	switch {
	case i+1 < len(s) && s[i] == '\r' && s[i+1] == '\n':
		i += 2
	case i < len(s) && s[i] == '\n':
		i++
	}
	for i < len(s) {
		switch {
		case basic && s[i] == '\\':
			k := i + 1
			for k < len(s) && (s[k] == ' ' || s[k] == '\t' || s[k] == '\r') {
				k++
			}
			if k < len(s) && s[k] == '\n' {
				i = k + 1
				for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
					i++
				}
				continue
			}
			r, next, err := decodeTOMLBasicEscape(s, i)
			if err != nil {
				return "", 0, err
			}
			b.WriteRune(r)
			i = next
		case s[i] == quote:
			run := 1
			for i+run < len(s) && s[i+run] == quote {
				run++
			}
			switch {
			case run >= 6:
				return "", 0, fmt.Errorf("a TOML multiline string closes with %d quotes; at most five may close it", run)
			case run >= 3:
				for k := 0; k < run-3; k++ {
					b.WriteByte(quote)
				}
				end := i + run
				return b.String(), lineIdx + strings.Count(s[:end], "\n"), nil
			default:
				for k := 0; k < run; k++ {
					b.WriteByte(quote)
				}
				i += run
			}
		case s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n':
			i++ // normalize CRLF to LF
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return "", 0, fmt.Errorf("a TOML multiline string has no end")
}

// isTOMLControlByte reports a byte a TOML string may not hold raw (tab is the
// one allowed control character).
func isTOMLControlByte(c byte) bool { return (c < 0x20 && c != '\t') || c == 0x7f }

// parseTOMLKeyParts parses a dotted key path at the start of s. ok is false when
// s does not start with a key (a blank line, a comment, a continuation line);
// err reports a quoted key that cannot be decoded safely.
func parseTOMLKeyParts(s string) (parts []string, rest string, ok bool, err error) {
	if s == "" {
		return nil, "", false, nil
	}
	for {
		key, r, kok, kerr := parseTOMLKeySegment(s)
		if !kok {
			if len(parts) == 0 {
				return nil, "", false, kerr
			}
			return parts, s, true, nil
		}
		parts = append(parts, key)
		r = strings.TrimLeft(r, " \t")
		if strings.HasPrefix(r, ".") {
			s = strings.TrimLeft(r[1:], " \t")
			continue
		}
		return parts, r, true, nil
	}
}

// parseTOMLKeySegment parses one bare or quoted key segment.
func parseTOMLKeySegment(s string) (key, rest string, ok bool, err error) {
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

// parseTOMLKeyValue decodes one single-line `key = value` line. ok is false for
// a line that is not a key/value line at all. isString reports whether the value
// was a TOML string (decoded into value); a number, array or inline table is a
// present key with isString false. A dotted key keeps its dotted path, so it can
// never equal a bare key. A CRLF terminator is not content.
func parseTOMLKeyValue(line string) (key, value string, isString, ok bool, err error) {
	line = strings.TrimSuffix(line, "\r")
	s := strings.TrimLeft(line, " \t")
	if s == "" || s[0] == '#' {
		return "", "", false, false, nil
	}
	parts, rest, kok, kerr := parseTOMLKeyParts(s)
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
	key = strings.Join(parts, ".")
	if rest[0] != '"' && rest[0] != '\'' {
		return key, "", false, true, nil
	}
	val, end, derr := decodeTOMLValueString(rest, 0)
	if derr != nil {
		return "", "", false, false, derr
	}
	if after := strings.TrimLeft(rest[end:], " \t"); after != "" && after[0] != '#' {
		return "", "", false, false, fmt.Errorf("unexpected text after a TOML string value")
	}
	return key, val, true, true, nil
}

// parseTOMLTableHeaderParts recognizes a table header line — `[key]` or
// `[[key]]`, with optional whitespace inside the brackets and a trailing comment
// — and returns its dotted key path as segments. It is strict so a multi-line
// array's continuation line is never mistaken for a table boundary.
func parseTOMLTableHeaderParts(line string) (parts []string, isArray, ok bool) {
	s := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if !strings.HasPrefix(s, "[") {
		return nil, false, false
	}
	s = s[1:]
	if strings.HasPrefix(s, "[") {
		isArray = true
		s = s[1:]
	}
	s = strings.TrimLeft(s, " \t")
	var segs []string
	for {
		seg, rest, kok, kerr := parseTOMLKeySegment(s)
		if !kok || kerr != nil {
			return nil, false, false
		}
		segs = append(segs, seg)
		s = strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(s, ".") {
			s = strings.TrimLeft(s[1:], " \t")
			continue
		}
		break
	}
	if isArray {
		if !strings.HasPrefix(s, "]]") {
			return nil, false, false
		}
		s = s[2:]
	} else {
		if !strings.HasPrefix(s, "]") {
			return nil, false, false
		}
		s = s[1:]
	}
	if s = strings.TrimLeft(s, " \t"); s != "" && s[0] != '#' {
		return nil, false, false
	}
	return segs, isArray, true
}

// parseTOMLTableHeader is parseTOMLTableHeaderParts with the path joined.
func parseTOMLTableHeader(line string) (name string, isArray, ok bool) {
	parts, isArray, ok := parseTOMLTableHeaderParts(line)
	return strings.Join(parts, "."), isArray, ok
}
