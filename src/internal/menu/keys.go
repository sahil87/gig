package menu

import (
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

// input is one key press as the menu sees it: the Key the table's bindings
// look up, and the text it types into the model filter.
type input struct {
	key  Key
	text string
}

// normalise is the one place a Bubble Tea key press becomes menu input
// (R4f). In order: (1) the lock-state bits are cleared; (2) keypad keys
// become their main-block keys, and the keypad's printable keys type their
// character unless the terminal sent text of its own; (3) a key that still
// carries Ctrl, Alt, Meta, Super or Hyper is inert, unless it is an explicit
// binding: Ctrl-C cancels and Ctrl-H is Backspace. A table binding is found
// by the key's code, which Caps Lock leaves lower case; with Shift no table
// key is bound, as in the study's mock. The text is whatever valid UTF-8 the
// terminal delivered. ok is false for a key the menu does not use.
func normalise(msg tea.KeyPressMsg) (in input, ok bool) {
	mod := msg.Mod &^ lockModifiers
	code, text := msg.Code, msg.Text
	if main, isKeypad := keypadKeys[code]; isKeypad {
		code, text = main, ""
	} else if typed, isKeypad := keypadText[code]; isKeypad {
		code = []rune(typed)[0]
		if text == "" {
			text = typed
		}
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
	if !utf8.ValidString(text) {
		text = ""
	}
	if mod&tea.ModShift != 0 || !unicode.IsGraphic(code) {
		code = 0
	}
	return input{key: Key(code), text: text}, code != 0 || text != ""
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
	// Drop a malformed prefix a byte at a time; what follows it may still
	// be the start of a character.
	for utf8.FullRune(u.pending) {
		r, size = utf8.DecodeRune(u.pending)
		text := string(u.pending[:size])
		u.pending = u.pending[size:]
		if r != utf8.RuneError || size > 1 {
			return tea.KeyPressMsg{Code: r, Text: text}, true
		}
	}
	return tea.KeyPressMsg{}, false
}

// reset forgets a partial character when other input comes between its bytes.
func (u *utf8Input) reset() { u.pending = nil }
