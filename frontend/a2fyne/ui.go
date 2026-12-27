package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/ivanizag/izapple2"
	"github.com/ivanizag/izapple2/frontend/shared"
	"github.com/ivanizag/izapple2/screen"
)

type driveInfo = izapple2.DriveInfo

const (
	framePeriod     = time.Second / 30
	messageDuration = 5 * time.Second
)

// ui is the main window and all there is around the machine. Everything here is
// used from the main thread of the toolkit unless stated otherwise.
type ui struct {
	app   fyne.App
	win   fyne.Window
	prefs *preferences

	machine      *machine          // nil while it is off
	lastSettings map[string]string // Of the machine turned off
	status       *status           // The last one received, nil until there is one
	starting     *starting         // The machine being built, nil if there is none
	tracers      []string          // The ones enabled

	audio     *audioOutput
	joysticks *joysticks
	mouse     *shared.Mouse
	console   *console

	tips       *tooltips
	menuBar    *menuBar
	menus      []*fyne.Menu
	toolbar    *toolbar
	screen     *screenView
	sidebar    *sidebar
	statusBar  *statusBar
	split      *container.Split
	dialogs    []dialog.Dialog // The ones open on the main window, the last is on top
	center     *fyne.Container // The screen, alone or with the side panel
	chromeTop  *fyne.Container
	debugger   *debuggerWindow
	pages      *imageWindow
	characters *imageWindow

	screenMode   int
	sidebarShown bool
	message      string
	messageUntil time.Time

	// What the goroutine that renders needs to know
	rendered     atomic.Pointer[machine]
	renderedMode atomic.Int32
}

func newUI(a fyne.App) *ui {
	u := &ui{app: a, prefs: &preferences{a.Preferences()}}
	a.Settings().SetTheme(newAppTheme(u.prefs.appearance()))
	a.SetIcon(iconApp)

	u.win = a.NewWindow(appName)
	u.win.SetMaster()
	u.win.SetPadded(false)

	u.audio = &audioOutput{volume: u.prefs.volume(), muted: u.prefs.muted()}
	u.joysticks = newJoysticks(u.prefs.joystick())
	u.mouse = shared.NewMouse()
	u.console = newConsole()

	u.tips = newTooltips()
	u.menuBar = newMenuBar(u.win.Canvas, u.focusScreen)
	u.screen = newScreenView(u)
	u.screen.setSmooth(u.prefs.smooth())
	u.screen.setCRT(u.prefs.crt())
	u.screen.setStretch(u.prefs.stretch())
	u.sidebar = newSidebar(u)
	u.sidebarShown = u.prefs.sidebar()
	u.toolbar = newToolbar(u)
	u.statusBar = newStatusBar()

	u.split = container.NewHSplit(u.screen, u.sidebar.object)
	u.split.SetOffset(0.72)
	u.center = container.NewStack()
	u.chromeTop = container.NewVBox()
	if !hasNativeMenu {
		u.chromeTop.Add(container.New(&marginLayout{4, 2}, u.menuBar.box))
	}
	u.chromeTop.Add(u.toolbar.object)
	u.chromeTop.Add(newRainbow(2))

	u.refreshMenus()
	u.applyLayout()
	u.win.SetContent(container.NewStack(
		container.NewBorder(u.chromeTop, u.statusBar.object, nil, nil, u.center),
		u.tips.layer,
	))
	u.win.Resize(fyne.NewSize(1180, 720))
	u.screen.setMachineOff(true)
	u.toolbar.update(nil)
	u.statusBar.update(nil, u)

	u.win.SetOnDropped(u.dropped)
	u.win.SetCloseIntercept(u.quit)
	u.connectCanvas()
	return u
}

// connectCanvas sends to the screen the keys pressed when nothing has the focus
func (u *ui) connectCanvas() {
	u.win.Canvas().SetOnTypedKey(func(event *fyne.KeyEvent) {
		if event.Name == fyne.KeyEscape && len(u.dialogs) > 0 {
			u.dialogs[len(u.dialogs)-1].Hide()
			return
		}
		if u.win.Canvas().Overlays().Top() == nil {
			u.focusScreen()
			u.screen.TypedKey(event)
		}
	})
	u.win.Canvas().SetOnTypedRune(func(char rune) {
		if u.win.Canvas().Overlays().Top() == nil {
			u.focusScreen()
			u.screen.TypedRune(char)
		}
	})
}

