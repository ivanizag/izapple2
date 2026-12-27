package main

import (
	"sync"
	"unicode"

	"fyne.io/fyne/v2"

	"github.com/ivanizag/izapple2"
	"github.com/ivanizag/izapple2/frontend/shared"
)

/*
keyboard has the keys waiting for the machine to read them. It is the
izapple2.KeyboardProvider of the machine.

The text pasted is kept apart: a character of it is given only once the machine
has taken the previous one, so it goes as fast as the software can read it and
nothing is lost.

It never blocks. The keys pressed while the machine does not read them, because
it is paused or busy, are kept up to a point and then forgotten.
*/
type keyboard struct {
	a *izapple2.Apple2

	mutex  sync.Mutex
	typed  []uint8
	pasted []uint8
	pacer  izapple2.KeyPacer
}

const maxTypedKeys = 32

func newKeyboard(a *izapple2.Apple2) *keyboard {
	return &keyboard{a: a}
}

// GetKey returns the next key, if there is one. The machine passes whether it
// has already read the previous one.
func (k *keyboard) GetKey(strobed bool) (uint8, bool) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	cycle := k.a.GetCycles()
	ready := k.pacer.Ready(strobed, cycle)
	if len(k.typed) > 0 {
		if !ready {
			return 0, false
		}
		key := k.typed[0]
		k.typed = k.typed[1:]
		k.pacer.Given(cycle)
		return key, true
	}
	if strobed && len(k.pasted) > 0 {
		key := k.pasted[0]
		k.pasted = k.pasted[1:]
		k.pacer.Given(cycle)
		return key, true
	}
	return 0, false
}

// putChar types a character
func (k *keyboard) putChar(char uint8) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	if len(k.typed) < maxTypedKeys {
		k.typed = append(k.typed, char)
	}
}

// putRune types a character, if the Apple II has it
func (k *keyboard) putRune(char rune) {
	if value, ok := k.translate(char); ok {
		k.putChar(value)
	}
}

func (k *keyboard) translate(char rune) (uint8, bool) {
	if char < ' ' || char > '~' {
		return 0, false
	}
	if k.a.IsForceCaps() {
		char = unicode.ToUpper(char)
	}
	return uint8(char), true
}

// paste types a text, and returns how many characters it has for the machine
func (k *keyboard) paste(text string) int {
	keys := make([]uint8, 0, len(text))
	previous := rune(0)
	for _, char := range text {
		switch {
		case char == '\n' && previous == '\r':
			// The end of line of Windows is a single return
		case char == '\n' || char == '\r':
			keys = append(keys, 13)
		case char == '\t':
			keys = append(keys, ' ')
		default:
			if value, ok := k.translate(char); ok {
				keys = append(keys, value)
			}
		}
		previous = char
	}

	k.mutex.Lock()
	defer k.mutex.Unlock()
	k.pasted = append(k.pasted, keys...)
	return len(keys)
}

// cancelPaste forgets the text still not typed
func (k *keyboard) cancelPaste() {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	k.pasted = nil
}

// pendingPaste returns how many characters of the text are left
func (k *keyboard) pendingPaste() int {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	return len(k.pasted)
}

// sharedKey translates the keys that produce a character on the Apple II and
// are not text on the host
func sharedKey(name fyne.KeyName) shared.Key {
	switch name {
	case fyne.KeyEscape:
		return shared.KeyEscape
	case fyne.KeyBackspace:
		return shared.KeyBackspace
	case fyne.KeyReturn, fyne.KeyEnter:
		return shared.KeyReturn
	case fyne.KeyTab:
		return shared.KeyTab
	case fyne.KeyDelete:
		return shared.KeyDelete
	case fyne.KeyLeft:
		return shared.KeyLeft
	case fyne.KeyRight:
		return shared.KeyRight
	case fyne.KeyUp:
		return shared.KeyUp
	case fyne.KeyDown:
		return shared.KeyDown
	case fyne.KeyF3:
		return shared.KeyF3
	}
	return shared.KeyNone
}

// charForShortcut returns the character for a key pressed with control or with
// alt, the apple keys. The toolkit does not send them as text.
func charForShortcut(name fyne.KeyName, modifier fyne.KeyModifier) (uint8, bool) {
	ctrl := modifier&fyne.KeyModifierControl != 0
	if char, ok := shared.CharForKey(sharedKey(name), ctrl); ok {
		return char, true
	}
	if name == fyne.KeySpace {
		return ' ', true
	}
	if len(name) != 1 {
		return 0, false
	}

	char := rune(name[0])
	if ctrl {
		switch char {
		case '@':
			return 0, true
		case '2', '6', '-':
			// The toolkit gives the name on the key and not what it has with
			// shift: @, ^ and _
			if modifier&fyne.KeyModifierShift != 0 {
				return map[rune]uint8{'2': 0, '6': 30, '-': 31}[char], true
			}
			return 0, false
		case '[', '\\', ']', '^', '_':
			return uint8(char - '@'), true
		}
		return shared.CharForCtrlLetter(char)
	}
	if modifier&fyne.KeyModifierShift == 0 {
		char = unicode.ToLower(char)
	}
	return uint8(char), char >= ' ' && char <= '~'
}
