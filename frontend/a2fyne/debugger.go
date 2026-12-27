package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
)

// debuggerWindow shows what the processor is doing, the memory and the switches
type debuggerWindow struct {
	u   *ui
	win fyne.Window

	run       *widget.Button
	step      *widget.Button
	stepOver  *widget.Button
	registers *widget.TextGrid
	stack     *widget.TextGrid
	code      *widget.TextGrid
	memory    *widget.TextGrid
	switches  *fyne.Container
	lights    []*led

	address uint16 // First address of the memory shown
	entry   *widget.Entry
	cycle   *widget.Entry
	pending *machine // The machine asked that has not answered. One that ends never does.
}

const (
	debuggerInstructions = 24
	debuggerMemoryLines  = 16
	debuggerStackBytes   = 16

	// How many instructions a subroutine can take to be stepped over
	debuggerMaxStep = 1_000_000
)

// machineView is what the debugger shows, taken all at once
type machineView struct {
	cpu      izapple2.CPUState
	paused   bool
	code     []izapple2.Instruction
	memory   []uint8
	stack    []uint8
	switches []izapple2.SoftSwitch
}

func (u *ui) showDebugger() {
	if u.debugger != nil {
		u.debugger.win.RequestFocus()
		return
	}

	d := &debuggerWindow{u: u, win: u.app.NewWindow("Debugger - " + appName)}
	u.debugger = d
	grid := func() *widget.TextGrid {
		g := widget.NewTextGrid()
		g.Scroll = fyne.ScrollNone
		return g
	}
	d.registers, d.stack, d.code, d.memory = grid(), grid(), grid(), grid()
	d.switches = container.New(layout.NewCustomPaddedVBoxLayout(2))

	d.run = widget.NewButtonWithIcon("Pause", theme.MediaPauseIcon(), u.togglePause)
	d.step = widget.NewButtonWithIcon("Step", theme.MediaSkipNextIcon(), func() {
		d.execute((*izapple2.Apple2).Step)
	})
	d.stepOver = widget.NewButtonWithIcon("Step over", theme.MediaFastForwardIcon(), func() { d.execute(stepOver) })
	cycle := widget.NewEntry()
	d.cycle = cycle
	cycle.SetPlaceHolder("Cycle to stop at")
	cycle.OnSubmitted = d.runToCycle
	bar := container.NewBorder(nil, nil,
		container.NewHBox(d.run, d.step, d.stepOver,
			widget.NewButtonWithIcon("Reset", iconReset, u.reset),
			widget.NewButtonWithIcon("Console", iconConsole, u.showConsole)),
		container.NewHBox(container.NewGridWrap(fyne.NewSize(170, 34), cycle),
			widget.NewButton("Run to it", func() { d.runToCycle(cycle.Text) })))

	d.entry = widget.NewEntry()
	d.entry.Text = "0000"
	d.entry.OnSubmitted = d.goTo
	places := widget.NewSelect(nil, nil)
	for _, place := range memoryPlaces {
		places.Options = append(places.Options, place.name)
	}
	places.PlaceHolder = "Go to..."
	places.OnChanged = func(string) { d.setAddress(memoryPlaces[places.SelectedIndex()].address) }
	const page = debuggerMemoryLines * 16
	memoryBar := container.NewHBox(widget.NewLabel("Address $"),
		container.NewGridWrap(fyne.NewSize(80, 34), d.entry),
		widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { d.setAddress(d.address - page) }),
		widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() { d.setAddress(d.address + page) }),
		places)

	left := container.NewVBox(
		newTitle("Processor"), container.NewGridWrap(fyne.NewSize(230, 222), newPanel(d.registers)),
		newTitle("Stack"), container.NewGridWrap(fyne.NewSize(230, 84), newPanel(d.stack)))
	center := container.NewBorder(newTitle("Program"), nil, nil, nil, newPanel(d.code))
	bottom := container.NewBorder(container.NewHBox(widget.NewLabelWithStyle("Memory", fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true}), memoryBar), nil, nil, nil,
		container.NewGridWrap(fyne.NewSize(700, 262), newPanel(d.memory)))
	right := container.NewBorder(newTitle("Switches"), nil, nil, nil,
		container.NewVScroll(container.New(&marginLayout{4, 0}, d.switches)))

	d.win.SetContent(container.NewBorder(bar, nil, nil,
		container.NewGridWrap(fyne.NewSize(330, 700), right),
		container.NewBorder(nil, bottom, left, nil, center)))
	d.win.Resize(fyne.NewSize(1060, 780))
	d.win.SetOnClosed(func() { u.debugger = nil })
	d.win.Show()
	d.update()
}

