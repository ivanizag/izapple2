package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
)

// sidebar is the panel at the side of the screen, with what the machine has and
// what it is doing
type sidebar struct {
	u      *ui
	object fyne.CanvasObject

	media     *fyne.Container
	drives    *fyne.Container
	panels    []*drivePanel
	hardDisks *fyne.Container
	disksKey  string // The hard disks shown
	tape      *tapePanel

	cards      *fyne.Container
	cardPanels [8]*cardPanel

	machine *machinePanel
	input   *inputPanel
}

func newSidebar(u *ui) *sidebar {
	s := &sidebar{u: u}
	s.drives = container.NewVBox()
	s.hardDisks = container.NewVBox()
	s.tape = newTapePanel(u)
	s.media = container.NewVBox(s.drives, s.hardDisks, s.tape.object)
	s.cards = container.NewVBox()
	s.machine = newMachinePanel(u)
	s.input = newInputPanel(u)

	tab := func(name string, content fyne.CanvasObject) *container.TabItem {
		return container.NewTabItem(name,
			container.NewVScroll(container.New(&marginLayout{4, 4}, content)))
	}
	s.object = container.NewAppTabs(
		tab("Media", s.media),
		tab("Cards", s.cards),
		tab("Machine", s.machine.object),
		tab("Input", s.input.object),
	)
	s.machineChanged()
	return s
}

// machineChanged clears what is shown for the machine that is gone
func (s *sidebar) machineChanged() {
	s.panels = nil
	s.drives.RemoveAll()
	s.hardDisks.RemoveAll()
	s.disksKey = ""
	s.tape.object.Hide()
	s.cards.RemoveAll()
	s.cardPanels = [8]*cardPanel{}
	if s.u.machine == nil {
		s.drives.Add(newCaption("The machine is off"))
		s.cards.Add(newCaption("The machine is off"))
	}
	s.machine.update(nil)
}

func (s *sidebar) update(st *status) {
	if len(s.panels) != len(st.drives) || len(s.drives.Objects) == 0 {
		s.panels = nil
		s.drives.RemoveAll()
		for i := range st.drives {
			p := newDrivePanel(s.u, i)
			s.panels = append(s.panels, p)
			s.drives.Add(p.object)
		}
		if len(st.drives) == 0 {
			s.drives.Add(newCaption("There are no diskette drives"))
		}
		s.tape.object.Show()
		s.media.Refresh() // It has to make room for it
	}
	for i, drive := range st.drives {
		s.panels[i].update(drive)
	}
	s.updateHardDisks()
	s.tape.update(st.tape)

	for i, card := range st.cards {
		if s.cardPanels[i] == nil {
			s.cardPanels[i] = newCardPanel(s.u, i)
			s.cards.Add(s.cardPanels[i].object)
		}
		s.cardPanels[i].update(card)
	}
	s.machine.update(st)
	s.input.update()
}

// updateHardDisks shows the images of the cards for block devices. They are
// taken from the configuration, as they can't be changed on the fly.
func (s *sidebar) updateHardDisks() {
	settings := s.u.machine.settings
	type unit struct {
		slot, number int // The units are numbered with the images there are
		param, path  string
	}
	units := []unit{}
	for slot := range 8 {
		card, params := izapple2.ParseSlotConfiguration(settings[fmt.Sprintf("s%v", slot)])
		if !hasBlockDevices(card) {
			continue
		}
		number := 0
		for i := 1; i <= 8; i++ {
			param := fmt.Sprintf("image%v", i)
			if path := params[param]; path != "" {
				number++
				units = append(units, unit{slot, number, param, path})
			}
		}
	}
	if key := fmt.Sprint(units); key != s.disksKey {
		s.disksKey = key
		s.hardDisks.RemoveAll()
		for _, un := range units {
			change := func(path string) {
				settings := s.u.currentSettings()
				setSlotParam(settings, un.slot, un.param, path)
				if path != "" {
					s.u.mediaUsed(path)
				}
				s.u.start(settings)
			}
			remove := newSmallIconButton(s.u.tips, iconEject, "Remove it, restarting the machine", func() { change("") })
			button := newSmallIconButton(s.u.tips, theme.FolderOpenIcon(), "Change it, restarting the machine", func() {
				s.u.chooseFile(s.u.win, "Choose a hard disk", diskExtensions, change)
			})
			name := newTitle(mediaTitle(un.path))
			s.hardDisks.Add(newPanel(container.NewBorder(nil,
				newCaption(fmt.Sprintf("Slot %v, unit %v", un.slot, un.number)),
				widget.NewIcon(iconHardDisk), container.NewHBox(button, remove), name)))
		}
	}
}

