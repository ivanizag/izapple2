package main

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Small pieces the toolkit does not have

var color0 color.Color = color.Transparent

// marginLayout leaves a margin around the content
type marginLayout struct {
	x, y float32
}

func (l *marginLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, object := range objects {
		object.Move(fyne.NewPos(l.x, l.y))
		object.Resize(fyne.NewSize(max(size.Width-2*l.x, 0), max(size.Height-2*l.y, 0)))
	}
}

func (l *marginLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var size fyne.Size
	for _, object := range objects {
		size = size.Max(object.MinSize())
	}
	return size.AddWidthHeight(2*l.x, 2*l.y)
}

// newSelect returns a list to choose from, with the text to show when nothing is
// chosen. widget.NewSelect always asks for the translation of its own text, that
// Fyne does not have, and an error is logged on the computers not in English.
func newSelect(options []string, placeHolder string) *widget.Select {
	if placeHolder == "" {
		placeHolder = "(Select one)"
	}
	s := &widget.Select{Options: options, PlaceHolder: placeHolder}
	s.ExtendBaseWidget(s)
	return s
}

// iconButton is a button with an icon and a tooltip. It does not take the focus
// away from the screen of the machine as the buttons of the toolkit do.
type iconButton struct {
	widget.BaseWidget
	tips    *tooltips
	tip     string
	icon    fyne.Resource
	action  func()
	size    float32
	on      bool // Highlighted, for the ones that turn something on
	off     bool // Disabled
	hovered bool

	image      *widget.Icon
	background *canvas.Rectangle
}

func newIconButton(tips *tooltips, icon fyne.Resource, tip string, action func()) *iconButton {
	b := &iconButton{tips: tips, tip: tip, icon: icon, action: action, size: 32}
	b.image = widget.NewIcon(icon)
	b.background = canvas.NewRectangle(color0)
	b.background.CornerRadius = 6
	b.ExtendBaseWidget(b)
	return b
}

func newSmallIconButton(tips *tooltips, icon fyne.Resource, tip string, action func()) *iconButton {
	b := newIconButton(tips, icon, tip, action)
	b.size = 26
	return b
}

func (b *iconButton) CreateRenderer() fyne.WidgetRenderer {
	b.updateLook()
	margin := (b.size - theme.IconInlineSize()) / 2
	return widget.NewSimpleRenderer(container.NewStack(b.background,
		container.New(&marginLayout{margin, margin}, b.image)))
}

func (b *iconButton) updateLook() {
	icon := b.icon
	b.background.FillColor = color0
	if b.off {
		icon = theme.NewDisabledResource(icon)
	} else {
		if b.on {
			icon = theme.NewPrimaryThemedResource(icon)
			b.background.FillColor = theme.Color(theme.ColorNameButton)
		}
		if b.hovered {
			b.background.FillColor = theme.Color(theme.ColorNameHover)
		}
	}
	if b.image.Resource == nil || b.image.Resource.Name() != icon.Name() {
		b.image.SetResource(icon)
	}
}

func (b *iconButton) Refresh() {
	b.updateLook()
	b.BaseWidget.Refresh()
}

func (b *iconButton) set(icon fyne.Resource, tip string, on bool) {
	if b.icon == icon && b.tip == tip && b.on == on {
		return
	}
	b.icon, b.tip, b.on = icon, tip, on
	b.Refresh()
}

func (b *iconButton) setEnabled(enabled bool) {
	if b.off == enabled {
		b.off = !enabled
		b.Refresh()
	}
}

func (b *iconButton) Tapped(*fyne.PointEvent) {
	b.tips.hide()
	if !b.off {
		b.action()
	}
}

func (b *iconButton) MouseIn(*desktop.MouseEvent) {
	b.hovered = true
	b.Refresh()
	b.tips.showLater(b.tip, b)
}

func (b *iconButton) MouseMoved(*desktop.MouseEvent) {}

func (b *iconButton) MouseOut() {
	b.hovered = false
	b.Refresh()
	b.tips.hide()
}

const tooltipDelay = 500 * time.Millisecond

// tooltips shows the name of the buttons without text, on a layer over the
// window that does not take any event
type tooltips struct {
	layer *fyne.Container
	box   *fyne.Container
	text  *canvas.Text
	back  *canvas.Rectangle
	timer *time.Timer
	turn  int // To ignore the ones that arrive late
}

func newTooltips() *tooltips {
	t := &tooltips{}
	t.text = canvas.NewText("", color0)
	t.back = canvas.NewRectangle(color0)
	t.back.CornerRadius = 5
	t.box = container.NewStack(t.back, container.New(&marginLayout{8, 4}, t.text))
	t.box.Hide()
	t.layer = container.NewWithoutLayout(t.box)
	return t
}

func (t *tooltips) showLater(text string, object fyne.CanvasObject) {
	t.hide()
	turn := t.turn
	t.timer = time.AfterFunc(tooltipDelay, func() {
		fyne.Do(func() {
			if t.turn == turn {
				t.show(text, object)
			}
		})
	})
}

