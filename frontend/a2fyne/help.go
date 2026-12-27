package main

import (
	"net/url"
	"runtime"
	"runtime/debug"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

const helpText = `
## Keys of the Apple II

All the keys go to the machine, also **Tab**, **Escape** and the letters with **Ctrl**.

- **Left Alt**: the open apple key, and the first button of the joystick
- **Right Alt**: the closed apple key, and the second button
- **F3**: Delete on the Base 64A

## Keys of the emulator

- **Ctrl-F2**: Reset
- **Pause**: pause and resume
- **F1**: this help
- **F4**: trace the processor on the console
- **F5**: full speed and back
- **F6**: next monitor
- **F7**: video pages
- **F8**: side panel
- **F9**: debugger
- **F10**: next character set
- **Ctrl-F10**: characters of the ROM
- **F11**: full screen
- **F12**: save the screen
- **Ctrl-Shift-C**: copy the text of the screen
- **Ctrl-Shift-V**, **Shift-Insert**: paste as keystrokes
- **Ctrl-Shift-O**: boot a disk
- **Ctrl-Shift-N**: choose a machine
- **Ctrl-Shift-E**: configure the machine
- **Ctrl-Shift-R**: turn the machine off and on
- **Ctrl-Shift-S**: save the screen as...
- **Ctrl-Shift-Q**: quit

## Disks

Drop a file on the window to boot it or to choose a drive for it, or drop it on a
drive of the side panel. Hard disks and 3.5" disks need to restart the machine.
Drop a .cfg file to start that machine.

The software writes on the images of the disks. To keep them as they are, set a
save folder in *Machine, Configure*.

## Joystick

The gamepads are used when there is one. If not, the mouse over the screen is the
joystick, unless the machine has a mouse card. It can be changed in *Machine,
Joystick*.

## Tapes

Load a WAV recording and type LOAD. The tape plays when the machine reads it.
`

func (u *ui) showHelp() {
	text := widget.NewRichTextFromMarkdown(helpText)
	text.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom("Help", "Close", container.NewVScroll(text), u.win)
	d.Resize(fyne.NewSize(620, u.largeDialog().Height))
	u.showDialog(d)
}

func (u *ui) showAbout() {
	logo := canvas.NewImageFromResource(iconApp)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSquareSize(64))
	name := widget.NewLabelWithStyle(appName, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	name.SizeName = "headingText"
	center := func(text string) *widget.Label {
		return widget.NewLabelWithStyle(text, fyne.TextAlignCenter, fyne.TextStyle{})
	}

	link := widget.NewHyperlink(appURL, nil)
	link.SetURLFromString(appURL)
	d := dialog.NewCustom("About", "Close", container.NewVBox(
		logo, name, newRainbow(4),
		center("Apple ][+, //e and clones emulator"),
		center("Version "+buildVersion()+", "+runtime.GOOS+" "+runtime.GOARCH),
		container.NewCenter(link),
	), u.win)
	d.Resize(fyne.NewSize(420, 320))
	u.showDialog(d)
}

// buildVersion returns the version of the module or the commit it was built from
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	if version := info.Main.Version; version != "" && version != "(devel)" {
		return version
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value[:min(len(setting.Value), 8)]
		}
	}
	return "development"
}

func (u *ui) openURL(address string) {
	if parsed, err := url.Parse(address); err == nil {
		u.app.OpenURL(parsed)
	}
}