// driveAt returns the drive shown at a position of the window, or -1
func (s *sidebar) driveAt(position fyne.Position) int {
	tabs := s.object.(*container.AppTabs)
	if !s.u.sidebarShown || s.u.win.FullScreen() || tabs.SelectedIndex() != 0 {
		return -1
	}
	if !contains(tabs.Selected().Content, position) {
		return -1 // The panels go on out of sight
	}
	for i, p := range s.panels {
		if contains(p.object, position) {
			return i
		}
	}
	return -1
}

// diskTracks is the number of tracks of most of the diskettes
const diskTracks = 35

// drivePanel is a diskette drive
type drivePanel struct {
	object *panel
	light  *led
	name   *widget.Label
	detail *widget.Label
	track  *meter
	eject  *iconButton
}

func newDrivePanel(u *ui, i int) *drivePanel {
	p := &drivePanel{light: newLED(), name: newTitle(""), detail: newCaption("")}
	p.eject = newSmallIconButton(u.tips, iconEject, "Eject", func() { u.eject(i) })
	insert := newSmallIconButton(u.tips, theme.FolderOpenIcon(), "Insert a diskette", func() { u.insertDialog(i) })

	var more *iconButton
	more = newSmallIconButton(u.tips, theme.MoreVerticalIcon(), "Recent and built-in disks", func() {
		menu := fyne.NewMenu("", u.mediaMenu(func(path string) { u.insert(i, path) })...)
		widget.ShowPopUpMenuAtRelativePosition(menu, u.win.Canvas(), fyne.NewPos(0, more.Size().Height), more)
	})

	p.track = newMeter() // The head on the disk, from the outer track to the inner one
	p.object = newPanel(container.NewBorder(nil,
		container.NewVBox(p.detail, p.track),
		p.light, container.NewHBox(insert, p.eject, more), p.name))
	return p
}

func (p *drivePanel) update(drive driveInfo) {
	name := "Empty"
	if drive.Media != "" {
		name = mediaTitle(drive.Media)
	}
	setText(p.name, name)
	setText(p.detail, fmt.Sprintf("Slot %v, drive %v, track %v", drive.Slot, drive.Drive, drive.Track))
	p.eject.setEnabled(drive.Media != "")
	p.track.set(drive.Track / diskTracks)
	if drive.Spinning {
		p.light.set(theme.ColorNameError)
	} else {
		p.light.set("")
	}
}

// tapePanel is the cassette player
type tapePanel struct {
	object   *panel
	light    *led
	name     *widget.Label
	detail   *widget.Label
	progress *meter
	rewind   *iconButton
	eject    *iconButton
}

func newTapePanel(u *ui) *tapePanel {
	p := &tapePanel{light: newLED(), name: newTitle(""), detail: newCaption("")}
	p.progress = newMeter()
	load := newSmallIconButton(u.tips, theme.FolderOpenIcon(), "Load a tape", u.tapeDialog)
	p.rewind = newSmallIconButton(u.tips, theme.MediaSkipPreviousIcon(), "Rewind", u.rewindTape)
	p.eject = newSmallIconButton(u.tips, iconEject, "Eject", u.ejectTape)
	p.object = newPanel(container.NewBorder(nil,
		container.NewVBox(p.detail, p.progress),
		p.light, container.NewHBox(load, p.rewind, p.eject), p.name))
	return p
}

func (p *tapePanel) update(tape izapple2.TapeInfo) {
	in := tape.Name != ""
	p.rewind.setEnabled(in)
	p.eject.setEnabled(in)
	if !in {
		setText(p.name, "No tape")
		setText(p.detail, "Tape player")
		p.progress.set(0)
		p.light.set("")
		return
	}

	setText(p.name, mediaTitle(tape.Name))
	setText(p.detail, fmt.Sprintf("Tape player, %.0f of %.0f seconds", tape.Position, tape.Duration))
	if tape.Duration > 0 {
		p.progress.set(tape.Position / tape.Duration)
	}
	if tape.Playing {
		p.light.set(theme.ColorNameSuccess)
	} else {
		p.light.set("")
	}
}

// infoGrid is a list of names and values that change
type infoGrid struct {
	object *fyne.Container
	names  []string
	values []*widget.Label
}