func (t *tooltips) show(text string, object fyne.CanvasObject) {
	t.text.Text = text
	t.text.TextSize = theme.TextSize() - 1
	t.text.Color = theme.Color(theme.ColorNameForeground)
	t.back.FillColor = theme.Color(theme.ColorNameMenuBackground)
	t.back.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	t.back.StrokeWidth = 1

	driver := fyne.CurrentApp().Driver()
	origin := driver.AbsolutePositionForObject(t.layer)
	position := driver.AbsolutePositionForObject(object).Subtract(origin)
	size := t.box.MinSize()
	x := position.X + (object.Size().Width-size.Width)/2
	y := position.Y + object.Size().Height + 4
	if y+size.Height > t.layer.Size().Height {
		y = position.Y - size.Height - 4
	}
	t.box.Resize(size)
	t.box.Move(fyne.NewPos(max(min(x, t.layer.Size().Width-size.Width-4), 4), y))
	t.box.Show()
	t.layer.Refresh()
}

func (t *tooltips) hide() {
	t.turn++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	if t.box.Visible() {
		t.box.Hide()
		t.layer.Refresh()
	}
}

// led is a light that can be on or off
type led struct {
	widget.BaseWidget
	circle *canvas.Circle
	color  fyne.ThemeColorName // Empty when it is off
}

func newLED() *led {
	l := &led{circle: canvas.NewCircle(color0)}
	l.ExtendBaseWidget(l)
	return l
}

func (l *led) CreateRenderer() fyne.WidgetRenderer {
	l.updateLook()
	return widget.NewSimpleRenderer(container.NewCenter(
		container.NewGridWrap(fyne.NewSquareSize(9), l.circle)))
}

func (l *led) updateLook() {
	if l.color == "" {
		l.circle.FillColor = theme.Color(theme.ColorNameInputBorder)
	} else {
		l.circle.FillColor = theme.Color(l.color)
	}
}

func (l *led) Refresh() {
	l.updateLook()
	l.BaseWidget.Refresh()
}

func (l *led) set(color fyne.ThemeColorName) {
	if l.color != color {
		l.color = color
		l.Refresh()
	}
}

// meter shows a value from 0 to 1 on a thin line
type meter struct {
	widget.BaseWidget
	value float64
	track *canvas.Rectangle
	bar   *canvas.Rectangle
}

const (
	meterHeight = 5
	meterMargin = 8
)

func newMeter() *meter {
	m := &meter{track: canvas.NewRectangle(color0), bar: canvas.NewRectangle(color0)}
	m.track.CornerRadius = meterHeight / 2
	m.bar.CornerRadius = meterHeight / 2
	m.ExtendBaseWidget(m)
	return m
}

func (m *meter) set(value float64) {
	value = max(min(value, 1), 0)
	if m.value != value {
		m.value = value
		m.Refresh()
	}
}

func (m *meter) CreateRenderer() fyne.WidgetRenderer {
	m.updateColors()
	return widget.NewSimpleRenderer(container.New(&meterLayout{m}, m.track, m.bar))
}

func (m *meter) updateColors() {
	m.track.FillColor = theme.Color(theme.ColorNameInputBorder)
	m.bar.FillColor = theme.Color(theme.ColorNamePrimary)
}

func (m *meter) Refresh() {
	m.updateColors()
	size := m.Size()
	m.bar.Resize(fyne.NewSize(max(size.Width-2*meterMargin, 0)*float32(m.value), meterHeight))
	m.BaseWidget.Refresh()
}

type meterLayout struct {
	m *meter
}

func (l *meterLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	width := max(size.Width-2*meterMargin, 0)
	l.m.track.Move(fyne.NewPos(meterMargin, 0))
	l.m.track.Resize(fyne.NewSize(width, meterHeight))
	l.m.bar.Move(fyne.NewPos(meterMargin, 0))
	l.m.bar.Resize(fyne.NewSize(width*float32(l.m.value), meterHeight))
}

func (l *meterLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(2*meterMargin, meterHeight+2)
}

// panel is a box with the background a bit different, to group what is in it
type panel struct {
	widget.BaseWidget
	content    fyne.CanvasObject
	background *canvas.Rectangle
}

func newPanel(content fyne.CanvasObject) *panel {
	p := &panel{content: content, background: canvas.NewRectangle(color0)}
	p.background.CornerRadius = 8
	p.ExtendBaseWidget(p)
	return p
}

func (p *panel) CreateRenderer() fyne.WidgetRenderer {
	p.background.FillColor = theme.Color(theme.ColorNameHeaderBackground)
	return widget.NewSimpleRenderer(container.NewStack(p.background,
		container.New(&marginLayout{8, 6}, p.content)))
}

func (p *panel) Refresh() {
	p.background.FillColor = theme.Color(theme.ColorNameHeaderBackground)
	p.BaseWidget.Refresh()
}

// newEllipsisLabel returns a label that cuts the text instead of growing
func newEllipsisLabel(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.Truncation = fyne.TextTruncateEllipsis
	return label
}

// newCaption returns a small dimmed text
func newCaption(text string) *widget.Label {
	label := newEllipsisLabel(text)
	label.SizeName = theme.SizeNameCaptionText
	label.Importance = widget.LowImportance
	return label
}

func newTitle(text string) *widget.Label {
	label := newEllipsisLabel(text)
	label.TextStyle.Bold = true
	return label
}

// setText changes a label only when it is different, and returns whether it was.
// The status arrives ten times per second and is usually the same.
func setText(label *widget.Label, text string) bool {
	if label.Text == text {
		return false
	}
	label.SetText(text)
	return true
}
