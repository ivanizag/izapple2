package main

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/ivanizag/izapple2/frontend/shared"
)

// joystickSource is what moves the paddles of the machine
type joystickSource string

const (
	joystickAuto     joystickSource = "auto" // The gamepads, or the mouse without them
	joystickGamepads joystickSource = "gamepads"
	joystickMouse    joystickSource = "mouse"
	joystickNone     joystickSource = "none"
)

var joystickSourceNames = []struct {
	source joystickSource
	name   string
}{
	{joystickAuto, "Automatic"},
	{joystickGamepads, "Gamepads"},
	{joystickMouse, "Mouse"},
	{joystickNone, "Disconnected"},
}

const joystickPeriod = time.Second / 60

// joysticks is the izapple2.JoysticksProvider of the machine: the gamepads, the
// mouse and the apple keys
type joysticks struct {
	mutex   sync.Mutex // Read from the emulation goroutine
	paddles *shared.Paddles

	source           joystickSource
	machineUsesMouse bool
	names            []string // Of the gamepads connected
	usingMouse       bool
	closed           bool // GLFW is gone or about to
}

func newJoysticks(source joystickSource) *joysticks {
	j := &joysticks{source: source}
	j.rebuild()
	return j
}

// rebuild plugs the paddles for the source selected and the gamepads present
func (j *joysticks) rebuild() {
	gamepads := len(j.names)
	if j.source == joystickMouse || j.source == joystickNone {
		gamepads = 0
	}
	// The same mouse can't be a mouse and a joystick, unless asked for
	j.usingMouse = j.source == joystickMouse ||
		j.source == joystickAuto && gamepads == 0 && !j.machineUsesMouse

	paddles := shared.NewPaddles(gamepads, j.usingMouse)
	j.mutex.Lock()
	j.paddles = paddles
	j.mutex.Unlock()
}

func (j *joysticks) setSource(source joystickSource) {
	j.source = source
	j.rebuild()
}

func (j *joysticks) setMachineUsesMouse(value bool) {
	j.machineUsesMouse = value
	j.rebuild()
}

// update changes the paddles while the machine is not looking
func (j *joysticks) update(f func(p *shared.Paddles)) {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	f(j.paddles)
}

// ReadButton returns whether a pushbutton is pressed
func (j *joysticks) ReadButton(i int) bool {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	return j.paddles.ReadButton(i)
}

// ReadPaddle returns the position of a paddle and whether it is plugged
func (j *joysticks) ReadPaddle(i int) (uint8, bool) {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	return j.paddles.ReadPaddle(i)
}

// poll reads the gamepads. GLFW, that Fyne has already initialized, wants to be
// called from the main thread.
func (j *joysticks) poll() {
	for range time.Tick(joystickPeriod) {
		fyne.Do(j.readGamepads)
	}
}

func (j *joysticks) readGamepads() {
	const maxGamepads = 2

	if j.closed {
		return
	}
	present := make([]glfw.Joystick, 0, maxGamepads)
	names := make([]string, 0, maxGamepads)
	for id := glfw.Joystick1; id <= glfw.JoystickLast && len(present) < maxGamepads; id++ {
		if id.Present() && (id.IsGamepad() || isJoystick(len(id.GetAxes()), len(id.GetButtons()))) {
			present = append(present, id)
			names = append(names, id.GetName())
		}
	}
	if len(names) != len(j.names) {
		j.names = names
		j.rebuild()
	}
	if j.source == joystickMouse || j.source == joystickNone {
		return
	}

	j.update(func(p *shared.Paddles) {
		for i, id := range present {
			readGamepad(p, i, id)
		}
	})
}

// isJoystick returns whether a device of an unknown model can be a joystick.
// Some keyboards, mice and light controllers are announced as one: they have a
// single axis, no buttons, or as many as keys.
func isJoystick(axes int, buttons int) bool {
	const maxButtons = 40
	return axes >= 2 && buttons >= 1 && buttons <= maxButtons
}

func readGamepad(p *shared.Paddles, i int, id glfw.Joystick) {
	if id.IsGamepad() {
		// The layout is known, use also the directional pad
		state := id.GetGamepadState()
		if state == nil {
			return
		}
		pressed := func(button glfw.GamepadButton) bool {
			return state.Buttons[button] == glfw.Press
		}
		x := withPad(state.Axes[glfw.AxisLeftX], pressed(glfw.ButtonDpadLeft), pressed(glfw.ButtonDpadRight))
		y := withPad(state.Axes[glfw.AxisLeftY], pressed(glfw.ButtonDpadUp), pressed(glfw.ButtonDpadDown))
		p.SetAxis(i, 0, axisValue(x))
		p.SetAxis(i, 1, axisValue(y))
		p.SetButton(i, 0, pressed(glfw.ButtonA) || pressed(glfw.ButtonX) || pressed(glfw.ButtonLeftBumper))
		p.SetButton(i, 1, pressed(glfw.ButtonB) || pressed(glfw.ButtonY) || pressed(glfw.ButtonRightBumper))
		return
	}

	for axis, value := range id.GetAxes() {
		p.SetAxis(i, axis, axisValue(value))
	}
	var buttons [2]bool
	for button, action := range id.GetButtons() {
		buttons[button%2] = buttons[button%2] || action == glfw.Press
	}
	p.SetButton(i, 0, buttons[0])
	p.SetButton(i, 1, buttons[1])
}

func withPad(axis float32, negative bool, positive bool) float32 {
	switch {
	case negative:
		return -1
	case positive:
		return 1
	}
	return axis
}

func axisValue(value float32) int16 {
	return int16(max(min(value, 1), -1) * 32767)
}
