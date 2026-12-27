package main

import (
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2/frontend/shared"
)

// The proportions of the picture, the ones of the window of the SDL frontends
const (
	pictureWidth  = 1128
	pictureHeight = 768
)

/*
screenView shows the screen of the machine. It is the widget with the focus while
the user types on the Apple II, so it takes all the keys: Tab, that would move
the focus, and the letters with control, that would be shortcuts.
*/
type screenView struct {
	widget.BaseWidget
	u *ui

	background *canvas.Rectangle
	picture    *canvas.Image
	crt        *canvas.Shader
	badge      *fyne.Container // Says that the machine is paused
	off        *fyne.Container // Shown while there is no machine

	useCRT    bool
	stretch   bool
	offShown  bool
	pauseKey  int // Code of the Pause key, that the toolkit does not name
	pauseSent bool
}

var (
	_ fyne.Focusable      = (*screenView)(nil)
	_ fyne.Tabbable       = (*screenView)(nil)
	_ fyne.Shortcutable   = (*screenView)(nil)
	_ desktop.Keyable     = (*screenView)(nil)
	_ desktop.Mouseable   = (*screenView)(nil)
	_ desktop.Hoverable   = (*screenView)(nil)
	_ fyne.WidgetRenderer = (*screenRenderer)(nil)
)

func newScreenView(u *ui) *screenView {
	s := &screenView{u: u, pauseKey: -1}

	s.background = canvas.NewRectangle(color.Black)
	s.picture = canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	s.picture.FillMode = canvas.ImageFillStretch
	s.crt = newCRTShader()

	pill := canvas.NewRectangle(color.NRGBA{0, 0, 0, 0xb0})
	pill.CornerRadius = 14
	text := canvas.NewText("PAUSED", color.White)
	text.TextStyle.Bold = true
	s.badge = container.NewStack(pill, container.NewPadded(container.NewPadded(container.NewHBox(
		widget.NewIcon(theme.NewColoredResource(theme.MediaPauseIcon(), theme.ColorNameWarning)), text))))
	s.badge.Hide()

	s.off = s.buildOff()
	s.off.Hide()

	s.ExtendBaseWidget(s)
	return s
}

// buildOff is what is shown without a machine
func (s *screenView) buildOff() *fyne.Container {
	logo := canvas.NewImageFromResource(iconApp)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSquareSize(96))

	title := canvas.NewText("The machine is off", color.White)
	title.TextSize = 22
	title.TextStyle.Bold = true
	title.Alignment = fyne.TextAlignCenter
	hint := canvas.NewText("Choose a machine, or drop a disk here to boot it", color.Gray{0xa0})
	hint.Alignment = fyne.TextAlignCenter

	power := widget.NewButtonWithIcon("Power on", iconPower, func() { s.u.powerCycle() })
	power.Importance = widget.HighImportance
	choose := widget.NewButtonWithIcon("Choose a machine...", theme.ComputerIcon(), func() { s.u.showGallery() })
	open := widget.NewButtonWithIcon("Boot a disk...", theme.FolderOpenIcon(), func() { s.u.bootDialog() })

	return container.NewVBox(logo, title, hint, widget.NewLabel(""),
		container.NewCenter(container.NewHBox(power, choose, open)))
}

func (s *screenView) setMachineOff(off bool) {
	s.offShown = off
	if off {
		s.off.Show()
		s.badge.Hide()
	} else {
		s.off.Hide()
	}
	s.Refresh()
}

func (s *screenView) setPaused(paused bool) {
	if paused != s.badge.Visible() {
		if paused {
			s.badge.Show()
		} else {
			s.badge.Hide()
		}
		s.Refresh()
	}
}

func (s *screenView) setCRT(enabled bool) {
	s.useCRT = enabled
	s.Refresh()
}

func (s *screenView) setStretch(stretch bool) {
	s.stretch = stretch
	s.Refresh()
}

func (s *screenView) setSmooth(smooth bool) {
	if smooth {
		// The GPU interpolates. ImageScaleSmooth would do it on the CPU, too
		// much work to repeat for every frame.
		s.picture.ScaleMode = canvas.ImageScaleFastest
	} else {
		s.picture.ScaleMode = canvas.ImageScalePixels
	}
	s.picture.Refresh()
}

// setImage shows a new frame
func (s *screenView) setImage(img *image.RGBA) {
	if s.offShown {
		return
	}
	s.picture.Image = img
	if s.useCRT {
		s.crt.Textures[crtTexture] = img
		s.crt.Refresh()
	} else {
		s.picture.Refresh()
	}
}

