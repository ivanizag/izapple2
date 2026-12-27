package izapple2

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheMouseCardWorksWithoutAMouse(t *testing.T) {
	a, err := CreateAppleFromModel("2enh", map[string]string{"s4": "mouse"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range uint16(14) {
		if i != 1 {
			a.mmu.Poke(0xc0c0+i, 0x0f)
		}
	}
	if x, y, pressed := a.cards[4].(*CardMouse).readMouse(); x != 0 || y != 0 || pressed {
		t.Error("the mouse moves")
	}
	if value := clampMouse(0xffff, 100, 200); value != 199 {
		t.Errorf("the end of the bounds is %v", value)
	}
	if value := clampMouse(0, 100, 200); value != 100 {
		t.Errorf("the start of the bounds is %v", value)
	}
}

func TestFujinetSurvivesMalformedCalls(t *testing.T) {
	d := NewSmartPortFujinetNetwork()
	for _, code := range []uint8{'O', 'P', 'Q', 0xfc} {
		d.control(nil, code)
	}
	d.control([]uint8{1}, 0xfc)
	d.control(nil, 'P')
	d.control([]uint8("\x0c\x00N:http://a b:%zz"), 'O')
	d.control([]uint8{1}, 0xfc)
	d.control(nil, 'P')
}

func TestThePrinterFileIsMadeWhenItPrints(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	a := newTestMachine(t, "2plus", map[string]string{"s1": `parallel,file="` + path + `"`, "s6": "empty"})
	card := a.cards[1].(*CardParallelPrinter)
	if isFile(path) {
		t.Error("there is a file without printing")
	}
	card.printByte('A')
	card.printByte('B')
	if text := readFile(t, path); string(text) != "AB" || card.GetInfo()["file"] != path {
		t.Errorf("%q is printed on %v", text, card.GetInfo()["file"])
	}

	a = newTestMachine(t, "2plus", map[string]string{"s1": `parallel,file="` + dir + `/no/out.txt"`, "s6": "empty"})
	card = a.cards[1].(*CardParallelPrinter)
	card.printByte('A')
	if info := card.GetInfo(); info["error"] == "" || info["printed"] != "0 bytes" {
		t.Errorf("the error is hidden: %v", info)
	}
}

func TestBase64aWithClock(t *testing.T) {
	a := newTestMachine(t, "base64a", map[string]string{"nsc": "main"})
	without := newTestMachine(t, "base64a", nil)
	a.RunCycles(10_000_000)
	without.RunCycles(10_000_000)
	if text := a.ScreenText(); strings.TrimSpace(text) == "" || text != without.ScreenText() {
		t.Errorf("the clock changes the screen:\n%v", text)
	}
}
