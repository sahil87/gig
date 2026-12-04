package menu

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Positive keys are printable runes.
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

const (
	// lockModifiers report a lock state, not a key held down.
	lockModifiers = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock
	// chordModifiers make a key a chord. As in the study's mock, a chord
	// does nothing unless it is an explicit binding; Shift only changes the
	// text.
	chordModifiers = tea.ModCtrl | tea.ModAlt | tea.ModMeta | tea.ModSuper | tea.ModHyper
)

// keypadKeys are the keypad's keys that act as main-block keys.
var keypadKeys = map[rune]rune{
	tea.KeyKpUp: tea.KeyUp, tea.KeyKpDown: tea.KeyDown, tea.KeyKpLeft: tea.KeyLeft,
	tea.KeyKpRight: tea.KeyRight, tea.KeyKpEnter: tea.KeyEnter,
}

// keypadText is the text of the keypad's printable keys.
var keypadText = map[rune]string{
	tea.KeyKp0: "0", tea.KeyKp1: "1", tea.KeyKp2: "2", tea.KeyKp3: "3", tea.KeyKp4: "4",
	tea.KeyKp5: "5", tea.KeyKp6: "6", tea.KeyKp7: "7", tea.KeyKp8: "8", tea.KeyKp9: "9",
	tea.KeyKpEqual: "=", tea.KeyKpMultiply: "*", tea.KeyKpPlus: "+", tea.KeyKpComma: ",",
	tea.KeyKpMinus: "-", tea.KeyKpDecimal: ".", tea.KeyKpDivide: "/",
}

// namedKeys are the main-block keys the menu binds by name.
var namedKeys = map[rune]Key{
	tea.KeyUp: KeyUp, tea.KeyDown: KeyDown, tea.KeyLeft: KeyLeft, tea.KeyRight: KeyRight,
	tea.KeyEscape: KeyEscape, tea.KeyEnter: KeyEnter, tea.KeyBackspace: KeyBackspace,
}

// input is one key press as the menu sees it: a Key, or text typed by a key
// that produces several runes, such as an emoji with a modifier.
type input struct {
	key  Key
	text string
}

// normalise is the one place a Bubble Tea key press becomes menu input
// (R4f). In order: (1) the lock-state bits are cleared; (2) keypad keys
// become their main-block keys, and the keypad's printable keys become text;
// (3) a key that still carries Ctrl, Alt, Meta, Super or Hyper is inert,
// unless it is an explicit binding: Ctrl-C cancels and Ctrl-H is Backspace.
// Text is whatever valid UTF-8 the key typed, U+FFFD included; malformed or
// control text is dropped. ok is false for a key the menu does not use.
func normalise(msg tea.KeyPressMsg) (in input, ok bool) {
	mod := msg.Mod &^ lockModifiers
	code, text := msg.Code, msg.Text
	if main, isKeypad := keypadKeys[code]; isKeypad {
		code, text = main, ""
	} else if typed, isKeypad := keypadText[code]; isKeypad {
		code, text = []rune(typed)[0], typed
	}

	if mod&chordModifiers != 0 {
		switch {
		case mod == tea.ModCtrl && code == 'c':
			return input{key: KeyInterrupt}, true
		case mod == tea.ModCtrl && code == 'h': // ^H is Backspace on some terminals
			return input{key: KeyBackspace}, true
		}
		return input{}, false
	}
	if key, named := namedKeys[code]; named {
		return input{key: key}, true
	}
	if text == "" || !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
		return input{}, false
	}
	if utf8.RuneCountInString(text) == 1 {
		r, _ := utf8.DecodeRuneInString(text)
		return input{key: Key(r)}, true
	}
	return input{text: text}, true
}

// maxByte is the largest byte value.
const maxByte = 0xff

// utf8Input reassembles text Bubble Tea's decoder hands on as unknown input.
// Its decoder takes a valid encoding of U+FFFD for a decoding error and
// passes the bytes on one at a time, each as the rune of the same number;
// together they are the character.
type utf8Input struct{ pending []byte }

// add takes one piece of unknown input and returns the key press it
// completes, if any. Input that cannot be the start or continuation of a
// valid character is dropped.
func (u *utf8Input) add(data string) (tea.KeyPressMsg, bool) {
	r, size := utf8.DecodeRuneInString(data)
	if size != len(data) || r < utf8.RuneSelf || r > maxByte {
		u.pending = nil // an unrecognised sequence, not a byte of text
		return tea.KeyPressMsg{}, false
	}
	u.pending = append(u.pending, byte(r))
	if !utf8.FullRune(u.pending) {
		if len(u.pending) >= utf8.UTFMax || !utf8.RuneStart(u.pending[0]) {
			u.pending = nil
		}
		return tea.KeyPressMsg{}, false
	}
	r, size = utf8.DecodeRune(u.pending)
	text := string(u.pending)
	u.pending = nil
	if size != len(text) || r == utf8.RuneError && size == 1 {
		return tea.KeyPressMsg{}, false // malformed
	}
	return tea.KeyPressMsg{Code: r, Text: text}, true
}

// reset forgets a partial character when other input comes between its bytes.
func (u *utf8Input) reset() { u.pending = nil }