func newInfoGrid() *infoGrid {
	return &infoGrid{object: container.New(&infoLayout{})}
}

type infoRow struct{ name, value string }

func (g *infoGrid) update(rows []infoRow) {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.name
	}
	if !slices.Equal(names, g.names) {
		g.names = names
		g.values = nil
		g.object.RemoveAll()
		for _, name := range names {
			value := newEllipsisLabel("")
			value.SizeName = theme.SizeNameCaptionText
			value.Selectable = false
			g.values = append(g.values, value)
			g.object.Add(newCaption(name))
			g.object.Add(value)
		}
	}
	for i, row := range rows {
		setText(g.values[i], row.value)
	}
}

// infoLayout places names and values on two columns, with the lines close
type infoLayout struct{}

const (
	infoLineHeight = 21
	infoNameWidth  = 0.36
)

func (l *infoLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	names := size.Width * infoNameWidth
	for i, object := range objects {
		y := float32(i/2) * infoLineHeight
		if i%2 == 0 {
			object.Move(fyne.NewPos(0, y))
			object.Resize(fyne.NewSize(names, infoLineHeight))
		} else {
			object.Move(fyne.NewPos(names, y))
			object.Resize(fyne.NewSize(size.Width-names, infoLineHeight))
		}
	}
}

func (l *infoLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, float32((len(objects)+1)/2)*infoLineHeight+4)
}

// cardPanel is the card in a slot and what it tells about itself
type cardPanel struct {
	object *panel
	name   *widget.Label
	info   *infoGrid
}

func newCardPanel(u *ui, slot int) *cardPanel {
	p := &cardPanel{name: newTitle(""), info: newInfoGrid()}
	number := canvas.NewText(fmt.Sprint(slot), rgb(rainbow[slot%len(rainbow)]))
	number.TextStyle.Bold = true
	number.TextSize = 18
	configure := newSmallIconButton(u.tips, theme.SettingsIcon(), fmt.Sprintf("Change the card in slot %v", slot),
		func() { u.showConfigureSlot(slot) })
	p.object = newPanel(container.NewBorder(nil, p.info.object,
		container.NewCenter(number), configure, p.name))
	return p
}

func (p *cardPanel) update(card cardStatus) {
	if card.name == "" {
		p.name.Importance = widget.LowImportance
		setText(p.name, "Empty")
		p.info.update(nil)
		return
	}
	setText(p.name, card.name)
	rows := []infoRow{}
	for _, name := range slices.Sorted(maps.Keys(card.info)) {
		value := card.info[name]
		switch value {
		case "true":
			value = "yes"
		case "false":
			value = "no"
		case "":
			value = "-"
		}
		rows = append(rows, infoRow{name, mediaTitle(value)})
	}
	p.info.update(rows)
}

// machinePanel has the details of the machine
type machinePanel struct {
	u      *ui
	object *fyne.Container
	title  *widget.Label
	board  *infoGrid
	state  *infoGrid
}

func newMachinePanel(u *ui) *machinePanel {
	p := &machinePanel{u: u, title: newTitle(""), board: newInfoGrid(), state: newInfoGrid()}
	configure := widget.NewButtonWithIcon("Configure...", theme.SettingsIcon(), u.showConfigure)
	p.object = container.NewVBox(p.title,
		newPanel(p.board.object), newPanel(p.state.object), configure)
	return p
}

var boardNames = map[string]string{
	"2plus":    "Apple ][ or ][+",
	"2e":       "Apple //e",
	"2c":       "Apple IIc",
	"base64a":  "Base 64A",
	"basis108": "Basis 108",
}

