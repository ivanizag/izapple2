package main

import (
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
	"github.com/ivanizag/izapple2/screen"
)

// newTestUI returns the interface on the test driver, without a machine
func newTestUI(t *testing.T) *ui {
	t.Helper()
	repeat = func(time.Duration, func()) func() { return func() {} }
	u := newUI(test.NewTempApp(t))
	u.win.Resize(fyne.NewSize(1180, 720))
	return u
}

// startTestMachine turns on a machine and waits until its screen has a text
func startTestMachine(t *testing.T, u *ui, model string, text string) {
	t.Helper()
	settings, err := izapple2.GetModelConfiguration(model)
	if err != nil {
		t.Fatal(err)
	}
	settings["speed"] = "full"
	m, err := newMachine(settings)
	if err != nil {
		t.Fatal(err)
	}
	u.attach(m)
	t.Cleanup(m.stop)
	waitForText(t, m, text)
	waitForText(t, m, "\n]") // And the prompt
	refreshStatus(u)
}

// onMachine calls a function on the goroutine of the emulation and waits
func onMachine(m *machine, f func()) {
	done := make(chan struct{})
	m.do(func() {
		f()
		close(done)
	})
	<-done
}

func refreshStatus(u *ui) {
	var s *status
	onMachine(u.machine, func() { s = u.machine.readStatus() })
	u.updateStatus(s)
	if img := snapshot(u.machine.a, u.screenMode); img != nil {
		u.screen.setImage(img)
	}
}