// run shows the window with a machine, and returns when it is closed
func (u *ui) run(settings map[string]string, err error) {
	u.console.capture()
	defer u.console.release()

	u.app.Lifecycle().SetOnStarted(func() {
		u.screen.pauseKey = glfw.GetKeyScancode(glfw.KeyPause)
		go u.joysticks.poll()
		go u.pollStatus()
		go u.renderFrames()
		u.audio.open()

		if err != nil {
			u.showError("The machine can't be started", err)
			return
		}
		start := u.start
		if len(os.Args) == 1 && u.prefs.restoreMachine() {
			if last := u.prefs.lastMachine(); last != nil {
				settings, start = last, u.startLast
			}
		}
		start(settings)
	})
	u.quitOnSignals()

	u.win.CenterOnScreen()
	u.win.ShowAndRun()
}

func (u *ui) quitOnSignals() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		fyne.Do(u.quit)
	}()
}

// quit ends the application once the machine has stopped, so that nothing is
// left half written on the disks
func (u *ui) quit() {
	m := u.machine
	u.setMachine(nil)
	u.audio.detach()
	u.joysticks.closed = true
	go func() {
		if m != nil {
			m.stop()
		}
		fyne.Do(u.app.Quit)
	}()
}

// focusScreen gives the keyboard to the machine
func (u *ui) focusScreen() {
	if u.win.Canvas().Overlays().Top() == nil {
		u.win.Canvas().Focus(u.screen)
	}
}

// setMachine changes the machine that is shown
func (u *ui) setMachine(m *machine) {
	u.machine = m
	u.status = nil
	u.rendered.Store(m)
}

// updateStatus shows the state of the machine everywhere
func (u *ui) updateStatus(s *status) {
	previous := u.status
	u.status = s
	if s.breakPoint && (previous == nil || !previous.breakPoint) {
		u.showMessage(fmt.Sprintf("Stopped at the cycle %v", s.cpu.Cycles))
	}

	u.screen.setPaused(s.paused)
	u.toolbar.update(s)
	u.statusBar.update(s, u)
	u.sidebar.update(s)
	if u.debugger != nil {
		u.debugger.update()
	}
	if previous == nil || menuState(previous) != menuState(s) {
		u.refreshMenus()
	}

	// The buttons and the panels lose the focus when they are clicked
	if u.win.Canvas().Focused() == nil {
		u.focusScreen()
	}
}

// renderFrames draws the screen of the machine out of the main thread, that
// only has to put the image on the window
func (u *ui) renderFrames() {
	var previous *image.RGBA
	var pending atomic.Bool
	const pausedFrames = 5 // The screen can still change, with another monitor
	frame := 0
	for range time.Tick(framePeriod) {
		frame++
		if pending.Swap(true) {
			continue // The window is late, skip this one
		}

		m, mode := u.rendered.Load(), int(u.renderedMode.Load())
		if m == nil || m.dead.Load() {
			previous = nil
			pending.Store(false)
			continue
		}
		if previous != nil && m.a.IsPaused() && frame%pausedFrames != 0 {
			pending.Store(false)
			continue
		}

		img := snapshot(m.a, mode)
		if img == nil || previous != nil && previous.Rect == img.Rect && bytes.Equal(previous.Pix, img.Pix) {
			pending.Store(false)
			continue
		}
		previous = img
		fyne.Do(func() {
			pending.Store(false)
			if u.machine == m {
				u.screen.setImage(img)
			}
		})
	}
}

// snapshot renders the screen while the machine runs. The video mode can change
// in the middle, the frame is skipped if that is a problem.
func snapshot(a *izapple2.Apple2, mode int) (img *image.RGBA) {
	defer func() {
		if recover() != nil {
			img = nil
		}
	}()
	return screen.Snapshot(a.GetVideoSource(), mode)
}

// Messages

// showMessage shows a text for a while on the status bar
func (u *ui) showMessage(text string) {
	u.message = text
	u.messageUntil = time.Now().Add(messageDuration)
	if u.statusBar != nil {
		u.statusBar.update(u.status, u)
	}
}

func (u *ui) messageText(s *status) string {
	if time.Now().Before(u.messageUntil) {
		return u.message
	}
	if u.starting != nil {
		return "Starting " + u.starting.name + "..."
	}
	if u.machine == nil {
		return "The machine is off"
	}
	if pending := u.machine.keyboard.pendingPaste(); pending > 0 {
		return fmt.Sprintf("Typing the text pasted, %v characters left", pending)
	}
	if s != nil && s.tape.Playing {
		return fmt.Sprintf("Playing the tape, %.0f of %.0f seconds", s.tape.Position, s.tape.Duration)
	}
	return u.machine.settings["name"]
}

func (u *ui) showError(title string, err error) {
	fmt.Printf("%s: %v\n", title, err)
	u.showMessage(title)
	u.showDialog(dialog.NewError(errors.New(title+".\n\n"+err.Error()), u.win))
}

func (u *ui) showConfirm(title string, text string, confirm string, action func()) {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(title, confirm, "Close", label, func(ok bool) {
		if ok {
			action()
		}
	}, u.win)
	d.Resize(fyne.NewSize(480, 240))
	u.showDialog(d)
}

