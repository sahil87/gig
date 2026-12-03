package menu

import "unicode/utf8"

// Positive keys are printable runes or unhandled control characters.
type Key rune

const (
	KeyUp Key = -1 - iota
	KeyDown
	KeyLeft
	KeyRight
	KeyEscape
	KeyInterrupt
	KeyEnter
	KeyBackspace
)

// decodeKey consumes one key, or returns zero bytes consumed if more bytes
// may be coming. An unsupported sequence is consumed with key zero.
func decodeKey(data []byte, expired bool) (Key, int) {
	if len(data) == 0 {
		return 0, 0
	}
	switch data[0] {
	case 0x1b:
		return decodeEscape(data, expired)
	case 0x03:
		return KeyInterrupt, 1
	case '\r', '\n':
		return KeyEnter, 1
	case 0x08, 0x7f:
		return KeyBackspace, 1
	}
	if !utf8.FullRune(data) {
		if expired {
			return 0, len(data)
		}
		return 0, 0
	}
	r, n := utf8.DecodeRune(data)
	if r == utf8.RuneError && n == 1 {
		return 0, n
	}
	return Key(r), n
}

func decodeEscape(data []byte, expired bool) (Key, int) {
	if len(data) == 1 {
		if expired {
			return KeyEscape, 1
		}
		return 0, 0
	}
	if data[1] != '[' && data[1] != 'O' {
		return KeyEscape, 1
	}
	for i := 2; i < len(data); i++ {
		b := data[i]
		if b >= 0x40 && b <= 0x7e {
			return arrow(b), i + 1
		}
		if b < 0x20 || b > 0x3f {
			return 0, i // let the next decode handle a new key
		}
	}
	if expired {
		return 0, len(data)
	}
	return 0, 0
}

func arrow(b byte) Key {
	switch b {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	}
	return 0
}
