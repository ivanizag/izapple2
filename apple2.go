package izapple2

import (
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
	"time"

	"github.com/ivanizag/iz6502"
	"github.com/ivanizag/izapple2/screen"
	"github.com/ivanizag/izapple2/storage"
)

// Apple2 represents all the components and state of the emulated machine
type Apple2 struct {
	Name  string
	cpu   *iz6502.State
	mmu   *memoryManager
	io    *ioC0Page
	video screen.VideoSource
	cg    *CharacterGenerator

	cards       [8]Card
	tracers     []executionTracer
	tickers     []ticker
	nextTick    uint64 // Cycle when the tickers run again
	irqRequests uint16 // Bitmask of the sources asserting the IRQ line

	softVideoSwitch softVideoSwitchProvider
	board           string
	isApple2e       bool
	isApple2c       bool
	hasLowerCase    bool
	isFourColors    bool // An Apple II without the 6 color mod
	usesMouse       bool
	commands        commandQueue
	cpuMemory       iz6502.Memory // What the processor reads, the mmu or something before it

	dmaActive bool
	dmaSlot   int

	cycles               uint64
	cycleDurationNs      float64 // Current speed. Inverse of the cpu clock in Ghz
	fastRequestsCounter  int32
	cycleBreakpoint      atomic.Uint64
	breakPoint           atomic.Bool
	profile              bool
	paused               atomic.Bool
	cpuTrace             bool
	forceCaps            bool
	iic80ColumnSwitch    bool // The 80/40 switch of the Apple IIc is up, on 80 columns
	screenMode           int
	removableMediaDrives []removableMediaDrive

	currentFreqMHz float64

	// With a start time, the machine runs on its own time and random
	// source, see apple2Time.go. Zero and nil to use the ones of the host.
	startTime time.Time
	random    *rand.Rand
}

// GetScreenMode returns the screen mode the frontends start with, as set in
// the configuration. The machine does not use it, how it is watched is up to
// the frontend.
func (a *Apple2) GetScreenMode() int {
	return a.screenMode
}

// GetCards returns the array of inserted cards
func (a *Apple2) GetCards() [8]Card {
	return a.cards
}

/*
A ticker is a part of the machine, a card or a device of the board, that
runs logic as the time goes. tick runs what is due and returns the cycle
when it has to run again, a cycle already reached is the next instruction.

The tickers run together, when the earliest of those cycles comes: tick can
be called before it is due, and does nothing then. An access to a register
that makes something due sooner calls requestTickAt. Asking for the cycle
of the next event, instead of running on every instruction, keeps the
emulation fast when it runs at full speed.
*/
type ticker interface {
	tick() uint64
}

// tickNever is returned by the tickers with nothing to wait for
const tickNever = math.MaxUint64

func (a *Apple2) registerTicker(t ticker) {
	a.tickers = append(a.tickers, t)
	a.nextTick = 0
}

// requestTickAt makes the tickers run no later than the cycle
func (a *Apple2) requestTickAt(cycle uint64) {
	if cycle < a.nextTick {
		a.nextTick = cycle
	}
}

// requestIRQ sets or clears the IRQ request of a source, a slot or a device
// of the board. The sources 0 to 7 are the slots, the devices of the boards
// take the numbers from 8. The CPU IRQ line is asserted while any source
// requests it. To be called only from the emulation goroutine.
func (a *Apple2) requestIRQ(source int, asserted bool) {
	if asserted {
		a.irqRequests |= 1 << source
	} else {
		a.irqRequests &^= 1 << source
	}
	a.cpu.SetIRQ(a.irqRequests != 0)
}

// SetKeyboardProvider attaches an external keyboard provider
func (a *Apple2) SetKeyboardProvider(kb KeyboardProvider) {
	a.io.setKeyboardProvider(kb)
}

// SetJoysticksProvider attaches an external joysticks provider
func (a *Apple2) SetJoysticksProvider(j JoysticksProvider) {
	a.io.setJoysticksProvider(j)
}

