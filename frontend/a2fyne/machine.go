package main

import (
	"fmt"
	"maps"
	"runtime/debug"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"

	"github.com/ivanizag/izapple2"
	"github.com/ivanizag/izapple2/screen"
)

/*
The machine being emulated. It runs on its own goroutine and is thrown away when
the user changes the configuration, or turns it off and on.

The methods of izapple2.Apple2 that look into the machine or change it are
called on that goroutine, with do(). What the interface shows comes from the
status, taken there ten times per second.
*/

const (
	statusPeriod = 100 * time.Millisecond

	// How long to wait for the machine to attend a command. Loading a disk from
	// an URL can take this long.
	machineTimeout = 5 * time.Second
)

// machine is a machine running, or that has been running
type machine struct {
	a        *izapple2.Apple2
	settings map[string]string // The configuration, with the disks inserted since
	keyboard *keyboard

	speed string        // Speed to go back to from full speed
	done  chan struct{} // Closed when the emulation ends
	dead  atomic.Bool
}

// cardStatus is what a card tells about itself
type cardStatus struct {
	name string // Empty when there is no card in the slot
	info map[string]string
}

// status is what the interface shows of the machine
type status struct {
	paused     bool
	fullSpeed  bool
	fastMode   bool
	forceCaps  bool
	freqMHz    float64
	clockMHz   float64
	videoMode  string
	cgPage     int
	cgPages    int
	auxBank    int
	auxBanks   int
	breakPoint bool
	cpu        izapple2.CPUState
	drives     []izapple2.DriveInfo
	tape       izapple2.TapeInfo
	cards      [8]cardStatus
}

func newMachine(settings map[string]string) (*machine, error) {
	settings = maps.Clone(settings)
	settings["showconfig"] = "false" // It would end the process

	a, err := createApple(settings)
	if err != nil {
		return nil, err
	}

	speed := settings["speed"]
	if speed == "full" || speed == "" {
		speed = "ntsc"
	}
	return &machine{
		a:        a,
		settings: settings,
		keyboard: newKeyboard(a),
		speed:    speed,
		done:     make(chan struct{}),
	}, nil
}

// createApple builds the machine. A bad ROM can make the emulator panic.
func createApple(settings map[string]string) (a *izapple2.Apple2, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the machine can't be built: %v", r)
		}
	}()
	return izapple2.CreateAppleFromConfiguration(settings)
}

// run emulates the machine until it is stopped. If the emulation breaks, as it
// does when a 6502 finds an invalid instruction, crashed is called.
func (m *machine) run(crashed func(reason string)) {
	go func() {
		defer close(m.done)
		defer func() {
			m.dead.Store(true)
			if r := recover(); r != nil {
				fmt.Printf("The machine crashed: %v\n%s", r, debug.Stack())
				crashed(fmt.Sprint(r))
			}
		}()
		m.a.Run()
	}()
}

// do calls a function on the goroutine of the emulation, without waiting
func (m *machine) do(f func()) {
	if !m.dead.Load() {
		m.a.SendFunction(f)
	}
}

func (m *machine) command(id int) {
	if !m.dead.Load() {
		m.a.SendCommand(id)
	}
}

// pauseAndWait stops the machine so that its disks are not written anymore. It
// returns whether it was running. Not to be called from the interface.
func (m *machine) pauseAndWait() bool {
	if m.dead.Load() {
		return false
	}

	paused := make(chan bool, 1)
	m.do(func() { paused <- m.a.IsPaused() })
	m.command(izapple2.CommandPause)
	ready := make(chan struct{})
	m.do(func() { close(ready) })

	select {
	case <-ready:
		return !<-paused
	case <-m.done:
	case <-time.After(machineTimeout):
	}
	return false
}

// stop ends the emulation. Not to be called from the interface.
func (m *machine) stop() {
	m.command(izapple2.CommandKill)
	select {
	case <-m.done:
	case <-time.After(machineTimeout):
	}
	m.dead.Store(true)
}