// pictureArea returns where the picture is on the widget
func (s *screenView) pictureArea() (fyne.Position, fyne.Size) {
	size := s.Size()
	if s.stretch {
		return fyne.Position{}, size
	}

	const aspect = float32(pictureWidth) / pictureHeight
	area := fyne.NewSize(size.Width, size.Width/aspect)
	if area.Height > size.Height {
		area = fyne.NewSize(size.Height*aspect, size.Height)
	}
	return fyne.NewPos((size.Width-area.Width)/2, (size.Height-area.Height)/2), area
}

// CreateRenderer implements fyne.Widget
func (s *screenView) CreateRenderer() fyne.WidgetRenderer {
	return &screenRenderer{s}
}

type screenRenderer struct {
	s *screenView
}

func (r *screenRenderer) Layout(size fyne.Size) {
	s := r.s
	s.background.Resize(size)

	position, area := s.pictureArea()
	for _, object := range []fyne.CanvasObject{s.picture, s.crt} {
		object.Move(position)
		object.Resize(area)
	}

	badge := s.badge.MinSize()
	s.badge.Resize(badge)
	s.badge.Move(fyne.NewPos((size.Width-badge.Width)/2, position.Y+area.Height-badge.Height-24))

	off := s.off.MinSize()
	s.off.Resize(off)
	s.off.Move(fyne.NewPos((size.Width-off.Width)/2, (size.Height-off.Height)/2))
}

func (r *screenRenderer) MinSize() fyne.Size {
	return fyne.NewSize(pictureWidth/4, pictureHeight/4)
}

func (r *screenRenderer) Refresh() {
	s := r.s
	if s.offShown {
		s.picture.Hide()
		s.crt.Hide()
	} else if s.useCRT {
		if s.picture.Image != nil {
			s.crt.Textures[crtTexture] = s.picture.Image
		}
		s.picture.Hide()
		s.crt.Show()
	} else {
		s.crt.Hide()
		s.picture.Show()
	}
	r.Layout(s.Size())
	canvas.Refresh(s)
}

func (r *screenRenderer) Objects() []fyne.CanvasObject {
	s := r.s
	return []fyne.CanvasObject{s.background, s.picture, s.crt, s.badge, s.off}
}

func (r *screenRenderer) Destroy() {}

// Keyboard

// AcceptsTab implements fyne.Tabbable, the Apple //e has a Tab key
func (s *screenView) AcceptsTab() bool { return true }

// FocusGained implements fyne.Focusable
func (s *screenView) FocusGained() {}

// FocusLost implements fyne.Focusable. The release of the keys being pressed
// goes to someone else.
func (s *screenView) FocusLost() {
	s.u.joysticks.update((*shared.Paddles).ReleaseAppleKeys)
	s.pauseSent = false
}

// KeyDown implements desktop.Keyable
func (s *screenView) KeyDown(event *fyne.KeyEvent) {
	s.appleKey(event, true)
	if s.pauseKey >= 0 && event.Physical.ScanCode == s.pauseKey && !s.pauseSent {
		s.pauseSent = true
		s.u.togglePause()
	}
}

// KeyUp implements desktop.Keyable
func (s *screenView) KeyUp(event *fyne.KeyEvent) {
	s.appleKey(event, false)
	s.pauseSent = false
}

func (s *screenView) appleKey(event *fyne.KeyEvent, pressed bool) {
	switch event.Name {
	case desktop.KeyAltLeft:
		s.u.joysticks.update(func(p *shared.Paddles) { p.SetOpenApple(pressed) })
	case desktop.KeyAltRight:
		s.u.joysticks.update(func(p *shared.Paddles) { p.SetClosedApple(pressed) })
	}
}

// TypedKey implements fyne.Focusable, for the keys pressed alone or with shift
func (s *screenView) TypedKey(event *fyne.KeyEvent) {
	if s.u.runShortcut(event.Name, currentModifiers()&fyne.KeyModifierShift) {
		return
	}
	if char, ok := shared.CharForKey(sharedKey(event.Name), false); ok && s.u.machine != nil {
		s.u.machine.keyboard.putChar(char)
	}
}

// TypedRune implements fyne.Focusable
func (s *screenView) TypedRune(char rune) {
	if s.u.machine != nil {
		s.u.machine.keyboard.putRune(char)
	}
}