// SetMouseProvider attaches an external mouse provider
func (a *Apple2) SetMouseProvider(m MouseProvider) {
	a.io.setMouseProvider(m)
}

// UsesMouse returns true when the emulator uses the mouse
func (a *Apple2) UsesMouse() bool {
	return a.usesMouse
}

// IsPaused returns true when emulator is paused
func (a *Apple2) IsPaused() bool {
	return a.paused.Load()
}

func (a *Apple2) GetCycles() uint64 {
	return a.cycles
}

func (a *Apple2) GetCurrentFreqMHz() float64 {
	return a.currentFreqMHz
}

// GetClockMhz returns the configured CPU clock in MHz
func (a *Apple2) GetClockMhz() float64 {
	if a.cycleDurationNs == 0 {
		// Unlimited speed, report the standard clock
		return CPUClockMhz
	}
	return 1000.0 / a.cycleDurationNs
}

// SetCycleBreakpoint sets a cycle number to pause the emulator. 0 to disable
func (a *Apple2) SetCycleBreakpoint(cycle uint64) {
	a.cycleBreakpoint.Store(cycle)
	a.breakPoint.Store(false)
}

func (a *Apple2) BreakPoint() bool {
	return a.breakPoint.Load()
}

// IsProfiling returns true when profiling
func (a *Apple2) IsProfiling() bool {
	return a.profile
}

// IsForceCaps returns true when all letters are forced to upper case
func (a *Apple2) IsForceCaps() bool {
	return a.forceCaps
}

/*
SetIIc80ColumnSwitch puts the 80/40 switch of the Apple IIc up, on 80 columns,
or down, on 40 columns. The programs read it, usually when they start, to
choose the width of the text. The firmware does not use it. The other models
have no such switch.
*/
func (a *Apple2) SetIIc80ColumnSwitch(up bool) {
	a.iic80ColumnSwitch = up
}

// IsIIc80ColumnSwitchUp returns whether the 80/40 switch of the Apple IIc is up,
// on 80 columns
func (a *Apple2) IsIIc80ColumnSwitchUp() bool {
	return a.iic80ColumnSwitch
}

func (a *Apple2) GetCgPageInfo() (int, int) {
	return a.cg.getPage(), a.cg.getPages()
}

// SetCgPage selects a page of the character generator
func (a *Apple2) SetCgPage(page int) {
	if page >= 0 {
		a.cg.setPage(page)
	}
}

// IsFullSpeed returns true when the machine runs as fast as the host allows
func (a *Apple2) IsFullSpeed() bool {
	return a.cycleDurationNs == 0
}

func (a *Apple2) RequestFastMode() {
	// Note: if the fastMode is shorter than maxWaitDuration, there won't be any gain.
	atomic.AddInt32(&a.fastRequestsCounter, 1)
}

func (a *Apple2) ReleaseFastMode() {
	atomic.AddInt32(&a.fastRequestsCounter, -1)
}

// IsFastModeRequested returns true while a device, like a disk drive reading a
// track, asks to run faster than the configured speed. Start bypasses its
// throttle when it is set; the frontends that pace the emulation themselves
// with RunCycles have to give it more cycles per frame.
func (a *Apple2) IsFastModeRequested() bool {
	return atomic.LoadInt32(&a.fastRequestsCounter) > 0
}

// InsertDiskette inserts a diskette into a drive (for WASM/in-memory loading)
func (a *Apple2) InsertDiskette(unit int, diskette storage.Diskette, name string) error {
	if unit < 0 || unit >= len(a.removableMediaDrives) {
		return fmt.Errorf("unit %v not defined", unit)
	}

	// Type assert to access the diskette field
	switch d := a.removableMediaDrives[unit].drive.(type) {
	case *cardDisk2Drive:
		d.setDiskette(diskette, name)
		return nil
	default:
		// For other drive types (like sequencer), fall back to path-based loading
		// This won't work in WASM for non-standard drive types
		return fmt.Errorf("drive type %T does not support direct diskette insertion", d)
	}
}

func (a *Apple2) GetVideoSource() screen.VideoSource {
	return a.video
}