// showDialog shows a dialog, giving the keyboard back to the machine after it
func (u *ui) showDialog(d dialog.Dialog) {
	u.trackDialog(d)
	d.Show()
}

// trackDialog makes a dialog of the main window close with Escape
func (u *ui) trackDialog(d dialog.Dialog) {
	u.dialogs = append(u.dialogs, d)
	d.SetOnClosed(func() {
		u.dialogs = slices.DeleteFunc(u.dialogs, func(other dialog.Dialog) bool { return other == d })
		u.focusScreen()
	})
}

// Commands on the machine

// withMachine calls a function on the goroutine of the emulation, if there is a
// machine
func (u *ui) withMachine(f func(a *izapple2.Apple2)) {
	if m := u.machine; m != nil {
		m.do(func() { f(m.a) })
	}
}

func (u *ui) togglePause() {
	if u.machine != nil {
		u.machine.command(izapple2.CommandPauseUnpause)
	}
}

func (u *ui) reset() {
	if u.machine != nil {
		u.machine.keyboard.cancelPaste()
		u.machine.command(izapple2.CommandReset)
		u.showMessage("Reset")
	}
}

// reboot is a reset with the open apple key pressed, that forgets the program
// in memory. The machines without the key are turned off and on.
func (u *ui) reboot() {
	if u.machine == nil {
		return
	}
	if board := u.machine.settings["board"]; board != "2e" && board != "2c" {
		u.powerCycle()
		return
	}
	u.machine.command(izapple2.CommandStart) // Paused it would not see the key
	u.joysticks.update(func(p *shared.Paddles) { p.SetOpenApple(true) })
	u.reset()
	time.AfterFunc(500*time.Millisecond, func() {
		u.joysticks.update(func(p *shared.Paddles) { p.SetOpenApple(false) })
	})
}

// toggleIIc80ColumnSwitch moves the switch of the Apple IIc, that the programs
// read when they start
func (u *ui) toggleIIc80ColumnSwitch() {
	if u.machine == nil {
		return
	}
	up := u.machine.settings["iic80columnswitch"] != "true"
	u.machine.settings["iic80columnswitch"] = fmt.Sprint(up)
	u.withMachine(func(a *izapple2.Apple2) { a.SetIIc80ColumnSwitch(up) })
	u.saveLastMachine()
	u.refreshMenus()
	if up {
		u.showMessage("80/40 switch up, on 80 columns")
	} else {
		u.showMessage("80/40 switch down, on 40 columns")
	}
}

func (u *ui) toggleFullSpeed() {
	if u.machine == nil || u.status == nil {
		return
	}
	if u.status.fullSpeed {
		u.setSpeed(u.machine.speed)
	} else {
		u.setSpeed("full")
	}
}

// setSpeed changes the speed, written as in the configuration
func (u *ui) setSpeed(speed string) {
	m := u.machine
	if m == nil {
		return
	}
	m.do(func() {
		err := m.a.SetClockSpeed(speed)
		clock := m.a.GetClockMhz()
		fyne.Do(func() {
			if err != nil {
				u.showError("The speed can't be changed", err)
				return
			}
			u.audio.setClock(clock)
			m.settings["speed"] = speed
			if speed != "full" {
				m.speed = speed
			}
			u.saveLastMachine()
		})
	})
}

// speedDialog asks for a speed that is not on the menu
func (u *ui) speedDialog() {
	if u.machine == nil {
		return
	}
	entry := widget.NewEntry()
	entry.Text = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", u.machine.a.GetClockMhz()), "0"), ".")
	entry.Validator = func(text string) error {
		if speed, err := strconv.ParseFloat(text, 64); err != nil || !(speed >= 0.001 && speed <= 100_000) {
			return errors.New("it has to be a number, from 0.001")
		}
		return nil
	}
	d := dialog.NewForm("Speed of the processor", "Change", "Cancel",
		[]*widget.FormItem{widget.NewFormItem("MHz", entry)}, func(ok bool) {
			if ok {
				u.setSpeed(entry.Text)
			}
		}, u.win)
	d.Resize(fyne.NewSize(320, 160))
	entry.OnSubmitted = func(string) { d.Submit() }
	u.showDialog(d)
	u.win.Canvas().Focus(entry)
	entry.TypedShortcut(&fyne.ShortcutSelectAll{})
}

func (u *ui) toggleForceCaps() {
	if u.machine == nil || u.status == nil {
		return
	}
	value := !u.status.forceCaps
	u.machine.settings["forcecaps"] = fmt.Sprint(value)
	u.withMachine(func(a *izapple2.Apple2) { a.SetForceCaps(value) })
	u.saveLastMachine()
}