func (p *machinePanel) update(s *status) {
	if p.u.machine == nil {
		setText(p.title, "The machine is off")
		p.board.update(nil)
		p.state.update(nil)
		return
	}

	settings := p.u.machine.settings
	setText(p.title, settings["name"])
	ram := "none"
	if settings["ramworks"] != "none" && settings["ramworks"] != "" {
		ram = settings["ramworks"] + " KB, RAMWorks"
	}
	clock := settings["nsc"]
	if clock == "main" {
		clock = "on the main ROM"
	}
	p.board.update([]infoRow{
		{"Board", boardNames[settings["board"]]},
		{"Processor", strings.ToUpper(settings["cpu"])},
		{"ROM", mediaTitle(settings["rom"])},
		{"Characters", mediaTitle(settings["charrom"])},
		{"Extra RAM", ram},
		{"No Slot Clock", clock},
		{"RGB card", yesNo(settings["rgb"] == "true")},
		{"RomX", yesNo(settings["romx"] == "true")},
		{"Mods", orNone(settings["mods"])},
		{"Saves", saveDirName(settings["savedir"])},
	})
	if s == nil {
		return
	}

	speed := fmt.Sprintf("%.3f MHz", s.clockMHz)
	if s.fullSpeed {
		speed = "as fast as possible"
	}
	bank := "-"
	if s.auxBanks > 0 {
		bank = fmt.Sprintf("%v of %v", s.auxBank+1, s.auxBanks)
	}
	p.state.update([]infoRow{
		{"Speed set", speed},
		{"Real speed", fmt.Sprintf("%.3f MHz", s.freqMHz)},
		{"Fast mode", yesNo(s.fastMode)},
		{"Cycles", fmt.Sprint(s.cpu.Cycles)},
		{"Video", s.videoMode},
		{"Characters", fmt.Sprintf("page %v of %v", s.cgPage+1, s.cgPages)},
		{"Extra RAM bank", bank},
		{"Interrupt", yesNo(s.cpu.IRQ)},
	})
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func orNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func saveDirName(value string) string {
	if value == "" || value == "none" {
		return "on the disk images"
	}
	return value
}

// inputPanel shows the paddles and the buttons as the machine reads them
type inputPanel struct {
	u       *ui
	object  *fyne.Container
	source  *widget.Select
	pads    *widget.Label
	paddles [4]*meter
	values  [4]*widget.Label
	buttons [3]*led
	mouse   *infoGrid
}

func newInputPanel(u *ui) *inputPanel {
	p := &inputPanel{u: u, pads: widget.NewLabel(""), mouse: newInfoGrid()}
	p.pads.Wrapping = fyne.TextWrapWord
	p.pads.SizeName = theme.SizeNameCaptionText

	names := []string{}
	for _, option := range joystickSourceNames {
		names = append(names, option.name)
	}
	p.source = widget.NewSelect(names, nil)
	p.source.OnChanged = func(string) {
		if source := joystickSourceNames[p.source.SelectedIndex()].source; source != u.joysticks.source {
			u.setJoystick(source)
			u.focusScreen()
		}
	}

	paddles := container.NewVBox()
	for i := range p.paddles {
		p.paddles[i] = newMeter()
		p.values[i] = newCaption("")
		paddles.Add(p.values[i])
		paddles.Add(p.paddles[i])
	}
	buttons := container.NewVBox()
	for i, name := range []string{"Button 0, open apple", "Button 1, closed apple", "Button 2"} {
		p.buttons[i] = newLED()
		buttons.Add(container.NewBorder(nil, nil, p.buttons[i], nil, newCaption(name)))
	}

	p.object = container.NewVBox(newTitle("Joystick"), p.source, p.pads,
		newPanel(paddles), newPanel(buttons), newTitle("Mouse"), newPanel(p.mouse.object))
	return p
}

func (p *inputPanel) update() {
	j := p.u.joysticks
	for _, option := range joystickSourceNames {
		if option.source == j.source && p.source.Selected != option.name {
			p.source.SetSelected(option.name)
		}
	}

	description := "No gamepads connected"
	if len(j.names) > 0 {
		description = strings.Join(j.names, "\n")
	}
	if j.usingMouse {
		description += "\nThe mouse moves the joystick"
	}
	if p.pads.Text != description {
		p.pads.SetText(description)
		p.object.Refresh() // It can have more lines now
	}

	for i := range p.paddles {
		value, plugged := j.ReadPaddle(i)
		text := fmt.Sprintf("Paddle %v: %v", i, value)
		if !plugged {
			text = fmt.Sprintf("Paddle %v: unplugged", i)
			value = 0
		}
		setText(p.values[i], text)
		p.paddles[i].set(float64(value) / 255)
	}
	for i := range p.buttons {
		if j.ReadButton(i) {
			p.buttons[i].set(theme.ColorNamePrimary)
		} else {
			p.buttons[i].set("")
		}
	}

	x, y, pressed := p.u.mouse.ReadMouse()
	p.mouse.update([]infoRow{
		{"Position", fmt.Sprintf("%v, %v", x, y)},
		{"Button", yesNo(pressed)},
		{"Mouse card", yesNo(p.u.machine != nil && p.u.machine.a.UsesMouse())},
	})
}
