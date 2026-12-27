package main

import (
	"fmt"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
)

/*
The menus have all the commands, and are also the table of the shortcuts.

The letters with control belong to the machine, so the shortcuts are function
keys, the same as in the other frontends, or need shift as well.
*/

const ctrlShift = fyne.KeyModifierControl | fyne.KeyModifierShift

func key(name fyne.KeyName, modifier fyne.KeyModifier) fyne.Shortcut {
	return &desktop.CustomShortcut{KeyName: name, Modifier: modifier}
}

// item creates an element of a menu. Without a shortcut pass nil.
func item(label string, shortcut fyne.Shortcut, action func()) *fyne.MenuItem {
	i := fyne.NewMenuItem(label, action)
	i.Shortcut = shortcut
	return i
}

func submenu(label string, items ...*fyne.MenuItem) *fyne.MenuItem {
	i := fyne.NewMenuItem(label, nil)
	i.ChildMenu = fyne.NewMenu("", items...)
	return i
}

func checked(i *fyne.MenuItem, value bool) *fyne.MenuItem {
	i.Checked = value
	return i
}

func enabled(i *fyne.MenuItem, value bool) *fyne.MenuItem {
	i.Disabled = !value
	return i
}

func withIcon(i *fyne.MenuItem, icon fyne.Resource) *fyne.MenuItem {
	i.Icon = icon
	return i
}

// menuState has what changes the menus while the machine runs
func menuState(s *status) string {
	state := fmt.Sprint(s.paused, s.fullSpeed, s.clockMHz, s.forceCaps, s.cgPage, s.cgPages,
		s.tape.Name, s.cpu.TraceEnabled)
	for _, drive := range s.drives {
		state += "|" + drive.Media
	}
	return state
}

// refreshMenus builds the menus for the state of now
func (u *ui) refreshMenus() {
	u.menus = []*fyne.Menu{
		u.fileMenu(), u.editMenu(), u.machineMenu(), u.viewMenu(), u.toolsMenu(), u.helpMenu(),
	}
	if hasNativeMenu {
		u.win.SetMainMenu(fyne.NewMainMenu(u.menus...))
	} else {
		u.menuBar.setMenus(u.menus)
	}
}

func (u *ui) fileMenu() *fyne.Menu {
	menu := fyne.NewMenu("File",
		withIcon(item("Boot a disk...", key(fyne.KeyO, ctrlShift), u.bootDialog), theme.FolderOpenIcon()),
		item("Open from the network...", nil, u.urlDialog),
	)
	menu.Items = append(menu.Items, u.mediaMenu(u.openMedia)...)
	menu.Items = append(menu.Items, fyne.NewMenuItemSeparator())

	if u.status != nil {
		for i, drive := range u.status.drives {
			menu.Items = append(menu.Items, u.driveMenu(i, drive))
		}
	}
	tapeIn := u.status != nil && u.status.tape.Name != ""
	menu.Items = append(menu.Items,
		withIcon(submenu("Tape player",
			enabled(item("Load a tape...", nil, u.tapeDialog), u.machine != nil),
			enabled(item("Rewind", nil, u.rewindTape), tapeIn),
			enabled(item("Eject", nil, u.ejectTape), tapeIn),
		), iconTape),
		fyne.NewMenuItemSeparator(),
		withIcon(enabled(item("Save the screen", key(fyne.KeyF12, 0), u.quickScreenshot), u.machine != nil), iconCamera),
		enabled(item("Save the screen as...", key(fyne.KeyS, ctrlShift), func() {
			u.chooseNewFile(u.win, "Save the screen", "izapple2.png", u.saveScreenshot)
		}), u.machine != nil),
		fyne.NewMenuItemSeparator(),
		withIcon(item("Preferences...", nil, u.showPreferences), theme.SettingsIcon()),
	)

	quit := item("Quit", key(fyne.KeyQ, ctrlShift), u.quit)
	quit.IsQuit = true
	menu.Items = append(menu.Items, fyne.NewMenuItemSeparator(), quit)
	return menu
}