// readStatus looks at the machine. To be called with do().
func (m *machine) readStatus() *status {
	a := m.a
	s := &status{
		paused:     a.IsPaused(),
		fullSpeed:  a.IsFullSpeed(),
		fastMode:   a.IsFastModeRequested(),
		forceCaps:  a.IsForceCaps(),
		freqMHz:    a.GetCurrentFreqMHz(),
		clockMHz:   a.GetClockMhz(),
		videoMode:  screen.VideoModeName(a.GetVideoSource()),
		breakPoint: a.BreakPoint(),
		cpu:        a.GetCPUState(),
		drives:     a.GetRemovableMediaDrives(),
		tape:       a.GetTapeInfo(),
	}
	s.cgPage, s.cgPages = a.GetCgPageInfo()
	s.auxBank, s.auxBanks = a.GetAuxiliaryBank()
	for i, card := range a.GetCards() {
		if card != nil {
			s.cards[i] = cardStatus{card.GetName(), card.GetInfo()}
		}
	}
	return s
}

// setSlotParam changes a parameter of the card in a slot on the configuration
// of the machine, to have it when it is turned off and on
func setSlotParam(settings map[string]string, slot int, param string, value string) {
	key := fmt.Sprintf("s%v", slot)
	card, params := izapple2.ParseSlotConfiguration(settings[key])
	params[param] = value
	settings[key] = izapple2.FormatSlotConfiguration(card, params)
}

/*
start replaces the machine with another one with the settings given. The machine
is built in the background, as the disks can come from the network, and the
current one goes on if the new one can't be built.
*/
func (u *ui) start(settings map[string]string) {
	if u.starting {
		return
	}
	u.starting = true
	settings = maps.Clone(settings) // The current machine can still change its own
	u.showMessage("Starting " + settings["name"] + "...")

	previous := u.machine
	go func() {
		wasRunning := false
		if previous != nil {
			// The disks have to be saved before loading them again
			wasRunning = previous.pauseAndWait()
		}

		m, err := newMachine(settings)
		if err == nil && previous != nil {
			previous.stop()
		}

		fyne.Do(func() {
			u.starting = false
			if err != nil {
				if wasRunning {
					previous.command(izapple2.CommandStart)
				}
				u.showError("The machine can't be started", err)
				return
			}
			u.attach(m)
		})
	}()
}

// attach connects a new machine to the interface and turns it on
func (u *ui) attach(m *machine) {
	u.setMachine(m)

	m.a.SetKeyboardProvider(m.keyboard)
	m.a.SetJoysticksProvider(u.joysticks)
	m.a.SetMouseProvider(u.mouse)
	u.joysticks.setMachineUsesMouse(m.a.UsesMouse())
	u.audio.attach(m.a)
	u.tracers = tracersFromSettings(m.settings)
	if u.screenModePending {
		u.screenModePending = false
		u.setScreenMode(m.a.GetScreenMode())
	}

	m.run(func(reason string) {
		fyne.Do(func() { u.machineCrashed(m, reason) })
	})

	u.win.SetTitle(fmt.Sprintf("%s - %s", m.settings["name"], appName))
	u.saveLastMachine()
	u.showMessage(m.settings["name"] + " started")
	u.screen.setMachineOff(false)
	u.refreshMenus()
	u.sidebar.machineChanged()
	u.focusScreen()
}

// powerOff turns the machine off
func (u *ui) powerOff() {
	m := u.machine
	if m == nil || u.starting {
		return
	}
	u.lastSettings = m.settings
	u.setMachine(nil)
	u.audio.detach()
	go m.stop()

	u.win.SetTitle(appName)
	u.screen.setMachineOff(true)
	u.refreshMenus()
	u.sidebar.machineChanged()
	u.statusBar.update(nil, u)
	u.toolbar.update(nil)
}

// powerCycle turns the machine off and on, with the disks it has now
func (u *ui) powerCycle() {
	if u.machine != nil {
		u.start(u.machine.settings)
	} else if u.lastSettings != nil {
		u.start(u.lastSettings)
	} else {
		u.showGallery()
	}
}

func (u *ui) machineCrashed(m *machine, reason string) {
	if u.machine != m {
		return
	}
	u.powerOff()
	u.showConfirm("The machine crashed",
		"The emulation can't go on:\n\n"+reason+"\n\nThe console has the details.",
		"Power on again", u.powerCycle)
}

// pollStatus keeps the status shown up to date, until the window is closed
func (u *ui) pollStatus() {
	var pending atomic.Pointer[machine] // The machine asked and still not answering
	for range time.Tick(statusPeriod) {
		fyne.Do(func() {
			m := u.machine
			if m == nil || pending.Load() == m {
				return
			}
			pending.Store(m)
			m.do(func() {
				s := m.readStatus()
				pending.Store(nil)
				fyne.Do(func() {
					if u.machine == m {
						u.updateStatus(s)
					}
				})
			})
		})
	}
}
