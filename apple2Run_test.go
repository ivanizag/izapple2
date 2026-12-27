package izapple2

import (
	"strings"
	"testing"
	"time"
)

func TestSendingCommandsNeverBlocks(t *testing.T) {
	a := newTestMachine(t, "2plus", map[string]string{"s6": "empty"})
	for range 1001 {
		a.SendCommand(CommandToggleSpeed)
	}
	a.drainCommands()
	if a.cycleDurationNs != 0 {
		t.Error("there are commands lost")
	}
}

func TestTheKeysTypedWhilePausedAreNotLost(t *testing.T) {
	a, err := CreateAppleFromModel("2plus", map[string]string{"s6": "empty"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	keyboard := NewKeyboardChannel(a)
	a.Init()
	cyclesToText(t, a, "]", 10_000_000)

	text := strings.Repeat("ABCDEFGHIJ", 12)
	keyboard.PutText(text) // Without the machine running, and without blocking
	a.RunCycles(10_000_000)
	if screen := strings.ReplaceAll(a.ScreenText(), "\n", ""); !strings.Contains(screen, text) {
		t.Errorf("there are letters missing:\n%v", a.ScreenText())
	}
}

func TestKeyPacer(t *testing.T) {
	var p KeyPacer
	p.Given(1000)
	if p.Ready(false, 1010) {
		t.Error("a key replaces one that is being read")
	}
	if !p.Ready(false, 1000+keyPatience) {
		t.Error("a key waits forever for the software that does not take them")
	}
	p.Given(1000 + keyPatience)
	if !p.Ready(false, 1001+keyPatience) {
		t.Error("the software that does not take the keys gets them late")
	}
	p.Ready(true, 2000+keyPatience)
	p.Given(2000 + keyPatience)
	if p.Ready(false, 2001+keyPatience) {
		t.Error("a key replaces one that is being read, after a pause")
	}
}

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
		if _, err := CreateAppleFromModel("2plus", map[string]string{"speed": speed}, nil); err == nil {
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
	done := make(chan struct{})
	go func() {
		a.Run()
		close(done)
	}()
	time.Sleep(450 * time.Millisecond) // It has the speed of the first million of cycles
	a.SendCommand(CommandPause)
	time.Sleep(100 * time.Millisecond)
	a.SendCommand(CommandStart)
	time.Sleep(150 * time.Millisecond) // The first measure after the pause
	a.SendCommand(CommandKill)
	<-done
	if mhz := a.GetCurrentFreqMHz(); mhz > 5 {
		t.Errorf("the speed is %v", mhz)
	}
}