// TypedShortcut implements fyne.Shortcutable, for the keys pressed with control
// or alt. What is not a shortcut of the menus is for the machine.
func (s *screenView) TypedShortcut(shortcut fyne.Shortcut) {
	name, modifier := shortcutKey(shortcut)
	if modifier == fyne.KeyModifierSuper {
		// The command key of macOS, that is not on the menus
		switch name {
		case fyne.KeyC:
			s.u.copyText()
			return
		case fyne.KeyV:
			s.u.pasteText()
			return
		}
	}
	if name == "" || s.u.runShortcut(name, modifier) || s.u.machine == nil {
		return
	}
	if modifier&fyne.KeyModifierSuper != 0 {
		return
	}
	if char, ok := charForShortcut(name, modifier); ok {
		s.u.machine.keyboard.putChar(char)
	}
}

// shortcutKey returns the keys of a shortcut. The toolkit has some of them
// named by what they do, with the control key or the command key on macOS.
func shortcutKey(shortcut fyne.Shortcut) (fyne.KeyName, fyne.KeyModifier) {
	base := fyne.KeyModifierShortcutDefault
	switch t := shortcut.(type) {
	case *desktop.CustomShortcut:
		return t.KeyName, t.Modifier
	case *fyne.ShortcutCopy:
		if t.Secondary {
			return fyne.KeyInsert, base
		}
		return fyne.KeyC, base
	case *fyne.ShortcutPaste:
		if t.Secondary {
			return fyne.KeyInsert, fyne.KeyModifierShift
		}
		return fyne.KeyV, base
	case *fyne.ShortcutCut:
		if t.Secondary {
			return fyne.KeyDelete, fyne.KeyModifierShift
		}
		return fyne.KeyX, base
	case *fyne.ShortcutSelectAll:
		return fyne.KeyA, base
	case *fyne.ShortcutUndo:
		return fyne.KeyZ, base
	case *fyne.ShortcutRedo:
		return fyne.KeyY, base
	}
	return "", 0
}

func currentModifiers() fyne.KeyModifier {
	if driver, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok {
		return driver.CurrentKeyModifiers()
	}
	return 0
}

// Mouse

// MouseDown implements desktop.Mouseable
func (s *screenView) MouseDown(event *desktop.MouseEvent) {
	s.u.focusScreen()
	s.move(event.Position)
	if event.Button == desktop.MouseButtonSecondary && !s.u.joysticks.usingMouse {
		s.u.showContextMenu(event.AbsolutePosition)
		return
	}
	s.button(event.Button, true)
}

// MouseUp implements desktop.Mouseable
func (s *screenView) MouseUp(event *desktop.MouseEvent) {
	s.button(event.Button, false)
}

func (s *screenView) button(button desktop.MouseButton, pressed bool) {
	switch button {
	case desktop.MouseButtonPrimary:
		s.u.mouse.SetButton(pressed)
		s.u.joysticks.update(func(p *shared.Paddles) { p.SetMouseButton(shared.MouseButtonLeft, pressed) })
	case desktop.MouseButtonSecondary:
		s.u.joysticks.update(func(p *shared.Paddles) { p.SetMouseButton(shared.MouseButtonRight, pressed) })
	case desktop.MouseButtonTertiary:
		s.u.joysticks.update(func(p *shared.Paddles) { p.SetMouseButton(shared.MouseButtonMiddle, pressed) })
	}
}

// MouseIn implements desktop.Hoverable
func (s *screenView) MouseIn(event *desktop.MouseEvent) { s.move(event.Position) }

// MouseMoved implements desktop.Hoverable
func (s *screenView) MouseMoved(event *desktop.MouseEvent) { s.move(event.Position) }

// MouseOut implements desktop.Hoverable
func (s *screenView) MouseOut() {}

func (s *screenView) move(position fyne.Position) {
	offset, area := s.pictureArea()
	x, y := int(position.X-offset.X), int(position.Y-offset.Y)
	width, height := int(area.Width), int(area.Height)
	if width <= 0 || height <= 0 {
		return
	}

	s.u.mouse.SetPosition(x, y, width, height)
	// The whole picture is the full range of the paddles
	const paddleRange = 255
	s.u.joysticks.update(func(p *shared.Paddles) {
		p.SetMousePosition(x*paddleRange/width, y*paddleRange/height, paddleRange, paddleRange)
	})
}