func waitForText(t *testing.T, m *machine, text string) {
	t.Helper()
	screen := ""
	for range 400 {
		onMachine(m, func() { screen = m.a.ScreenText() })
		if strings.Contains(screen, text) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("%q is not on the screen:\n%s", text, screen)
}

// capture saves what a window shows, when a folder is given to look at it
func capture(t *testing.T, win fyne.Window, name string) {
	t.Helper()
	img := win.Canvas().Capture()
	folder := os.Getenv("IZAPPLE2_CAPTURES")
	if folder == "" {
		return
	}
	file, err := os.Create(filepath.Join(folder, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}

func TestMachineOnTheWindow(t *testing.T) {
	u := newTestUI(t)
	capture(t, u.win, "off")
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")
	capture(t, u.win, "main")

	if len(u.sidebar.panels) != 2 {
		t.Fatalf("There should be two drives, there are %v", len(u.sidebar.panels))
	}
	if name := u.sidebar.panels[0].name.Text; name != "dos33.dsk" {
		t.Errorf("The first drive has %q", name)
	}
	if name := u.sidebar.cardPanels[4].name.Text; !strings.Contains(name, "Mockingboard") {
		t.Errorf("The card in slot 4 is %q", name)
	}

	tabs := u.sidebar.object.(interface{ SelectIndex(int) })
	for i, name := range []string{"media", "cards", "machine", "input"} {
		tabs.SelectIndex(i)
		refreshStatus(u)
		capture(t, u.win, "sidebar_"+name)
	}

	u.app.Settings().SetTheme(newAppTheme(appearanceLight))
	capture(t, u.win, "light")
}

func TestTyping(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")
	focused := u.win.Canvas().Focused()
	if focused != u.screen {
		t.Fatalf("The focus is on %T", focused)
	}

	test.Type(u.screen, "PRINT 6*7")
	u.screen.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	waitForText(t, u.machine, "42")

	u.app.Clipboard().SetContent("PRINT 1200+34\n")
	u.screen.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyV, Modifier: ctrlShift})
	waitForText(t, u.machine, "1234")
}

func TestLettersWithControlAreForTheMachine(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")
	u.machine.command(izapple2.CommandPause)

	shortcuts := []struct {
		shortcut fyne.Shortcut
		char     uint8
	}{
		{&fyne.ShortcutCopy{}, 3},
		{&fyne.ShortcutPaste{}, 22},
		{&fyne.ShortcutSelectAll{}, 1},
		{&desktop.CustomShortcut{KeyName: fyne.KeyG, Modifier: fyne.KeyModifierControl}, 7},
		{&desktop.CustomShortcut{KeyName: fyne.KeyA, Modifier: fyne.KeyModifierAlt}, 'a'},
	}
	onMachine(u.machine, func() {}) // The pause has been attended
	for _, s := range shortcuts {
		u.screen.TypedShortcut(s.shortcut)
		if char, ok := u.machine.keyboard.GetKey(true); !ok || char != s.char {
			t.Errorf("%v gives %v, it should be %v", s.shortcut.ShortcutName(), char, s.char)
		}
	}
}

func TestInsertAndEject(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")

	u.insert(1, "<internal>/audit.dsk")
	onMachine(u.machine, func() {})
	refreshStatus(u)
	if media := u.status.drives[1].Media; mediaTitle(media) != "audit.dsk" {
		t.Errorf("The drive has %q", media)
	}
	if slot := u.machine.settings["s6"]; !strings.Contains(slot, "disk2=<internal>/audit.dsk") {
		t.Errorf("The configuration is %q", slot)
	}

	u.eject(1)
	onMachine(u.machine, func() {})
	refreshStatus(u)
	if media := u.status.drives[1].Media; media != "" {
		t.Errorf("The drive still has %q", media)
	}
	if slot := u.machine.settings["s6"]; strings.Contains(slot, "audit") {
		t.Errorf("The configuration is %q", slot)
	}
}

func TestSpeed(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")

	u.setSpeed("4")
	onMachine(u.machine, func() {})
	refreshStatus(u)
	if u.status.fullSpeed || u.status.clockMHz != 4 {
		t.Errorf("The speed is %v MHz, it should be 4", u.status.clockMHz)
	}
	u.toggleFullSpeed()
	onMachine(u.machine, func() {})
	refreshStatus(u)
	if !u.status.fullSpeed {
		t.Error("The machine should be at full speed")
	}
	u.toggleFullSpeed()
	onMachine(u.machine, func() {})
	refreshStatus(u)
	if u.status.fullSpeed || u.status.clockMHz != 4 {
		t.Errorf("It goes back to %v MHz, it should be 4", u.status.clockMHz)
	}
}

func TestKeysDoNotCrossTheDialogs(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")
	u.machine.command(izapple2.CommandPause)
	onMachine(u.machine, func() {})

	u.showAbout()
	u.win.Canvas().Unfocus()
	u.win.Canvas().OnTypedRune()('A')
	if _, ok := u.machine.keyboard.GetKey(true); ok {
		t.Error("The key goes to the machine behind the dialog")
	}
}

func TestShortcutsAreUnique(t *testing.T) {
	u := newTestUI(t)
	seen := map[string]string{}
	var visit func(items []*fyne.MenuItem)
	visit = func(items []*fyne.MenuItem) {
		for _, i := range items {
			if i.ChildMenu != nil {
				visit(i.ChildMenu.Items)
			}
			s, ok := i.Shortcut.(*desktop.CustomShortcut)
			if !ok {
				continue
			}
			if other, repeated := seen[s.ShortcutName()]; repeated {
				t.Errorf("%q and %q have the same shortcut", other, i.Label)
			}
			seen[s.ShortcutName()] = i.Label
			if s.Modifier == fyne.KeyModifierControl && len(s.KeyName) == 1 {
				t.Errorf("%q takes a control letter from the machine", i.Label)
			}
		}
	}
	for _, menu := range u.menus {
		visit(menu.Items)
	}
}

func TestMenuBar(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")

	for i, title := range u.menuBar.titles {
		test.Tap(title)
		if u.menuBar.open == nil || u.menuBar.open.index != i {
			t.Fatalf("The menu %q is not open", title.menu.Label)
		}
		capture(t, u.win, "menu_"+title.menu.Label)
	}

	overlay := u.menuBar.open
	overlay.TypedKey(&fyne.KeyEvent{Name: fyne.KeyRight})
	if u.menuBar.open.index != 0 {
		t.Error("After the last menu goes the first one")
	}
	u.menuBar.open.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if u.menuBar.open != nil || u.win.Canvas().Overlays().Top() != nil {
		t.Error("Escape closes the menu")
	}
	if u.win.Canvas().Focused() != u.screen {
		t.Error("The keyboard goes back to the machine")
	}
}

func TestConfigurator(t *testing.T) {
	u := newTestUI(t)
	settings, err := izapple2.GetModelConfiguration("2enh")
	if err != nil {
		t.Fatal(err)
	}

	c := u.editConfiguration(settings, 6)
	capture(t, u.win, "configure_machine")
	c.tabs.SelectIndex(configureSlotsTab)
	capture(t, u.win, "configure_slots")
	c.tabs.SelectIndex(2)
	capture(t, u.win, "configure_other")

	for key, value := range settings {
		if c.settings[key] != value {
			t.Errorf("Opening the dialog changes %v from %q to %q", key, value, c.settings[key])
		}
	}

	// All the cards can be chosen and have a form
	form := c.slotForm.Objects[0]
	list := findSelect(form)
	if list == nil {
		t.Fatal("There is no list of cards")
	}
	for _, name := range slices.Clone(list.Options) {
		findSelect(c.slotForm.Objects[0]).SetSelected(name)
		if got, _ := c.describeSlot(6); got != name {
			t.Errorf("The slot has %q instead of %q", got, name)
		}
	}
}

func findSelect(object fyne.CanvasObject) *widget.Select {
	for _, child := range test.LaidOutObjects(object) {
		if list, ok := child.(*widget.Select); ok {
			return list
		}
	}
	return nil
}

func TestDialogsAndWindows(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2enh", "DOS VERSION 3.3")

	dialogs := []struct {
		name string
		show func()
	}{
		{"gallery", u.showGallery},
		{"preferences", u.showPreferences},
		{"help", u.showHelp},
		{"about", u.showAbout},
		{"open_media", func() { u.openMedia("/disks/Some game.dsk") }},
		{"url", u.urlDialog},
		{"file", u.bootDialog},
		{"error", func() { u.showError("It has failed", os.ErrNotExist) }},
		{"no_printer", u.showPrinter},
	}
	for _, d := range dialogs {
		d.show()
		overlay := u.win.Canvas().Overlays().Top()
		if overlay == nil {
			t.Errorf("The dialog %v is not shown", d.name)
			continue
		}
		capture(t, u.win, "dialog_"+d.name)
		for top := overlay; top != nil; top = u.win.Canvas().Overlays().Top() {
			u.win.Canvas().Overlays().Remove(top)
		}
	}

	u.machine.command(izapple2.CommandPause)
	refreshStatus(u)
	u.showDebugger()
	onMachine(u.machine, func() {})
	capture(t, u.debugger.win, "debugger")
	if !strings.Contains(u.debugger.registers.Text(), "PC  $") {
		t.Error("The registers are not shown")
	}
	before := u.status.cpu.Cycles
	u.debugger.execute((*izapple2.Apple2).Step)
	refreshStatus(u)
	if u.status.cpu.Cycles == before {
		t.Error("The step does nothing")
	}
	u.debugger.win.Close()

	u.console.add("A line\nAnother line\n")
	u.showConsole()
	capture(t, consoleWindow, "console")
	consoleWindow.Close()

	u.showPages()
	u.showCharacters()
	u.pages.refresh()
	u.characters.refresh()
	onMachine(u.machine, func() {})
	capture(t, u.pages.win, "pages")
	capture(t, u.characters.win, "characters")
	u.pages.win.Close()
	u.characters.win.Close()
}

func TestBootPrefersTheDiskette(t *testing.T) {
	settings, err := izapple2.GetModelConfiguration("2enh")
	if err != nil {
		t.Fatal(err)
	}
	settings["s7"] = "smartport,image1=/disks/hard.hdv"
	if err := prepareBoot(settings, []string{"<internal>/dos33.dsk"}); err != nil {
		t.Fatal(err)
	}
	if settings["s7"] != izapple2.EmptySlot {
		t.Errorf("Slot 7 has %q and would boot first", settings["s7"])
	}
	if !strings.Contains(settings["s6"], "dos33.dsk") {
		t.Errorf("Slot 6 has %q", settings["s6"])
	}
}

func TestConsoleKeepsTheLastLines(t *testing.T) {
	c := newConsole()
	for range consoleLines {
		c.add("old\n")
	}
	c.add("ne")
	c.add("w\nunfinished")
	lines, _ := c.snapshot("")
	if len(lines) != consoleLines || lines[len(lines)-1] != "new" {
		t.Errorf("There are %v lines, the last one %q", len(lines), lines[len(lines)-1])
	}
	if lines, _ = c.snapshot("NEW"); len(lines) != 1 {
		t.Errorf("The filter finds %v lines", len(lines))
	}
}

func TestPrintedText(t *testing.T) {
	if text := printedText([]byte{0xc8, 0xc9, 0x8d, 'x', 7}); text != "HI\nx" {
		t.Errorf("The text is %q", text)
	}
}

func TestPrinterWindow(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	filename := filepath.Join(t.TempDir(), "printer.out")
	if err := os.WriteFile(filename, []byte(strings.Repeat("HELLO\r\n", 200)), 0o644); err != nil {
		t.Fatal(err)
	}
	u.machine.settings["s1"] = "parallel,file=\"" + filename + "\""

	u.showPrinter()
	if printerWindow == nil {
		t.Fatal("the window is not shown")
	}
	first := printerWindow
	u.showPrinter()
	if printerWindow != first {
		t.Error("there are two printer windows")
	}
	first.Close()
	if printerWindow != nil {
		t.Error("the window can't be opened again")
	}
}

func TestTheMonitorGoesWithTheMachine(t *testing.T) {
	u := newTestUI(t)
	attach := func(monitor string) {
		settings, err := izapple2.GetModelConfiguration("2plus")
		if err != nil {
			t.Fatal(err)
		}
		settings["screen"] = monitor
		m, err := newMachine(settings)
		if err != nil {
			t.Fatal(err)
		}
		if u.machine != nil {
			u.machine.stop()
		}
		u.attach(m)
		t.Cleanup(m.stop)
	}
	attach("color")
	attach("green")
	if u.screenMode != screen.ScreenModeGreen {
		t.Error("the monitor of the second machine is ignored")
	}
	u.setScreenMode(screen.ScreenModeGreenScanlines)
	if monitor := u.prefs.lastMachine()["screen"]; monitor != "greenscanlines" {
		t.Errorf("the monitor saved is %q", monitor)
	}
}

func TestTheToolWindowsSurviveARestart(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	u.showDebugger()
	u.showPages()
	defer func() { u.debugger.win.Close(); u.pages.win.Close() }()

	// The machine ends without answering
	lost := u.machine
	lost.stop()
	u.debugger.update()
	u.pages.refresh()

	startTestMachine(t, u, "2plus", "]")
	u.debugger.registers.SetText("")
	u.pages.title.SetText("")
	u.debugger.update()
	u.pages.refresh()
	onMachine(u.machine, func() {})
	if u.debugger.registers.Text() == "" {
		t.Error("the debugger is stuck")
	}
	if u.pages.title.Text == "" {
		t.Error("the video pages are stuck")
	}
}

func TestTheLettersTypedWhilePausedAreNotLost(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")

	// The programs that do not read the keyboard lose keys, as on the Apple II.
	// Wait for the ROM to be reading a line.
	const keyIn, keyInEnd = 0xfd1b, 0xfd2e
	reading := false
	for i := 0; i < 400 && !reading; i++ {
		time.Sleep(25 * time.Millisecond)
		onMachine(u.machine, func() { reading = u.machine.a.GetPC() >= keyIn && u.machine.a.GetPC() <= keyInEnd })
	}
	if !reading {
		t.Fatal("the ROM is not reading the keyboard")
	}

	u.machine.command(izapple2.CommandPause)
	onMachine(u.machine, func() {})
	test.Type(u.screen, "ABCDEFGH")
	time.Sleep(200 * time.Millisecond) // The machine is paused for a while
	u.machine.command(izapple2.CommandStart)
	waitForText(t, u.machine, "ABCDEFGH")
}

func TestOnlyTheJoysticksAreJoysticks(t *testing.T) {
	for _, device := range []struct {
		name          string
		axes, buttons int
		joystick      bool
	}{
		{"joystick", 2, 2, true},
		{"flight stick", 6, 32, true},
		{"keyboard", 1, 98, false},
		{"lights", 1, 0, false},
		{"keyboard with a touchpad", 3, 98, false},
	} {
		if isJoystick(device.axes, device.buttons) != device.joystick {
			t.Errorf("%v is taken wrongly", device.name)
		}
	}
}

// testSettings returns the settings of a machine that goes straight to BASIC
func testSettings(t *testing.T) map[string]string {
	t.Helper()
	settings, err := izapple2.GetModelConfiguration("2plus")
	if err != nil {
		t.Fatal(err)
	}
	settings["s6"] = izapple2.EmptySlot
	return settings
}

// queueMain leaves what is for the main thread to be done by waitFor
func queueMain(t *testing.T) {
	previous := doOnMain
	doOnMain = func(f func()) { mainQueue <- f }
	t.Cleanup(func() { doOnMain = previous })
}

var mainQueue = make(chan func(), 100)

// waitFor waits for something done in the background
func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for range 400 {
		if condition() {
			return
		}
		select {
		case f := <-mainQueue:
			f()
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("%v does not happen", what)
}

func TestAFailedStartLeavesTheMachineRunning(t *testing.T) {
	queueMain(t)
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	m := u.machine
	bad := testSettings(t)
	bad["rom"] = "/no/such.rom"

	// Two in a row: the second one cancels the first
	failures := 0
	u.startThen(bad, func(error) { failures++ })
	u.startThen(bad, func(error) { failures += 10 })
	waitFor(t, "the failure", func() bool { return failures == 10 })
	waitFor(t, "the resume", func() bool {
		paused := true
		onMachine(m, func() { paused = m.a.IsPaused() })
		return !paused
	})
	if u.machine != m || u.starting != nil {
		t.Error("the machine is lost")
	}
}

func TestTurningOffCancelsAStart(t *testing.T) {
	queueMain(t)
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	called := false
	u.startThen(testSettings(t), func(error) { called = true })
	u.powerOff()
	(<-mainQueue)() // The machine is ready, too late
	if called || u.machine != nil || u.starting != nil {
		t.Error("the machine starts after turning it off")
	}
}

func TestTheEditsSurviveAFailedRestart(t *testing.T) {
	queueMain(t)
	u := newTestUI(t)
	settings := testSettings(t)
	settings["name"], settings["rom"] = "My machine", "/no/such.rom"
	u.startThen(settings, func(error) {})
	waitFor(t, "the failure", func() bool { return u.starting == nil })
	if u.currentSettings()["name"] != "My machine" {
		t.Error("the settings that failed can't be corrected")
	}
}

func TestChangingTheBoardChangesItsROM(t *testing.T) {
	u := newTestUI(t)
	settings, err := izapple2.GetModelConfiguration("2enh")
	if err != nil {
		t.Fatal(err)
	}
	c := u.editConfiguration(settings, 0)
	c.setBoard("2plus")
	if !strings.Contains(c.settings["rom"], "Apple2_Plus") || c.settings["ramworks"] != "none" || c.settings["cpu"] != "6502" {
		t.Errorf("the settings are %v", c.settings)
	}
}

func TestLastMachineWithoutItsDisks(t *testing.T) {
	settings := testSettings(t)
	settings["s6"] = "diskii,disk1=/gone.dsk,savedir=/saves"
	settings["tape"] = "/gone.wav"
	settings = withoutMedia(settings)
	if settings["s6"] != "diskii,savedir=/saves" || settings["tape"] != "none" {
		t.Errorf("the settings are %v and %v", settings["s6"], settings["tape"])
	}
}

func TestMissingRecentFiles(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	missing := filepath.Join(t.TempDir(), "gone.dsk")
	u.prefs.addRecent(missing)
	u.insert(0, missing)
	onMachine(u.machine, func() {})
	waitFor(t, "forgetting the file", func() bool { return !slices.Contains(u.prefs.recents(), missing) })
}

func TestStepOverACallWithParameters(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	program := "CALL-151\n" +
		"300:20 10 03 00 EA 4C 00 03\n" + // JSR $0310 with a byte after it
		"310:68 18 69 01 48 60\n" + // Returns after the byte
		"300G\n"
	u.machine.keyboard.paste(program)
	pc := func() (value uint16) {
		onMachine(u.machine, func() { value = u.machine.a.GetPC() })
		return value
	}
	waitFor(t, "the program", func() bool { return pc()>>8 == 3 })
	u.machine.command(izapple2.CommandPause)
	onMachine(u.machine, func() {
		a := u.machine.a
		for i := 0; a.GetPC() != 0x300 && i < 100; i++ {
			a.Step()
		}
		start := a.GetCycles()
		stepOver(a)
		if a.GetPC() != 0x304 || a.GetCycles()-start > 100 {
			t.Errorf("it stops at %04x after %v cycles", a.GetPC(), a.GetCycles()-start)
		}
	})
}

func TestControlSymbols(t *testing.T) {
	for name, expected := range map[fyne.KeyName]uint8{fyne.Key2: 0, fyne.Key6: 30, fyne.KeyMinus: 31} {
		if char, ok := charForShortcut(name, ctrlShift); !ok || char != expected {
			t.Errorf("control and %v is %v", name, char)
		}
	}
}

func TestSavedScreensHaveTheShapeOfTheScreen(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	for _, m := range screenModeNames {
		path := filepath.Join(t.TempDir(), "screen.png")
		onMachine(u.machine, func() {
			if err := screen.SaveSnapshot(u.machine.a.GetVideoSource(), m.mode, path); err != nil {
				t.Error(err)
			}
		})
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		config, err := png.DecodeConfig(file)
		file.Close()
		if err != nil || config.Height != 768 {
			t.Errorf("%v has %vx%v points", m.name, config.Width, config.Height)
		}
	}
}

func TestCommandKeyOfMacOS(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	u.app.Clipboard().SetContent("PRINT 6*7\n")
	u.screen.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyV, Modifier: fyne.KeyModifierSuper})
	waitForText(t, u.machine, "42")
}

