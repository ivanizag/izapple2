package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
)

// appearance is whether the interface is light or dark
type appearance string

const (
	appearanceSystem appearance = "system"
	appearanceDark   appearance = "dark"
	appearanceLight  appearance = "light"
)

// appTheme is the look of the interface: the one of the toolkit with calmer
// colors around the screen, the green of the Apple logo and tighter spacing
type appTheme struct {
	fyne.Theme
	appearance appearance
}

func newAppTheme(a appearance) *appTheme {
	return &appTheme{theme.DefaultTheme(), a}
}

func rgb(value uint32) color.Color {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), 0xff}
}

func rgba(value uint32, alpha uint8) color.Color {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), alpha}
}

var darkColors = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0x17191e),
	theme.ColorNameButton:              rgb(0x2a2e37),
	theme.ColorNameDisabledButton:      rgb(0x22252c),
	theme.ColorNameDisabled:            rgb(0x858d9b),
	theme.ColorNameForeground:          rgb(0xe4e7ec),
	theme.ColorNameHeaderBackground:    rgb(0x1f2229),
	theme.ColorNameHover:               rgba(0xffffff, 0x14),
	theme.ColorNameInputBackground:     rgb(0x2a2f39),
	theme.ColorNameInputBorder:         rgb(0x4a505e),
	theme.ColorNameMenuBackground:      rgb(0x23272f),
	theme.ColorNameOverlayBackground:   rgb(0x1f2229),
	theme.ColorNamePlaceHolder:         rgb(0x9aa2af),
	theme.ColorNamePrimary:             rgb(0x5dbb63),
	theme.ColorNameHyperlink:           rgb(0x74c97a),
	theme.ColorNameFocus:               rgba(0x5dbb63, 0x50),
	theme.ColorNameSelection:           rgba(0x5dbb63, 0x40),
	theme.ColorNameForegroundOnPrimary: rgb(0x0d1a0e),
	theme.ColorNameSeparator:           rgb(0x2b2f38),
	theme.ColorNameSuccess:             rgb(0x5dbb63),
	theme.ColorNameWarning:             rgb(0xf5b83d),
	theme.ColorNameError:               rgb(0xf0605a),
}

var lightColors = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0xf4f3ef),
	theme.ColorNameButton:              rgb(0xe4e2db),
	theme.ColorNameDisabledButton:      rgb(0xecebe6),
	theme.ColorNameDisabled:            rgb(0x7f7d76),
	theme.ColorNameForeground:          rgb(0x25272b),
	theme.ColorNameHeaderBackground:    rgb(0xe9e7e1),
	theme.ColorNameHover:               rgba(0x000000, 0x12),
	theme.ColorNameInputBackground:     rgb(0xffffff),
	theme.ColorNameInputBorder:         rgb(0xcfccc3),
	theme.ColorNameMenuBackground:      rgb(0xfdfdfb),
	theme.ColorNameOverlayBackground:   rgb(0xfaf9f6),
	theme.ColorNamePlaceHolder:         rgb(0x6f7178),
	theme.ColorNamePrimary:             rgb(0x2f8a3a),
	theme.ColorNameHyperlink:           rgb(0x2f8a3a),
	theme.ColorNameFocus:               rgba(0x2f8a3a, 0x40),
	theme.ColorNameSelection:           rgba(0x2f8a3a, 0x30),
	theme.ColorNameForegroundOnPrimary: rgb(0xffffff),
	theme.ColorNameSeparator:           rgb(0xdcd9d0),
	theme.ColorNameSuccess:             rgb(0x2f8a3a),
	theme.ColorNameWarning:             rgb(0xc77700),
	theme.ColorNameError:               rgb(0xc9372c),
}

// Color implements fyne.Theme
func (t *appTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch t.appearance {
	case appearanceDark:
		variant = theme.VariantDark
	case appearanceLight:
		variant = theme.VariantLight
	}

	colors := darkColors
	if variant == theme.VariantLight {
		colors = lightColors
	}
	if c, ok := colors[name]; ok {
		return c
	}
	return t.Theme.Color(name, variant)
}

// Size implements fyne.Theme
func (t *appTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13
	case theme.SizeNameSubHeadingText:
		return 16
	case theme.SizeNameHeadingText:
		return 22
	case theme.SizeNameInnerPadding:
		return 7
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius:
		return 6
	}
	return t.Theme.Size(name)
}

// The stripes of the Apple logo, from top to bottom
var rainbow = []uint32{0x61bb46, 0xfdb827, 0xf5821f, 0xe03a3e, 0x963d97, 0x009ddc}

// newRainbow returns a line with the colors of the logo
func newRainbow(height float32) fyne.CanvasObject {
	stripes := container.New(&stripesLayout{height})
	for _, value := range rainbow {
		stripes.Add(canvas.NewRectangle(rgb(value)))
	}
	return stripes
}

// stripesLayout divides the width without padding
type stripesLayout struct {
	height float32
}

func (l *stripesLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	width := size.Width / float32(len(objects))
	for i, object := range objects {
		object.Move(fyne.NewPos(float32(i)*width, 0))
		object.Resize(fyne.NewSize(width, size.Height))
	}
}

func (l *stripesLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, l.height)
}
