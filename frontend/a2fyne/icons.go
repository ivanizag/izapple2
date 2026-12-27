package main

import (
	"embed"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

//go:embed resources/*.svg resources/*.png
var resourceFiles embed.FS

// The icons the toolkit does not have
var (
	iconApp      = loadResource("apple2.png")
	iconCamera   = loadIcon("camera")
	iconCaps     = loadIcon("caps-lock")
	iconChip     = loadIcon("chip")
	iconConsole  = loadIcon("console")
	iconBug      = loadIcon("bug")
	iconEject    = loadIcon("eject")
	iconFast     = loadIcon("fast-forward")
	iconFloppy   = loadIcon("floppy")
	iconFont     = loadIcon("format-font")
	iconGamepad  = loadIcon("gamepad")
	iconHardDisk = loadIcon("harddisk")
	iconPalette  = loadIcon("palette")
	iconPower    = loadIcon("power")
	iconReset    = loadIcon("restart")
	iconSidebar  = loadIcon("page-layout-sidebar-right")
	iconSpeed    = loadIcon("speed")
	iconTape     = loadIcon("tape")
	iconTV       = loadIcon("television-classic")
)

func loadResource(name string) fyne.Resource {
	data, err := resourceFiles.ReadFile("resources/" + name)
	if err != nil {
		panic(fmt.Sprintf("missing resource %v", name)) // It is embedded, it can't happen
	}
	return fyne.NewStaticResource(name, data)
}

// loadIcon returns an icon that follows the colors of the theme
func loadIcon(name string) fyne.Resource {
	return theme.NewThemedResource(loadResource(name + ".svg"))
}