// driveMenu returns the commands for a drive
func (u *ui) driveMenu(i int, drive driveInfo) *fyne.MenuItem {
	media := "empty"
	if drive.Media != "" {
		media = shorten(mediaTitle(drive.Media), 32)
	}
	menu := submenu(fmt.Sprintf("Slot %v, drive %v: %s", drive.Slot, drive.Drive, media),
		item("Insert a diskette...", nil, func() { u.insertDialog(i) }))
	menu.ChildMenu.Items = append(menu.ChildMenu.Items, u.mediaMenu(func(path string) { u.insert(i, path) })...)
	menu.ChildMenu.Items = append(menu.ChildMenu.Items,
		fyne.NewMenuItemSeparator(),
		enabled(item("Eject", nil, func() { u.eject(i) }), drive.Media != ""))
	return withIcon(menu, iconFloppy)
}

func (u *ui) editMenu() *fyne.Menu {
	on := u.machine != nil
	return fyne.NewMenu("Edit",
		enabled(withIcon(item("Copy the text of the screen", key(fyne.KeyC, ctrlShift), u.copyText), theme.ContentCopyIcon()), on),
		enabled(withIcon(item("Paste as keystrokes", key(fyne.KeyV, ctrlShift), u.pasteText), theme.ContentPasteIcon()), on),
		enabled(item("Type a text file...", nil, u.typeFile), on),
		enabled(item("Stop typing", nil, func() {
			if u.machine != nil {
				u.machine.keyboard.cancelPaste()
			}
		}), on),
	)
}

// speeds are the ones offered on the menus, as written in the configuration
var speeds = []struct{ value, name string }{
	{"ntsc", "1.02 MHz, the original"},
	{"pal", "1.02 MHz, European"},
	{"2", "2 MHz"},
	{"4", "4 MHz"},
	{"8", "8 MHz"},
	{"16", "16 MHz"},
	{"full", "As fast as possible"},
}

func (u *ui) machineMenu() *fyne.Menu {
	on := u.machine != nil
	s := u.status
	if s == nil {
		s = &status{}
	}

	power := item("Power on", key(fyne.KeyR, ctrlShift), u.powerCycle)
	if on {
		power = item("Turn off and on", key(fyne.KeyR, ctrlShift), u.powerCycle)
	}
	pause := item("Pause", nil, u.togglePause)
	if s.paused {
		pause = item("Resume", nil, u.togglePause)
	}

	speed := submenu("Speed")
	for _, option := range speeds {
		current := on && u.machine.settings["speed"] == option.value
		speed.ChildMenu.Items = append(speed.ChildMenu.Items,
			checked(item(option.name, nil, func() { u.setSpeed(option.value) }), current))
	}
	speed.ChildMenu.Items = append(speed.ChildMenu.Items,
		item("Other...", nil, u.speedDialog), fyne.NewMenuItemSeparator(),
		checked(item("Full speed", key(fyne.KeyF5, 0), u.toggleFullSpeed), s.fullSpeed))

	joystick := submenu("Joystick")
	for _, option := range joystickSourceNames {
		joystick.ChildMenu.Items = append(joystick.ChildMenu.Items,
			checked(item(option.name, nil, func() { u.setJoystick(option.source) }), u.joysticks.source == option.source))
	}

	menu := fyne.NewMenu("Machine",
		withIcon(item("Choose a machine...", key(fyne.KeyN, ctrlShift), u.showGallery), theme.ComputerIcon()),
		withIcon(item("Configure...", key(fyne.KeyE, ctrlShift), u.showConfigure), iconChip),
		item("Open a configuration...", nil, func() {
			u.chooseFile(u.win, "Open a configuration", []string{configFilter}, u.openConfiguration)
		}),
		enabled(item("Save the configuration as...", nil, func() {
			u.saveConfiguration(u.win, u.currentSettings())
		}), on || u.lastSettings != nil),
		fyne.NewMenuItemSeparator(),
		withIcon(power, iconPower),
		enabled(item("Turn off", nil, u.powerOff), on || u.starting != nil),
		withIcon(enabled(item("Reset", key(fyne.KeyF2, fyne.KeyModifierControl), u.reset), on), iconReset),
		enabled(item("Reboot, Reset with the open apple key", nil, u.reboot), on),
		enabled(pause, on),
		fyne.NewMenuItemSeparator(),
		withIcon(enabled(speed, on), iconSpeed),
		withIcon(joystick, iconGamepad),
		checked(item("Mute", nil, u.toggleMute), u.audio.muted),
		checked(enabled(item("Force capital letters", nil, u.toggleForceCaps), on), s.forceCaps),
	)
	if on && u.machine.settings["board"] == "2c" {
		menu.Items = append(menu.Items, checked(item("80/40 switch on 80 columns",
			key(fyne.KeyF3, fyne.KeyModifierControl), u.toggleIIc80ColumnSwitch),
			u.machine.settings["iic80columnswitch"] == "true"))
	}
	return menu
}

