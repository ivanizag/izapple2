package izapple2

import (
	"slices"
	"sync"
	"unicode"
)

// KeyboardProvider provides a keyboard implementation
type KeyboardProvider interface {
	GetKey(strobe bool) (key uint8, ok bool)
}

/*
KeyPacer decides when the machine gets the next of the keys that are waiting.

On the Apple II a new key replaces the previous one, read or not. The software
reads a key twice: until there is one, and then again to take it. When several
keys are waiting, because the machine was paused or busy, the second read would
get another key and the first one would be lost. So a key waits for the previous
one to be taken, but only for a while: there is software that never tells that
it has read a key, and that one gets the new keys at once.
*/
type KeyPacer struct {
	givenAt   uint64 // Cycle of the last key
	impatient bool   // The software is not taking the keys
}

// keyPatience is how many cycles a key waits for the previous one to be taken,
// a tenth of a second
const keyPatience = 102_000

// Ready returns whether a key can be given on this read of the keyboard.
// strobed is whether the previous one has been taken.
func (p *KeyPacer) Ready(strobed bool, cycle uint64) bool {
	if strobed {
		p.impatient = false
		return true
	}
	if cycle-p.givenAt >= keyPatience {
		p.impatient = true
	}
	return p.impatient
}

// Given has to be called when a key is given
func (p *KeyPacer) Given(cycle uint64) {
	p.givenAt = cycle
}

// KeyboardChannel is a possible implemetation of a Keyboard provider. It never
// blocks, the keys wait for the machine to read them.
type KeyboardChannel struct {
	a     *Apple2
	mutex sync.Mutex
	keys  []uint8
	pacer KeyPacer
}

// NewKeyboardChannel returns an instance of KeyboardChannel
func NewKeyboardChannel(a *Apple2) *KeyboardChannel {
	var k KeyboardChannel
	k.a = a
	a.SetKeyboardProvider(&k)
	return &k
}

// PutText sends texts to the emulator as succesive chars
func (k *KeyboardChannel) PutText(text string) {
	for _, ch := range text {
		k.PutRune(ch)
	}
}

var macOptionChars = []rune("ı•£‰⁄‘’≈œæ€®†¥øπå∫∂ƒ™¶§∑©√ßµ„…≤≥çñŒÆ€‡∏ﬂ¯ˇ˘‹›◊˙˚˝")
var macOptionSubst = []rune("!·$%/()=qwertyopasdfghjkxcvbm,.<>cnQWETPGJKLZXVNM\"")

// PutRune sends a rune to the emulator if it is valid printable ASCII
func (k *KeyboardChannel) PutRune(ch rune) {
	// Some substitutions useful for Macs that transform chars with the option key
	pos := slices.Index(macOptionChars, ch)
	if pos >= 0 {
		ch = rune(macOptionSubst[pos])
	}

	// We will use computed text only for printable ASCII chars
	if ch >= ' ' && ch <= '~' {
		if k.a.IsForceCaps() && ch >= 'a' && ch <= 'z' {
			ch = unicode.ToUpper(ch)
		}
		k.PutChar(uint8(ch))
	}
}

// PutChar sends a character to the emulator
func (k *KeyboardChannel) PutChar(ch uint8) {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	k.keys = append(k.keys, ch)
}

// GetKey returns a pressed key if available
func (k *KeyboardChannel) GetKey(strobed bool) (key uint8, ok bool) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	cycle := k.a.GetCycles()
	if !k.pacer.Ready(strobed, cycle) || len(k.keys) == 0 {
		return 0, false
	}
	key = k.keys[0]
	k.keys = k.keys[1:]
	k.pacer.Given(cycle)
	return key, true
}
