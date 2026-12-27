package izapple2

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testMachine(t *testing.T, overrides map[string]string) *Apple2 {
	t.Helper()
	a, err := CreateAppleFromModel("2enh", overrides, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.Init()
	return a
}

func TestDisassembleFromReset(t *testing.T) {
	a := testMachine(t, nil)
	pc := a.GetPC()

	instructions := a.Disassemble(pc, 10)
	if len(instructions) != 10 {
		t.Fatalf("%v instructions disassembled, expected 10", len(instructions))
	}

	// The disassembly has to follow the execution while there are no jumps
	if instructions[0].Address != pc || instructions[0].Text == "" {
		t.Errorf("unexpected first instruction %v", instructions[0])
	}
	next := instructions[0].Address
	for _, instruction := range instructions {
		if instruction.Address != next {
			t.Errorf("instruction at $%04x, expected $%04x", instruction.Address, next)
		}
		next += uint16(len(instruction.Bytes))
	}
}

func TestDisassembleKeepsAwayFromTheSoftSwitches(t *testing.T) {
	a := testMachine(t, nil)
	for _, address := range []uint16{0xbff0, 0xc000, 0xc0f0, 0xc3f0, 0xcff0, 0xfffd} {
		activeSlot := a.mmu.activeSlot
		for _, instruction := range a.Disassemble(address, 50) {
			for i := range instruction.Bytes {
				at := instruction.Address + uint16(i)
				if at >= 0xc000 && at < 0xc100 || at == 0xcfff {
					t.Errorf("$%04x read disassembling $%04x", at, address)
				}
			}
		}
		if a.mmu.activeSlot != activeSlot {
			t.Errorf("active slot changed disassembling $%04x", address)
		}
	}
}

func TestStep(t *testing.T) {
	a := testMachine(t, nil)
	before := a.GetCPUState()
	a.Step()
	after := a.GetCPUState()
	if after.Cycles <= before.Cycles || after.PC == before.PC {
		t.Errorf("no instruction executed, from %v to %v", before, after)
	}
}

func TestEjectDisk(t *testing.T) {
	a := testMachine(t, nil)
	a.RunCycles(3_000_000) // With the drive turning

	if drive := a.GetRemovableMediaDrives()[0]; drive.Media == "" || drive.Slot != 6 || drive.Drive != 1 {
		t.Fatalf("unexpected drive %v", drive)
	}
	if err := a.EjectDisk(0); err != nil {
		t.Fatal(err)
	}
	if media := a.GetRemovableMediaDrives()[0].Media; media != "" {
		t.Errorf("'%s' still in the drive", media)
	}
	a.RunCycles(1_000_000)

	if err := a.LoadDisk(0, "<internal>/dos33.dsk"); err != nil {
		t.Fatal(err)
	}
	if a.EjectDisk(10) == nil {
		t.Error("a drive that does not exist was ejected")
	}
}

func TestSendFunctionRunsWhilePaused(t *testing.T) {
	a := testMachine(t, nil)
	go a.Start(true)
	defer a.SendCommand(CommandKill)

	done := make(chan bool)
	a.SendFunction(func() { done <- a.IsPaused() })
	select {
	case paused := <-done:
		if !paused {
			t.Error("the machine is not paused")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the function was not called")
	}
}

func TestSetClockSpeed(t *testing.T) {
	a := testMachine(t, nil)
	for _, speed := range []string{"0", "-1", "nan", "fast"} {
		if a.SetClockSpeed(speed) == nil {
			t.Errorf("speed '%s' accepted", speed)
		}
	}
	if err := a.SetClockSpeed("2"); err != nil || a.GetClockMhz() != 2 {
		t.Errorf("speed not changed to 2 MHz: %v, %v", a.GetClockMhz(), err)
	}
	if err := a.SetClockSpeed("full"); err != nil || !a.IsFullSpeed() {
		t.Error("speed not changed to full")
	}
}

func TestSetTracers(t *testing.T) {
	a := testMachine(t, map[string]string{"s4": "mouse,tracess=true"})
	slotMask := a.io.traceMask

	if err := a.SetTracers([]string{"mli", "ss"}); err != nil {
		t.Fatal(err)
	}
	if len(a.tracers) != 1 || a.io.traceMask != 0xffff {
		t.Error("the tracers were not enabled")
	}
	if a.SetTracers([]string{"unknown"}) == nil {
		t.Error("unknown tracer accepted")
	}
	if len(a.tracers) != 1 {
		t.Error("the tracers changed with an invalid list")
	}
	if err := a.SetTracers(nil); err != nil {
		t.Fatal(err)
	}
	if len(a.tracers) != 0 || a.io.traceMask != slotMask {
		t.Error("the tracers were not disabled")
	}
}

func TestReplaceTape(t *testing.T) {
	var recorder tapeRecorder
	recorder.tone(770, 2)
	filename := filepath.Join(t.TempDir(), "tape.wav")
	err := os.WriteFile(filename, wavBytes8BitMono(recorder.samples), 0644)
	if err != nil {
		t.Fatal(err)
	}

	a := testMachine(t, map[string]string{"tape": filename})
	tickers := len(a.tickers)
	a.io.cassette.read(a.GetCycles())
	if info := a.GetTapeInfo(); !info.Playing || info.Name != filename || info.Duration < 1.9 {
		t.Errorf("unexpected tape %v", info)
	}

	if err := a.LoadTape(filename); err != nil {
		t.Fatal(err)
	}
	if a.IsFastModeRequested() || len(a.tickers) != tickers {
		t.Error("the tape replaced is still there")
	}

	a.EjectTape()
	if a.GetTapeInfo().Name != "" || len(a.tickers) != tickers-1 {
		t.Error("the tape was not ejected")
	}
}

func TestSoftSwitchesByModel(t *testing.T) {
	a := testMachine(t, nil)
	names := func(a *Apple2) string {
		var list strings.Builder
		for _, s := range a.GetSoftSwitches() {
			list.WriteString(s.Name + " ")
		}
		return list.String()
	}
	if !strings.Contains(names(a), "RAMRD") {
		t.Error("the //e switches are missing")
	}

	plus, err := CreateAppleFromModel("2plus", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(names(plus), "RAMRD") {
		t.Error("the //e switches are on the ][+")
	}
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

func TestDisassembleEdges(t *testing.T) {
	a := newTestMachine(t, "2enh", nil)
	if code := a.Disassemble(0x300, -1); len(code) != 0 {
		t.Error("there are instructions")
	}
	for i, value := range []uint8{0xd0, 0xfe, 0x90, 0x10, 0xbf, 0x12, 0x02, 0x60} {
		a.mmu.Poke(0x300+uint16(i), value)
	}
	code := a.Disassemble(0x300, 4)
	for i, expected := range []string{"BNE $0300", "BCC $0314", "BBS3 $12 $0309", "RTS"} {
		if code[i].Text != expected {
			t.Errorf("%q instead of %q", code[i].Text, expected)
		}
	}
	a.mmu.Poke(0xbfff, 0x60)
	for _, address := range []uint16{0xbfff, 0xffff} {
		if code := a.Disassemble(address, 3); address == 0xbfff && len(code) != 1 || len(code) > 1 {
			t.Errorf("%v instructions at %04x", len(code), address)
		}
	}
}

func TestTracerNames(t *testing.T) {
	a := newTestMachine(t, "2enh", nil)
	if err := a.SetTracers([]string{" MLI", "mli", "none", "cpmfull"}); err != nil || len(a.tracers) != 2 {
		t.Errorf("%v tracers, %v", len(a.tracers), err)
	}
	if err := a.SetTracers([]string{"nosuch"}); err == nil {
		t.Error("an unknown tracer is accepted")
	}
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

func TestEjectKeepsTheLastWrite(t *testing.T) {
	dsk := writableCopy(t, "<internal>/dos33.dsk")
	for path, card := range map[string]string{
		dsk: "diskii", wozCopy(t, false): "diskii", wozCopy(t, false): "diskiiseq",
	} {
		t.Run(card+" "+filepath.Ext(path), func(t *testing.T) {
			before := readFile(t, path)
			a, keys := bootWoz(t, card, path, "")
			a.RunCycles(20_000_000)
			typeLine(t, a, keys, "UNLOCK HELLO")
			if err := a.EjectDisk(0); err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(before, readFile(t, path)) {
				t.Error("the change was lost")
			}
		})
	}
}

func TestPrepareDisk(t *testing.T) {
	disk := readFile(t, "resources/dos33.dsk")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(disk) }))
	a := testMachine(t, nil)
	path := server.URL + "/good.dsk"
	insert, err := a.PrepareDisk(0, path)
	server.Close() // It is not needed anymore
	if err != nil {
		t.Fatal(err)
	}
	if name := a.GetRemovableMedia()[0].Media; name == path {
		t.Error("the disk is inserted too soon")
	}
	if err := insert(); err != nil {
		t.Fatal(err)
	}
	if name := a.GetRemovableMedia()[0].Media; name != path {
		t.Errorf("the drive has %q", name)
	}
}