func (u *ui) viewMenu() *fyne.Menu {
	monitor := submenu("Monitor")
	for _, option := range screenModeNames {
		monitor.ChildMenu.Items = append(monitor.ChildMenu.Items,
			checked(item(option.name, nil, func() { u.setScreenMode(option.mode) }), u.screenMode == option.mode))
	}
	monitor.ChildMenu.Items = append(monitor.ChildMenu.Items, fyne.NewMenuItemSeparator(),
		item("Next", key(fyne.KeyF6, 0), u.nextScreenMode))

	zoom := submenu("Window size")
	for _, percent := range []int{100, 150, 200, 300} {
		zoom.ChildMenu.Items = append(zoom.ChildMenu.Items,
			item(fmt.Sprintf("%v%%", percent), nil, func() { u.setZoom(float32(percent) / 100) }))
	}

	characters := submenu("Character set")
	pages := 0
	if u.status != nil {
		pages = u.status.cgPages
	}
	for page := range pages {
		characters.ChildMenu.Items = append(characters.ChildMenu.Items,
			checked(item(fmt.Sprintf("Page %v", page+1), nil, func() {
				u.withMachine(func(a *izapple2.Apple2) { a.SetCgPage(page) })
			}), u.status.cgPage == page))
	}
	characters.ChildMenu.Items = append(characters.ChildMenu.Items, fyne.NewMenuItemSeparator(),
		enabled(item("Next", key(fyne.KeyF10, 0), func() {
			u.withMachine(func(a *izapple2.Apple2) {
				page, _ := a.GetCgPageInfo()
				a.SetCgPage(page + 1)
			})
		}), pages > 1))

	return fyne.NewMenu("View",
		withIcon(monitor, iconTV),
		checked(item("CRT effect", nil, func() {
			u.prefs.setCRT(!u.prefs.crt())
			u.screen.setCRT(u.prefs.crt())
			u.refreshMenus()
		}), u.prefs.crt()),
		checked(item("Smooth the picture", nil, func() {
			u.prefs.setSmooth(!u.prefs.smooth())
			u.screen.setSmooth(u.prefs.smooth())
			u.refreshMenus()
		}), u.prefs.smooth()),
		checked(item("Fill the window", nil, func() {
			u.prefs.setStretch(!u.prefs.stretch())
			u.screen.setStretch(u.prefs.stretch())
			u.refreshMenus()
		}), u.prefs.stretch()),
		withIcon(characters, iconFont),
		fyne.NewMenuItemSeparator(),
		zoom,
		checked(item("Side panel", key(fyne.KeyF8, 0), u.toggleSidebar), u.sidebarShown),
		checked(withIcon(item("Full screen", key(fyne.KeyF11, 0), u.toggleFullScreen), theme.ViewFullScreenIcon()),
			u.win.FullScreen()),
	)
}