func (u *ui) toggleMute() {
	u.audio.setMuted(!u.audio.muted)
	u.prefs.setMuted(u.audio.muted)
	u.toolbar.update(u.status)
	u.refreshMenus()
}

func (u *ui) setVolume(volume float64) {
	u.audio.setVolume(volume)
	u.prefs.setVolume(volume)
}

func (u *ui) setJoystick(source joystickSource) {
	u.joysticks.setSource(source)
	u.prefs.setJoystick(source)
	u.refreshMenus()
}

// View

var screenModeNames = []struct {
	mode    int
	name    string
	setting string // On the configuration of the machine
}{
	{screen.ScreenModeColorScanlines, "Color TV with scan lines", "colorscanlines"},
	{screen.ScreenModeColor, "Color TV", "color"},
	{screen.ScreenModeGreenScanlines, "Green monitor with scan lines", "greenscanlines"},
	{screen.ScreenModeGreen, "Green monitor", "green"},
}

// setScreenMode changes the monitor. It goes with the machine, to have it when
// it is turned off and on.
func (u *ui) setScreenMode(mode int) {
	u.screenMode = mode
	u.renderedMode.Store(int32(mode))
	for _, m := range screenModeNames {
		if m.mode == mode {
			u.showMessage(m.name)
			if u.machine != nil {
				u.machine.settings["screen"] = m.setting
				u.saveLastMachine()
			}
		}
	}
	u.refreshMenus()
}

func (u *ui) nextScreenMode() {
	u.setScreenMode(screen.NextScreenMode(u.screenMode))
}

func (u *ui) toggleSidebar() {
	u.sidebarShown = !u.sidebarShown
	u.prefs.setSidebar(u.sidebarShown)
	u.applyLayout()
	u.toolbar.update(u.status)
	u.refreshMenus()
	u.focusScreen()
}

func (u *ui) toggleFullScreen() {
	u.win.SetFullScreen(!u.win.FullScreen())
	u.applyLayout()
	u.refreshMenus()
	if u.win.FullScreen() {
		u.showMessage("F11 to leave the full screen")
	}
	u.focusScreen()
}

// applyLayout shows the parts of the window the user wants. The full screen is
// only for the machine.
func (u *ui) applyLayout() {
	u.center.RemoveAll()
	if u.win.FullScreen() {
		u.chromeTop.Hide()
		u.statusBar.object.Hide()
		u.center.Add(u.screen)
		return
	}

	u.chromeTop.Show()
	u.statusBar.object.Show()
	if u.sidebarShown {
		u.split.Leading = u.screen
		u.split.Refresh()
		u.center.Add(u.split)
	} else {
		u.center.Add(u.screen)
	}
}

// setZoom resizes the window to have the picture at a multiple of the 560x384
// points of the high resolution screen
func (u *ui) setZoom(zoom float32) {
	if u.win.FullScreen() {
		u.toggleFullScreen()
	}
	const width, height = pictureWidth / 2, pictureHeight / 2
	scale := u.win.Canvas().Scale()
	around := u.win.Canvas().Size().Subtract(u.screen.Size())
	size := fyne.NewSize(width*zoom/scale, height*zoom/scale)
	if u.sidebarShown {
		// The side panel keeps its width, and it is placed as a proportion
		u.split.SetOffset(float64(size.Width / (size.Width + u.sidebar.object.Size().Width)))
	}
	u.win.Resize(size.Add(around))
}

// Screenshots and text

func (u *ui) quickScreenshot() {
	if u.machine == nil {
		return
	}
	name := fmt.Sprintf("izapple2 %s.png", time.Now().Format("2006-01-02 15.04.05.000"))
	u.saveScreenshot(filepath.Join(u.prefs.screenshotsFolder(), name))
}

func (u *ui) saveScreenshot(filename string) {
	mode := u.screenMode
	u.withMachine(func(a *izapple2.Apple2) {
		err := screen.SaveSnapshot(a.GetVideoSource(), mode, filename)
		fyne.Do(func() {
			if err != nil {
				u.showError("The screen can't be saved", err)
			} else {
				u.showMessage("Screen saved in " + filename)
			}
		})
	})
}

func (u *ui) copyText() {
	u.withMachine(func(a *izapple2.Apple2) {
		text := a.ScreenText()
		fyne.Do(func() {
			u.app.Clipboard().SetContent(text)
			u.showMessage("The text of the screen is on the clipboard")
		})
	})
}

func (u *ui) pasteText() {
	u.typeText(u.app.Clipboard().Content())
}

func (u *ui) typeText(text string) {
	if u.machine == nil {
		return
	}
	if u.machine.keyboard.paste(text) == 0 {
		u.showMessage("There is no text to type")
	}
	u.focusScreen()
}
