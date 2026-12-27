package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// toolbar has the commands used all the time
type toolbar struct {
	u      *ui
	object *fyne.Container

	power   *iconButton
	pause   *iconButton
	reset   *iconButton
	speed   *iconButton
	sound   *iconButton
	caps    *iconButton
	sidebar *iconButton
	camera  *iconButton
	volume  *widget.Slider
}

func newToolbar(u *ui) *toolbar {
	t := &toolbar{u: u}
	button := func(icon fyne.Resource, tip string, action func()) *iconButton {
		return newIconButton(u.tips, icon, tip, action)
	}

	t.power = button(iconPower, "Turn the machine off and on", u.powerCycle)
	t.pause = button(theme.MediaPauseIcon(), "Pause", u.togglePause)
	t.reset = button(iconReset, "Reset (Ctrl-F2)", u.reset)
	t.speed = button(iconFast, "Full speed (F5)", u.toggleFullSpeed)
	t.sound = button(theme.VolumeUpIcon(), "Mute", u.toggleMute)
	t.caps = button(iconCaps, "Force capital letters", u.toggleForceCaps)
	t.sidebar = button(iconSidebar, "Side panel (F8)", u.toggleSidebar)
	t.camera = button(iconCamera, "Save the screen (F12)", u.quickScreenshot)

	t.volume = widget.NewSlider(0, 1)
	t.volume.Step = 0.05
	t.volume.Value = u.audio.volume
	t.volume.OnChanged = u.setVolume
	t.volume.OnChangeEnded = func(float64) { u.focusScreen() }

	separator := func() fyne.CanvasObject { return widget.NewSeparator() }
	t.object = container.New(&marginLayout{4, 2}, container.NewHBox(
		t.power, t.pause, t.reset, t.speed,
		separator(),
		button(theme.FolderOpenIcon(), "Boot a disk", u.bootDialog),
		button(theme.ComputerIcon(), "Choose a machine", u.showGallery),
		button(theme.SettingsIcon(), "Configure this machine", u.showConfigure),
		separator(),
		button(iconTV, "Next monitor (F6)", u.nextScreenMode),
		t.camera,
		t.caps,
		separator(),
		t.sound, container.NewGridWrap(fyne.NewSize(90, 32), t.volume),
		layout.NewSpacer(),
		button(iconBug, "Debugger (F9)", u.showDebugger),
		button(iconConsole, "Console", u.showConsole),
		button(theme.ViewFullScreenIcon(), "Full screen (F11)", u.toggleFullScreen),
		t.sidebar,
	))
	return t
}

// update follows the state of the machine, nil when it is off
func (t *toolbar) update(s *status) {
	on := s != nil
	for _, button := range []*iconButton{t.pause, t.reset, t.speed, t.caps, t.camera} {
		button.setEnabled(on)
	}
	t.sidebar.set(iconSidebar, "Side panel (F8)", t.u.sidebarShown)
	if t.u.audio.muted {
		t.sound.set(theme.VolumeMuteIcon(), "Unmute", false)
	} else {
		t.sound.set(theme.VolumeUpIcon(), "Mute", false)
	}
	if !on {
		t.power.set(iconPower, "Power on", false)
		return
	}

	t.power.set(iconPower, "Turn the machine off and on", true)
	if s.paused {
		t.pause.set(theme.MediaPlayIcon(), "Resume (Pause)", true)
	} else {
		t.pause.set(theme.MediaPauseIcon(), "Pause (Pause)", false)
	}
	t.speed.set(iconFast, "Full speed (F5)", s.fullSpeed)
	t.caps.set(iconCaps, "Force capital letters", s.forceCaps)
}

// statusBar has the state of the machine at a glance
type statusBar struct {
	object  *fyne.Container
	light   *led
	message *widget.Label
	mode    *widget.Label
	speed   *widget.Label
	extra   *widget.Label
	drives  *fyne.Container
	lights  []*driveLight
	changed bool
}

type driveLight struct {
	light *led
	label *widget.Label
}

func newStatusBar() *statusBar {
	b := &statusBar{light: newLED(), drives: container.NewHBox()}
	b.message = newEllipsisLabel("")
	label := func() *widget.Label {
		l := widget.NewLabel("")
		l.SizeName = theme.SizeNameCaptionText
		return l
	}
	b.message.SizeName = theme.SizeNameCaptionText
	b.mode, b.speed, b.extra = label(), label(), label()
	b.object = container.New(&marginLayout{8, 0}, container.NewBorder(nil, nil, b.light,
		container.NewHBox(b.extra, b.drives, widget.NewSeparator(), b.mode, widget.NewSeparator(), b.speed),
		b.message))
	return b
}

func (b *statusBar) setText(label *widget.Label, text string) {
	if setText(label, text) {
		b.changed = true
	}
}

func (b *statusBar) update(s *status, u *ui) {
	setText(b.message, u.messageText(s))
	defer func() {
		if b.changed {
			b.changed = false
			b.object.Refresh() // The texts need another width
		}
	}()
	if s == nil {
		b.light.set("")
		b.setText(b.mode, "")
		b.setText(b.speed, "Off")
		b.setText(b.extra, "")
		b.updateDrives(nil)
		return
	}

	switch {
	case s.paused:
		b.light.set(theme.ColorNameWarning)
		b.setText(b.speed, "Paused")
	default:
		b.light.set(theme.ColorNameSuccess)
		speed := fmt.Sprintf("%.2f MHz", s.freqMHz)
		if s.fastMode {
			speed += " (fast disk)"
		}
		b.setText(b.speed, speed)
	}
	b.setText(b.mode, s.videoMode)

	extra := ""
	if s.cpu.TraceEnabled {
		extra = "CPU TRACE  "
	}
	if s.forceCaps {
		extra += "CAPS"
	}
	b.setText(b.extra, extra)
	b.updateDrives(s.drives)
}

func (b *statusBar) updateDrives(drives []driveInfo) {
	if len(b.lights) != len(drives) {
		b.lights = nil
		b.drives.RemoveAll()
		for range drives {
			d := &driveLight{newLED(), widget.NewLabel("")}
			d.label.SizeName = theme.SizeNameCaptionText
			b.lights = append(b.lights, d)
			b.drives.Add(container.NewHBox(d.light, d.label))
		}
	}
	for i, drive := range drives {
		if drive.Spinning {
			b.lights[i].light.set(theme.ColorNameError)
		} else {
			b.lights[i].light.set("")
		}
		b.setText(b.lights[i].label, drive.Label)
	}
}
