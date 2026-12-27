package main

import (
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

/*
The menu bar inside the window.

The one of the toolkit opens when the Alt key is pressed and released, and here
Alt is the open apple key: the button to shoot in half of the games. On macOS
the menu goes on the bar of the system, that does not have the problem, and the
toolkit takes care of it.
*/

const hasNativeMenu = runtime.GOOS == "darwin"

// menuBar shows the titles of the menus
type menuBar struct {
	box    *fyne.Container
	canvas func() fyne.Canvas
	titles []*menuTitle
	open   *menuOverlay
	closed func() // Called after closing a menu
}

func newMenuBar(getCanvas func() fyne.Canvas, closed func()) *menuBar {
	return &menuBar{box: container.NewHBox(), canvas: getCanvas, closed: closed}
}

// setMenus changes the menus, keeping the titles while they are the same
func (b *menuBar) setMenus(menus []*fyne.Menu) {
	if len(b.titles) == len(menus) {
		for i, menu := range menus {
			b.titles[i].menu = menu
		}
		return
	}

	b.titles = nil
	b.box.RemoveAll()
	for i, menu := range menus {
		title := newMenuTitle(b, i, menu)
		b.titles = append(b.titles, title)
		b.box.Add(title)
	}
}

// show opens a menu, closing the one that was open
func (b *menuBar) show(index int) {
	b.hide()
	index = (index + len(b.titles)) % len(b.titles)
	b.open = newMenuOverlay(b, index)
	b.titles[index].setActive(true)
	b.canvas().Overlays().Add(b.open)
	b.open.Resize(b.canvas().Size())
	b.canvas().Focus(b.open)
}

func (b *menuBar) hide() {
	if b.open == nil {
		return
	}
	open := b.open
	b.open = nil
	b.titles[open.index].setActive(false)
	b.canvas().Overlays().Remove(open)
	b.closed()
}

// titleAt returns the title at a position of the window, or -1
func (b *menuBar) titleAt(position fyne.Position) int {
	for i, title := range b.titles {
		if contains(title, position) {
			return i
		}
	}
	return -1
}

// contains returns whether a position of the window is on an object
func contains(object fyne.CanvasObject, position fyne.Position) bool {
	origin := fyne.CurrentApp().Driver().AbsolutePositionForObject(object)
	size := object.Size()
	return position.X >= origin.X && position.X < origin.X+size.Width &&
		position.Y >= origin.Y && position.Y < origin.Y+size.Height
}

// menuTitle is one of the titles on the bar
type menuTitle struct {
	widget.BaseWidget
	bar        *menuBar
	index      int
	menu       *fyne.Menu
	text       *canvas.Text
	background *canvas.Rectangle
	active     bool
	hovered    bool
}

func newMenuTitle(bar *menuBar, index int, menu *fyne.Menu) *menuTitle {
	t := &menuTitle{bar: bar, index: index, menu: menu}
	t.text = canvas.NewText(menu.Label, color0)
	t.text.Alignment = fyne.TextAlignCenter
	t.background = canvas.NewRectangle(color0)
	t.background.CornerRadius = 6
	t.ExtendBaseWidget(t)
	return t
}

func (t *menuTitle) CreateRenderer() fyne.WidgetRenderer {
	t.updateColors()
	return widget.NewSimpleRenderer(container.NewStack(t.background,
		container.New(&marginLayout{10, 6}, t.text)))
}

func (t *menuTitle) updateColors() {
	t.text.Color = theme.Color(theme.ColorNameForeground)
	t.text.TextSize = theme.TextSize()
	t.background.FillColor = color0
	if t.active || t.hovered {
		t.background.FillColor = theme.Color(theme.ColorNameHover)
	}
}

func (t *menuTitle) Refresh() {
	t.updateColors()
	t.BaseWidget.Refresh()
}

func (t *menuTitle) setActive(active bool) {
	t.active = active
	t.Refresh()
}

func (t *menuTitle) Tapped(*fyne.PointEvent) { t.bar.show(t.index) }

func (t *menuTitle) MouseIn(*desktop.MouseEvent) {
	t.hovered = true
	t.Refresh()
}

func (t *menuTitle) MouseMoved(*desktop.MouseEvent) {}

func (t *menuTitle) MouseOut() {
	t.hovered = false
	t.Refresh()
}

/*
menuOverlay covers the window while a menu is open. A click outside closes it,
and moving the pointer over the other titles opens their menus.
*/
type menuOverlay struct {
	widget.BaseWidget
	bar   *menuBar
	index int
	menu  *widget.Menu
}

func newMenuOverlay(bar *menuBar, index int) *menuOverlay {
	o := &menuOverlay{bar: bar, index: index}
	o.menu = widget.NewMenu(bar.titles[index].menu)
	o.menu.OnDismiss = bar.hide
	o.ExtendBaseWidget(o)
	return o
}

func (o *menuOverlay) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.New(&menuOverlayLayout{o}, o.menu))
}

// menuOverlayLayout places the menu under its title
type menuOverlayLayout struct {
	o *menuOverlay
}

func (l *menuOverlayLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	o := l.o
	title := o.bar.titles[o.index]
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject(title)
	menuSize := o.menu.MinSize()
	x := max(min(position.X, size.Width-menuSize.Width), 0)
	o.menu.Resize(menuSize)
	o.menu.Move(fyne.NewPos(x, position.Y+title.Size().Height+2))
}

func (l *menuOverlayLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

func (o *menuOverlay) Tapped(*fyne.PointEvent) { o.bar.hide() }

func (o *menuOverlay) TappedSecondary(*fyne.PointEvent) { o.bar.hide() }

func (o *menuOverlay) MouseIn(event *desktop.MouseEvent) { o.MouseMoved(event) }

func (o *menuOverlay) MouseMoved(event *desktop.MouseEvent) {
	if i := o.bar.titleAt(event.AbsolutePosition); i >= 0 && i != o.index {
		o.bar.show(i)
	}
}

func (o *menuOverlay) MouseOut() {}

func (o *menuOverlay) FocusGained() {}

func (o *menuOverlay) FocusLost() {}

func (o *menuOverlay) TypedRune(rune) {}

func (o *menuOverlay) TypedKey(event *fyne.KeyEvent) {
	switch event.Name {
	case fyne.KeyDown:
		o.menu.ActivateNext()
	case fyne.KeyUp:
		o.menu.ActivatePrevious()
	case fyne.KeyRight:
		if !o.menu.ActivateLastSubmenu() {
			o.bar.show(o.index + 1)
		}
	case fyne.KeyLeft:
		if !o.menu.DeactivateLastSubmenu() {
			o.bar.show(o.index - 1)
		}
	case fyne.KeyReturn, fyne.KeyEnter, fyne.KeySpace:
		o.menu.TriggerLast()
	case fyne.KeyEscape:
		o.bar.hide()
	}
}