var memoryPlaces = []struct {
	name    string
	address uint16
}{
	{"Zero page", 0x0000},
	{"Stack", 0x0100},
	{"Input buffer", 0x0200},
	{"Vectors of DOS and ProDOS", 0x0300},
	{"Text, page 1", 0x0400},
	{"Text, page 2", 0x0800},
	{"High resolution, page 1", 0x2000},
	{"High resolution, page 2", 0x4000},
	{"ProDOS global page", 0xbf00},
	{"ROM", 0xd000},
	{"Monitor", 0xf800},
	{"Vectors of the processor", 0xff00},
}

// execute runs something on the machine while it is paused
func (d *debuggerWindow) execute(f func(a *izapple2.Apple2)) {
	d.u.withMachine(func(a *izapple2.Apple2) {
		if a.IsPaused() {
			f(a)
		}
	})
	d.update()
}

/*
stepOver executes an instruction, and all the subroutine if it is a JSR.

The subroutine has ended when the stack is as it was and the program is again
after the JSR. Not always just after it: some subroutines, as the calls to
ProDOS, have their parameters there and return after them.
*/
func stepOver(a *izapple2.Apple2) {
	const jsr, maxParameters = 0x20, 32
	before := a.GetCPUState()
	isJump := a.Peek(before.PC) == jsr
	a.Step()
	for i := 0; isJump && i < debuggerMaxStep; i++ {
		s := a.GetCPUState()
		if after := s.PC - before.PC; s.SP == before.SP && after >= 3 && after < 3+maxParameters {
			return
		}
		a.Step()
	}
}

func (d *debuggerWindow) runToCycle(text string) {
	cycle, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	m := d.u.machine
	if m == nil || d.u.status == nil {
		return
	}
	if err == nil && cycle <= d.u.status.cpu.Cycles {
		err = errors.New("the cycle has already passed")
	}
	d.cycle.SetValidationError(err)
	if err != nil {
		return
	}
	m.do(func() { m.a.SetCycleBreakpoint(cycle) })
	m.command(izapple2.CommandStart)
}

func (d *debuggerWindow) goTo(text string) {
	text = strings.ToLower(strings.TrimSpace(text))
	text = strings.TrimPrefix(strings.TrimPrefix(text, "$"), "0x")
	address, err := strconv.ParseUint(text, 16, 16)
	d.entry.SetValidationError(err)
	if err == nil {
		d.setAddress(uint16(address))
	}
}

func (d *debuggerWindow) setAddress(address uint16) {
	d.address = address
	d.entry.SetText(fmt.Sprintf("%04X", address))
	d.update()
}

// update asks the machine for its state and shows it
func (d *debuggerWindow) update() {
	m := d.u.machine
	if m == nil {
		d.showOff()
		return
	}
	if d.pending == m {
		return
	}
	d.pending = m
	address := d.address
	m.do(func() {
		view := takeView(m.a, address)
		doOnMain(func() {
			if d.pending == m {
				d.pending = nil
			}
			if d.u.debugger == d && d.u.machine == m {
				d.show(view, address)
			}
		})
	})
}

// showOff clears the window, there is no machine
func (d *debuggerWindow) showOff() {
	for _, button := range []*widget.Button{d.run, d.step, d.stepOver} {
		button.Disable()
	}
	for _, grid := range []*widget.TextGrid{d.registers, d.stack, d.memory} {
		setGrid(grid, "")
	}
	setGrid(d.code, "The machine is off")
}

func takeView(a *izapple2.Apple2, address uint16) *machineView {
	v := &machineView{cpu: a.GetCPUState(), paused: a.IsPaused(), switches: a.GetSoftSwitches()}
	v.code = a.Disassemble(v.cpu.PC, debuggerInstructions)
	for i := range debuggerMemoryLines * 16 {
		v.memory = append(v.memory, a.Peek(address+uint16(i)))
	}
	for i := int(v.cpu.SP) + 1; i <= 0xff && len(v.stack) < debuggerStackBytes; i++ {
		v.stack = append(v.stack, a.Peek(0x100+uint16(i)))
	}
	return v
}

