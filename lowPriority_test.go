package izapple2

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVeryLowSpeed(t *testing.T) {
	a := newTestMachine(t, "2plus", map[string]string{"speed": "0.01", "s6": "empty"})
	done := make(chan struct{})
	go func() {
		a.Run()
		close(done)
	}()
	start := time.Now()
	time.Sleep(500 * time.Millisecond)
	a.SendCommand(CommandKill)
	<-done
	expected := time.Since(start).Seconds() * 10_000
	if cycles := float64(a.GetCycles()); cycles > expected*1.5 || cycles < expected/2 {
		t.Errorf("%v cycles, about %.0f expected", cycles, expected)
	}

	for _, speed := range []string{"0", "0.0001", "Inf", "NaN", "1e300", "-1"} {
		if a.SetClockSpeed(speed) == nil {
			t.Errorf("the speed %v is accepted", speed)
		}
	}
}

func TestStopAtACycle(t *testing.T) {
	a := newTestMachine(t, "2plus", map[string]string{"speed": "full", "s6": "empty"})
	const cycle = 1_000_000
	a.SetCycleBreakpoint(cycle)
	done := make(chan struct{})
	go func() {
		a.Run()
		close(done)
	}()
	for range 500 {
		if a.IsPaused() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.SendCommand(CommandKill)
	<-done
	if over := a.GetCycles() - cycle; over > 8 {
		t.Errorf("it stops at %v", a.GetCycles())
	}
}

func TestSpeedAfterAPause(t *testing.T) {
	a := newTestMachine(t, "2plus", map[string]string{"speed": "4", "s6": "empty"})
	go a.Run()
	defer a.SendCommand(CommandKill)
	time.Sleep(450 * time.Millisecond) // It has the speed of the first million of cycles
	a.SendCommand(CommandPause)
	time.Sleep(100 * time.Millisecond)
	a.SendCommand(CommandStart)
	time.Sleep(150 * time.Millisecond) // The first measure after the pause
	speed := make(chan float64)
	a.SendFunction(func() { speed <- a.GetCurrentFreqMHz() })
	if mhz := <-speed; mhz > 5 {
		t.Errorf("the speed is %v", mhz)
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

func TestInvalidCardParameters(t *testing.T) {
	for config, isValid := range map[string]bool{
		"diskii,sectors13=abc":  false,
		"diskii,sectors13=TRUE": true,
		"diskii,sectors13":      true,
		"multirom,basic=5":      false,
		"multirom,bank=99":      false,
		"multirom,bank=6":       true,
		"brainboard2,bank=abc":  false,
		"dan2sd,slot1file=20":   false,
		"nosuch":                false,
	} {
		_, err := CreateAppleFromModel("2plus", map[string]string{"s4": config}, nil)
		if (err == nil) != isValid {
			t.Errorf("%v: %v", config, err)
		}
		if config == "nosuch" && err != nil && !strings.Contains(err.Error(), "no card") {
			t.Errorf("the error is not clear: %v", err)
		}
	}
}

func TestSavedNamesInOneLine(t *testing.T) {
	settings, err := GetModelConfiguration("2plus")
	if err != nil {
		t.Fatal(err)
	}
	settings["name"] = "One\ntwo"
	path := filepath.Join(t.TempDir(), "a.cfg")
	if err := SaveConfiguration(path, settings); err != nil {
		t.Fatal(err)
	}
	if loaded, err := GetModelConfiguration(path); err != nil || loaded["name"] != "One two" {
		t.Errorf("%q, %v", loaded["name"], err)
	}
}