func (u *ui) toolsMenu() *fyne.Menu {
	on := u.machine != nil
	tracers := submenu("Tracers")
	for _, tracer := range izapple2.GetAvailableTracers() {
		tracers.ChildMenu.Items = append(tracers.ChildMenu.Items,
			checked(item(tracer.Description, nil, func() { u.toggleTracer(tracer.Name) }),
				slices.Contains(u.tracers, tracer.Name)))
	}

	return fyne.NewMenu("Tools",
		withIcon(item("Debugger", key(fyne.KeyF9, 0), u.showDebugger), iconBug),
		withIcon(item("Console", nil, u.showConsole), iconConsole),
		item("Video pages", key(fyne.KeyF7, 0), u.showPages),
		item("Characters of the ROM", key(fyne.KeyF10, fyne.KeyModifierControl), u.showCharacters),
		withIcon(enabled(item("Printer output", nil, u.showPrinter), on), theme.DocumentPrintIcon()),
		fyne.NewMenuItemSeparator(),
		enabled(tracers, on),
		checked(enabled(item("Trace the processor", key(fyne.KeyF4, 0), func() { u.toggleTracer("cpu") }), on),
			slices.Contains(u.tracers, "cpu")),
		enabled(item("Dump the state on the console", nil, func() {
			if u.machine != nil {
				u.machine.command(izapple2.CommandDumpDebugInfo)
				u.showConsole()
			}
		}), on),
		enabled(item("Save the video memory as a test...", nil, u.saveScenario), on),
	)
}

func (u *ui) helpMenu() *fyne.Menu {
	return fyne.NewMenu("Help",
		withIcon(item("Keyboard and help", key(fyne.KeyF1, 0), u.showHelp), theme.HelpIcon()),
		item("Project page", nil, func() { u.openURL(appURL) }),
		fyne.NewMenuItemSeparator(),
		withIcon(item("About", nil, u.showAbout), theme.InfoIcon()),
	)
}

// showContextMenu shows the most used commands over the screen
func (u *ui) showContextMenu(position fyne.Position) {
	on := u.machine != nil
	menu := fyne.NewMenu("",
		enabled(withIcon(item("Copy the text", nil, u.copyText), theme.ContentCopyIcon()), on),
		enabled(withIcon(item("Paste", nil, u.pasteText), theme.ContentPasteIcon()), on),
		fyne.NewMenuItemSeparator(),
		enabled(withIcon(item("Reset", nil, u.reset), iconReset), on),
		enabled(item("Pause or resume", nil, u.togglePause), on),
		enabled(withIcon(item("Save the screen", nil, u.quickScreenshot), iconCamera), on),
		fyne.NewMenuItemSeparator(),
		withIcon(item("Next monitor", nil, u.nextScreenMode), iconTV),
		withIcon(item("Full screen", nil, u.toggleFullScreen), theme.ViewFullScreenIcon()),
	)
	widget.ShowPopUpMenuAtPosition(menu, u.win.Canvas(), position)
}

// runShortcut runs the command of the menus with a shortcut, if there is one
func (u *ui) runShortcut(name fyne.KeyName, modifier fyne.KeyModifier) bool {
	if name == fyne.KeyInsert {
		// The old keys for the clipboard
		switch modifier {
		case fyne.KeyModifierControl:
			name, modifier = fyne.KeyC, ctrlShift
		case fyne.KeyModifierShift:
			name, modifier = fyne.KeyV, ctrlShift
		}
	}
	i := findShortcut(u.menus, name, modifier)
	if i == nil {
		return false
	}
	if !i.Disabled {
		i.Action()
	}
	return true
}

func findShortcut(menus []*fyne.Menu, name fyne.KeyName, modifier fyne.KeyModifier) *fyne.MenuItem {
	for _, menu := range menus {
		for _, i := range menu.Items {
			if s, ok := i.Shortcut.(*desktop.CustomShortcut); ok && s.KeyName == name && s.Modifier == modifier {
				return i
			}
			if i.ChildMenu != nil {
				if found := findShortcut([]*fyne.Menu{i.ChildMenu}, name, modifier); found != nil {
					return found
				}
			}
		}
	}
	return nil
}