func (d *debuggerWindow) show(v *machineView, address uint16) {
	d.run.Enable()
	if v.paused {
		setButton(d.run, "Run", theme.MediaPlayIcon())
		d.step.Enable()
		d.stepOver.Enable()
	} else {
		setButton(d.run, "Pause", theme.MediaPauseIcon())
		d.step.Disable()
		d.stepOver.Disable()
	}

	setGrid(d.registers, formatRegisters(v.cpu))
	setGrid(d.stack, formatStack(v.cpu.SP, v.stack))
	if setGrid(d.code, formatCode(v.code)) && len(v.code) > 0 {
		d.code.SetRowStyle(0, &widget.CustomTextGridStyle{
			FGColor: theme.Color(theme.ColorNameForegroundOnPrimary),
			BGColor: theme.Color(theme.ColorNamePrimary),
		})
		d.code.Refresh()
	}
	setGrid(d.memory, formatMemory(address, v.memory))

	if len(d.lights) != len(v.switches) {
		d.lights = nil
		d.switches.RemoveAll()
		for _, s := range v.switches {
			light := newLED()
			name := widget.NewLabel(s.Name)
			name.TextStyle.Monospace = true
			name.SizeName = theme.SizeNameCaptionText
			d.lights = append(d.lights, light)
			d.switches.Add(container.New(&switchLayout{}, light, name, newCaption(s.Description)))
		}
	}
	for i, s := range v.switches {
		if s.Active {
			d.lights[i].set(theme.ColorNamePrimary)
		} else {
			d.lights[i].set("")
		}
	}
}

// switchLayout places the light, the name and the description of a switch
type switchLayout struct{}

func (l *switchLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const light, name = 14, 92
	for i, column := range []struct{ x, width float32 }{
		{0, light}, {light, name}, {light + name, max(size.Width-light-name, 0)},
	} {
		objects[i].Move(fyne.NewPos(column.x, 0))
		objects[i].Resize(fyne.NewSize(column.width, size.Height))
	}
}

func (l *switchLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(200, infoLineHeight)
}

func setButton(b *widget.Button, text string, icon fyne.Resource) {
	if b.Text != text {
		b.Icon = icon
		b.SetText(text)
	}
}

// setGrid changes a text, and returns whether it was different
func setGrid(grid *widget.TextGrid, text string) bool {
	if grid.Text() == text {
		return false
	}
	grid.SetText(text)
	return true
}

func formatRegisters(cpu izapple2.CPUState) string {
	flags := []byte("NV-BDIZC")
	for i := range flags {
		if cpu.P&(0x80>>i) == 0 {
			flags[i] = '.'
		}
	}
	state := "Running the 6502"
	if cpu.DMA {
		state = fmt.Sprintf("Stopped by slot %v", cpu.DMASlot)
	}
	return fmt.Sprintf("PC  $%04X\nA   $%02X  %3d\nX   $%02X  %3d\nY   $%02X  %3d\nSP  $%02X\nP   $%02X\n\nFlags  %s\nIRQ    %s\n\n%s\nCycle  %d",
		cpu.PC, cpu.A, cpu.A, cpu.X, cpu.X, cpu.Y, cpu.Y, cpu.SP, cpu.P, flags, yesNo(cpu.IRQ), state, cpu.Cycles)
}

func formatStack(sp uint8, stack []uint8) string {
	var text strings.Builder
	for i, value := range stack {
		if i%4 == 0 {
			if i > 0 {
				text.WriteByte('\n')
			}
			fmt.Fprintf(&text, "$%04X ", 0x100+int(sp)+1+i)
		}
		fmt.Fprintf(&text, " %02X", value)
	}
	if text.Len() == 0 {
		return "Empty"
	}
	return text.String()
}

func formatCode(code []izapple2.Instruction) string {
	if len(code) == 0 {
		return "There is no program to show here"
	}
	lines := make([]string, len(code))
	for i, instruction := range code {
		bytes := fmt.Sprintf("% X", instruction.Bytes)
		lines[i] = fmt.Sprintf(" $%04X   %-8s   %-16s", instruction.Address, bytes, instruction.Text)
	}
	return strings.Join(lines, "\n")
}

func formatMemory(address uint16, memory []uint8) string {
	var text strings.Builder
	for line := 0; line*16 < len(memory); line++ {
		if line > 0 {
			text.WriteByte('\n')
		}
		start := address + uint16(line*16)
		fmt.Fprintf(&text, "$%04X ", start)
		characters := make([]byte, 16)
		for i, value := range memory[line*16 : line*16+16] {
			if i == 8 {
				text.WriteByte(' ')
			}
			if at := start + uint16(i); at >= 0xc000 && at < 0xd000 {
				text.WriteString(" --") // Reading it could change the machine
			} else {
				fmt.Fprintf(&text, " %02X", value)
			}
			characters[i] = '.'
			if value &= 0x7f; value >= ' ' && value < 0x7f {
				characters[i] = value
			}
		}
		fmt.Fprintf(&text, "   %s", characters)
	}
	return text.String()
}
