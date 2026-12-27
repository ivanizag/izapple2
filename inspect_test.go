package izapple2

import (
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
	tickers := len(a.tickerCards)
	a.io.cassette.read(a.GetCycles())
	if info := a.GetTapeInfo(); !info.Playing || info.Name != filename || info.Duration < 1.9 {
		t.Errorf("unexpected tape %v", info)
	}

	if err := a.LoadTape(filename); err != nil {
		t.Fatal(err)
	}
	if a.IsFastModeRequested() || len(a.tickerCards) != tickers {
		t.Error("the tape replaced is still there")
	}

	a.EjectTape()
	if a.GetTapeInfo().Name != "" || len(a.tickerCards) != tickers-1 {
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
