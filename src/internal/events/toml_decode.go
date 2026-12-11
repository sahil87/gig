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
// refused here; scanTOMLMultiline handles those across lines.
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

// scanTOMLMultiline scans the multiline string whose opening delimiter is at
// lines[lineIdx][start:], validating it per TOML 1.0: a newline right after the
// opener is trimmed, only whitespace or a comment may
// follow the closing delimiter, and no raw control character other than tab is
// allowed inside. It is linear in the value's own length. capture reports whether
// to build the value (an unrelated key is scanned and skipped).
func scanTOMLMultiline(lines []string, lineIdx, start int, capture bool) (string, int, error) {
	if lineIdx >= len(lines) {
		return "", lastLine(lines, lineIdx), fmt.Errorf("a multiline TOML string is truncated")
	}
	// lines come from the line model (tomlLineText), which has already consumed
	// each terminator — a CR still present is a raw control character.
	first := lines[lineIdx]
	if start+3 > len(first) {
		return "", lastLine(lines, lineIdx), fmt.Errorf("a multiline TOML string is truncated")
	}
	delim := first[start : start+3]
	basic := delim == `"""`
	if !basic && delim != "'''" {
		return "", lineIdx, fmt.Errorf("the value is not a TOML multiline string")
	}
	quote := delim[0]
	var b strings.Builder
	i := start + 3
	if i == len(first) { // the opener ends the line: that newline is trimmed
		lineIdx++
		i = 0
	}
	trimNext := false
	for ; lineIdx < len(lines); lineIdx++ {
		line := lines[lineIdx]
		if trimNext {
			trimmed := strings.TrimLeft(line, " \t")
			if trimmed == "" {
				continue // a line-ending backslash trims blank lines
			}
			i = len(line) - len(trimmed)
			trimNext = false
		}
		for i < len(line) {
			c := line[i]
			if basic && c == '\\' {
				k := i + 1
				for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
					k++
				}
				if k == len(line) { // a line-ending backslash
					trimNext = true
					break
				}
				r, next, err := decodeTOMLBasicEscape(line, i)
				if err != nil {
					return "", lineIdx, err
				}
				if capture {
					b.WriteRune(r)
				}
				i = next
				continue
			}
			if c == quote {
				run := 1
				for i+run < len(line) && line[i+run] == quote {
					run++
				}
				switch {
				case run >= 6:
					return "", lineIdx, fmt.Errorf("a TOML multiline string closes with %d quotes; at most five may close it", run)
				case run >= 3:
					if capture {
						for k := 0; k < run-3; k++ {
							b.WriteByte(quote)
						}
					}
					if err := checkTOMLMultilineTail(line, i+run); err != nil {
						return "", lineIdx, err
					}
					return b.String(), lineIdx, nil
				default:
					if capture {
						for k := 0; k < run; k++ {
							b.WriteByte(quote)
						}
					}
					i += run
				}
				continue
			}
			if isTOMLControlByte(c) {
				return "", lineIdx, fmt.Errorf("a TOML multiline string holds a control character")
			}
			if capture {
				b.WriteByte(c)
			}
			i++
		}
		if trimNext {
			i = 0
			continue
		}
		if capture {
			b.WriteByte('\n')
		}
		i = 0
	}
	return "", lastLine(lines, lineIdx), fmt.Errorf("a TOML multiline string has no end")
}

// lastLine is the offending line for an unterminated multiline value.
func lastLine(lines []string, lineIdx int) int {
	if len(lines) == 0 {
		return lineIdx
	}
	return len(lines) - 1
}

// checkTOMLMultilineTail accepts only whitespace or a comment after the closing
// delimiter.
func checkTOMLMultilineTail(line string, end int) error {
	rest := strings.TrimLeft(line[end:], " \t")
	if rest != "" && rest[0] != '#' {
		return fmt.Errorf("unexpected text after a multiline TOML string")
	}
	return nil
}

// decodeTOMLMultilineString is scanTOMLMultiline that always builds the value.
func decodeTOMLMultilineString(lines []string, lineIdx, start int) (string, int, error) {
	return scanTOMLMultiline(lines, lineIdx, start, true)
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

// parseTOMLTableHeaderParts recognizes a table header line — `[key]` or
// `[[key]]`, with optional whitespace inside the brackets and a trailing comment
// — and returns its dotted key path as segments. It is strict so a multi-line
// array's continuation line is never mistaken for a table boundary.
func parseTOMLTableHeaderParts(line string) (parts []string, isArray, ok bool) {
	s := strings.TrimSpace(line)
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
