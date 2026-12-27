package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
)

// preferences are the choices of the user kept from one run to the next
type preferences struct {
	store fyne.Preferences
}

const maxRecents = 12

func (p *preferences) appearance() appearance {
	return appearance(p.store.StringWithFallback("appearance", string(appearanceDark)))
}
func (p *preferences) setAppearance(a appearance) { p.store.SetString("appearance", string(a)) }

func (p *preferences) volume() float64          { return p.store.FloatWithFallback("volume", 0.7) }
func (p *preferences) setVolume(volume float64) { p.store.SetFloat("volume", volume) }

func (p *preferences) muted() bool         { return p.store.Bool("muted") }
func (p *preferences) setMuted(muted bool) { p.store.SetBool("muted", muted) }

func (p *preferences) joystick() joystickSource {
	return joystickSource(p.store.StringWithFallback("joystick", string(joystickAuto)))
}
func (p *preferences) setJoystick(source joystickSource) {
	p.store.SetString("joystick", string(source))
}

func (p *preferences) smooth() bool         { return p.store.BoolWithFallback("smooth", true) }
func (p *preferences) setSmooth(value bool) { p.store.SetBool("smooth", value) }

func (p *preferences) crt() bool         { return p.store.Bool("crt") }
func (p *preferences) setCRT(value bool) { p.store.SetBool("crt", value) }

func (p *preferences) stretch() bool         { return p.store.Bool("stretch") }
func (p *preferences) setStretch(value bool) { p.store.SetBool("stretch", value) }

func (p *preferences) sidebar() bool         { return p.store.BoolWithFallback("sidebar", true) }
func (p *preferences) setSidebar(value bool) { p.store.SetBool("sidebar", value) }

func (p *preferences) restoreMachine() bool         { return p.store.Bool("restoreMachine") }
func (p *preferences) setRestoreMachine(value bool) { p.store.SetBool("restoreMachine", value) }

func (p *preferences) folder() string          { return p.store.String("folder") }
func (p *preferences) setFolder(folder string) { p.store.SetString("folder", folder) }

// screenshotsFolder returns where to save the screen without asking
func (p *preferences) screenshotsFolder() string {
	if folder := p.store.String("screenshots"); folder != "" {
		return folder
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	if pictures := filepath.Join(home, "Pictures"); isFolder(pictures) {
		return pictures
	}
	return home
}
func (p *preferences) setScreenshotsFolder(folder string) { p.store.SetString("screenshots", folder) }

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (p *preferences) recents() []string { return p.store.StringList("recents") }

func (p *preferences) addRecent(name string) {
	recents := slices.DeleteFunc(p.recents(), func(other string) bool { return other == name })
	recents = append([]string{name}, recents...)
	p.store.SetStringList("recents", recents[:min(len(recents), maxRecents)])
}

func (p *preferences) removeRecent(name string) {
	p.store.SetStringList("recents", slices.DeleteFunc(p.recents(), func(other string) bool { return other == name }))
}

func (p *preferences) clearRecents() { p.store.SetStringList("recents", nil) }

// lastMachine returns the settings of the last machine used, or nil
func (p *preferences) lastMachine() map[string]string {
	var settings map[string]string
	if json.Unmarshal([]byte(p.store.String("lastMachine")), &settings) != nil {
		return nil
	}
	return settings
}

func (u *ui) saveLastMachine() {
	if u.machine == nil {
		return
	}
	if data, err := json.Marshal(izapple2.WithAbsolutePaths(u.machine.settings)); err == nil {
		u.prefs.store.SetString("lastMachine", string(data))
	}
}

// showPreferences lets the user change what is not about the machine
func (u *ui) showPreferences() {
	appearances := []struct {
		value appearance
		name  string
	}{{appearanceDark, "Dark"}, {appearanceLight, "Light"}, {appearanceSystem, "As the system"}}
	looks := widget.NewSelect(nil, nil)
	for _, a := range appearances {
		looks.Options = append(looks.Options, a.name)
		if a.value == u.prefs.appearance() {
			looks.Selected = a.name
		}
	}
	looks.OnChanged = func(string) {
		value := appearances[looks.SelectedIndex()].value
		u.prefs.setAppearance(value)
		u.app.Settings().SetTheme(newAppTheme(value))
	}

	restore := widget.NewCheck("Start with the last machine used", u.prefs.setRestoreMachine)
	restore.Checked = u.prefs.restoreMachine()

	folder := widget.NewEntry()
	folder.Text = u.prefs.screenshotsFolder()
	folder.OnChanged = u.prefs.setScreenshotsFolder
	browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
		u.chooseFolder(u.win, folder.SetText)
	})

	recents := widget.NewButton("Forget the recent disks", func() {
		u.prefs.clearRecents()
		u.refreshMenus()
	})

	form := widget.NewForm(
		widget.NewFormItem("Appearance", looks),
		widget.NewFormItem("Screenshots", container.NewBorder(nil, nil, nil, browse, folder)),
		widget.NewFormItem("Startup", restore),
		widget.NewFormItem("Privacy", container.NewHBox(recents)),
	)
	form.Items[2].HintText = "Unless there is something on the command line"

	d := dialog.NewCustom("Preferences", "Close", form, u.win)
	d.Resize(fyne.NewSize(540, 320))
	u.showDialog(d)
}
