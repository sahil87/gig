package menu

import (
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

// keyOf maps a key press onto the menu's keys. Bubble Tea decodes the
// terminal's bytes; ok is false for a key the menu does not use.
func keyOf(msg tea.KeyPressMsg) (key Key, ok bool) {
	switch {
	case msg.Code == 'c' && msg.Mod == tea.ModCtrl:
		return KeyInterrupt, true
	case msg.Code == 'h' && msg.Mod == tea.ModCtrl: // ^H is Backspace on some terminals
		return KeyBackspace, true
	}
	switch msg.Code {
	case tea.KeyUp:
		return KeyUp, true
	case tea.KeyDown:
		return KeyDown, true
	case tea.KeyLeft:
		return KeyLeft, true
	case tea.KeyRight:
		return KeyRight, true
	case tea.KeyEscape:
		return KeyEscape, true
	case tea.KeyEnter:
		return KeyEnter, true
	case tea.KeyBackspace:
		return KeyBackspace, true
	}
	// Text is set only for a printable key, typed with no modifier but Shift.
	if r, size := utf8.DecodeRuneInString(msg.Text); size > 0 && size == len(msg.Text) && r != utf8.RuneError {
		return Key(r), true
	}
	return 0, false
}
