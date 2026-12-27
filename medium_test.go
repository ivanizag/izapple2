package izapple2

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestMachine(t *testing.T, model string, overrides map[string]string, filenames ...string) *Apple2 {
	t.Helper()
	a, err := CreateAppleFromModel(model, overrides, filenames)
	if err != nil {
		t.Fatal(err)
	}
	a.Init()
	return a
}

func TestLookingAtTheMemoryDoesNotChangeTheClock(t *testing.T) {
	a := newTestMachine(t, "2enh", map[string]string{"nsc": "main", "romx": "true"})
	nsc := a.mmu.physicalROM.(*noSlotClockDS1216)
	rx := a.cpuMemory.(*romX)
	nsc.state, nsc.index = nscStateEnabled, 7
	rx.activationStep = 2

	a.Peek(0xf804)
	if code := a.Disassemble(0xfafe, 5); len(code) != 5 {
		t.Errorf("%v instructions", len(code))
	}
	a.Disassemble(0xf800, 5)
	if nsc.state != nscStateEnabled || nsc.index != 7 {
		t.Error("the clock has changed")
	}
	if rx.activationStep != 2 || rx.systemBank != 1 {
		t.Error("the RomX has changed")
	}

	a.cpu.SetMemory(a.cpuMemory)
	a.Step() // And the processor still has its memory
}

func TestTheSequencerDriveStops(t *testing.T) {
	a := newTestMachine(t, "2enh", map[string]string{
		"s6": `diskiiseq,disk1="woz_test_images/DOS 3.3 System Master.woz"`})
	a.RunCycles(1_000_000)
	if !a.GetRemovableMediaDrives()[0].Spinning {
		t.Error("the drive does not spin while it boots")
	}
	cyclesToText(t, a, "DOS VERSION 3.3", 100_000_000)
	a.RunCycles(20_000_000)
	if a.GetRemovableMediaDrives()[0].Spinning {
		t.Error("the drive never stops")
	}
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

func TestSmartPortBoot(t *testing.T) {
	image := writableCopy(t, "<internal>/ProDOS_2_4_3.po")
	for name, overrides := range map[string]map[string]string{
		"slot 5":            {"s5": `smartport,image1="` + image + `"`, "s6": "empty"},
		"slot 7":            {"s7": `smartport,image1="` + image + `"`, "s6": "empty"},
		"prodosblock":       {"s5": `prodosblock,image1="` + image + `"`, "s6": "empty"},
		"empty over slot 6": {"s7": "smartport", "s6": `diskii,disk1="` + image + `"`},
	} {
		for _, model := range []string{"2e", "2enh"} {
			t.Run(model+" "+name, func(t *testing.T) {
				a := newTestMachine(t, model, overrides)
				if overrides["s5"] != "" {
					// The computer only starts by itself from slot 5 with a Disk II
					keyboard := NewKeyboardChannel(a)
					a.RunCycles(3_000_000)
					a.reset()
					a.RunCycles(1_000_000)
					keyboard.PutText("PR#5")
					keyboard.PutChar(13)
				}
				if model == "2e" {
					cyclesToText(t, a, "2.4.3", 60_000_000)
				} else {
					cyclesToText(t, a, "NEW VOL", 60_000_000)
				}
			})
		}
	}
}

func TestManyFilesOnTheCommandLine(t *testing.T) {
	disk := "<internal>/dos33.dsk"
	hd := filepath.Join(t.TempDir(), "hd")
	for i := range 3 {
		if err := os.WriteFile(fmt.Sprint(hd, i), make([]uint8, 1600*512), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	settings := map[string]string{}
	files := []string{disk, disk, disk, disk, hd + "0", hd + "1"}
	if err := AddMediaToConfiguration(settings, files); err != nil {
		t.Fatal(err)
	}
	all := settings["s5"] + settings["s6"] + settings["s7"]
	if strings.Count(all, disk) != 4 || strings.Count(all, hd) != 2 {
		t.Errorf("files missing: %v", settings)
	}
	if AddMediaToConfiguration(settings, append(files, hd+"2")) == nil {
		t.Error("files are dropped without an error")
	}
}

func TestMainROMSizes(t *testing.T) {
	dir := t.TempDir()
	for size, boards := range map[int]string{
		0: "", 100: "", 12345: "", 70 * 1024: "", 8 * 1024: "2plus", 12 * 1024: "2plus", 16 * 1024: "2plus 2e",
	} {
		path := filepath.Join(dir, fmt.Sprint(size))
		if err := os.WriteFile(path, bytes.Repeat([]uint8{0xea}, size), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, model := range []string{"2plus", "2e"} {
			_, err := CreateAppleFromModel(model, map[string]string{"rom": path}, nil)
			if (err == nil) != strings.Contains(boards, model) {
				t.Errorf("%v bytes on %v: %v", size, model, err)
			}
		}
	}
}

func TestConfigurationsWorkFromAnyFolder(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := GetModelConfiguration("2plus")
	if err != nil {
		t.Fatal(err)
	}
	settings["s6"] = "diskii,disk1=resources/dos33.dsk"
	if err := SaveConfiguration(filepath.Join(dir, "base.cfg"), settings); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "child.cfg")
	if err := os.WriteFile(child, []byte("name: child\nparent: base.cfg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := GetModelConfiguration(child)
	if err != nil {
		t.Fatal(err)
	}
	_, params := ParseSlotConfiguration(loaded["s6"])
	if expected := filepath.Join(cwd, "resources", "dos33.dsk"); params["disk1"] != expected {
		t.Errorf("the disk is %q", params["disk1"])
	}
	if loaded["rom"] != settings["rom"] || loaded["tape"] != settings["tape"] {
		t.Error("the values that are not paths have changed")
	}
}

func TestTheMediaCanBeReadFromAnotherGoroutine(t *testing.T) {
	// It is for the race detector
	a := newTestMachine(t, "2enh", nil)
	done := make(chan struct{})
	go func() {
		a.RunCycles(3_000_000)
		close(done)
	}()
	for {
		select {
		case <-done:
			return
		default:
			if a.GetRemovableMedia()[0].Media == "" {
				t.Error("there is no disk")
			}
		}
	}
}