func TestEscapeClosesTheDialogs(t *testing.T) {
	u := newTestUI(t)
	u.showHelp()
	if u.win.Canvas().Overlays().Top() == nil {
		t.Fatal("there is no dialog")
	}
	u.win.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if u.win.Canvas().Overlays().Top() != nil || len(u.dialogs) != 0 {
		t.Error("Escape does not close it")
	}
}

func TestWindowSizes(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	for _, zoom := range []float32{1, 2, 1.5} {
		u.setZoom(zoom)
		expected := fyne.NewSize(pictureWidth/2*zoom, pictureHeight/2*zoom)
		if size := u.screen.Size(); max(size.Width-expected.Width, expected.Width-size.Width) > 2 ||
			max(size.Height-expected.Height, expected.Height-size.Height) > 2 {
			t.Errorf("the screen is %v and not %v", size, expected)
		}
	}
}

func TestResetStopsAPaste(t *testing.T) {
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	u.typeText(strings.Repeat("REM LONG\n", 100))
	u.reset()
	if pending := u.machine.keyboard.pendingPaste(); pending != 0 {
		t.Errorf("%v characters left", pending)
	}
}

func TestDebuggerInvalidValues(t *testing.T) {
	queueMain(t)
	u := newTestUI(t)
	startTestMachine(t, u, "2plus", "]")
	u.showDebugger()
	d := u.debugger
	defer d.win.Close()
	for text, isValid := range map[string]bool{"zz": false, "10000": false, "0X0d00": true, "$300": true} {
		d.goTo(text)
		if (d.entry.Validate() == nil) == false && isValid {
			t.Errorf("%v is not accepted", text)
		}
	}
	if d.address != 0x0d00 && d.address != 0x0300 {
		t.Errorf("the address is %04x", d.address)
	}
	u.setMachine(nil)
	d.update()
	if !d.step.Disabled() || !d.run.Disabled() {
		t.Error("the buttons work without a machine")
	}
}

func TestAppleIIc(t *testing.T) {
	u := newTestUI(t)
	settings, err := izapple2.GetModelConfiguration("2enh")
	if err != nil {
		t.Fatal(err)
	}
	c := u.editConfiguration(settings, 6)
	c.setBoard("2c")
	for slot, count := range map[int]int{4: 2, 5: 1, 6: 2} {
		c.slot = slot
		c.buildSlotForm()
		if options := findSelect(c.slotForm.Objects[0]).Options; len(options) != count {
			t.Errorf("Slot %v can have %v", slot, options)
		}
	}
	if err := prepareBoot(c.settings, []string{"<internal>/ProDOS_2_4_3.po"}); err != nil {
		t.Fatal(err)
	}
	if _, err := izapple2.CreateAppleFromConfiguration(c.settings); err != nil {
		t.Errorf("The Apple IIc can't be started: %v", err)
	}

	c.setBoard("2e")
	if _, err := izapple2.CreateAppleFromConfiguration(c.settings); err != nil {
		t.Errorf("The Apple //e can't be started after being a IIc: %v", err)
	}
}

// Fyne logs an error for each text without a translation to the language of the
// computer. The language is read once, it needs another process.
func TestNoTranslationErrors(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run", "^(TestConfigurator|TestDialogsAndWindows)$")
	cmd.Env = append(os.Environ(), "LC_ALL=es_ES.UTF-8", "LANG=es_ES.UTF-8", "LANGUAGE=es")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v:\n%s", err, output)
	}
	if strings.Contains(string(output), "Translation failure") {
		t.Errorf("there are texts without translation:\n%s", output)
	}
}
