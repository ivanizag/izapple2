package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

/*
console keeps the last lines of what the emulator prints: the tracers, the
messages of the cards and the errors. They are printed on the standard output
all over the emulator, so it is replaced by a pipe read here that copies
everything to the real one.
*/
type console struct {
	output *os.File // The real standard output
	writer *os.File

	mutex   sync.Mutex
	lines   []string // Circular once it is full
	first   int
	partial string // The line still without its end
	changes int
}

const (
	consoleLines       = 5000
	consoleLineLength  = 400
	consoleRefreshTime = 250 * time.Millisecond
)

func newConsole() *console {
	return &console{}
}

// capture starts to take the standard output
func (c *console) capture() {
	reader, writer, err := os.Pipe()
	if err != nil {
		fmt.Printf("The console is not available: %v\n", err)
		return
	}
	c.output = os.Stdout
	c.writer = writer
	os.Stdout = writer

	go func() {
		buffer := make([]byte, 64*1024)
		for {
			n, err := reader.Read(buffer)
			if n > 0 {
				c.output.Write(buffer[:n])
				c.add(string(buffer[:n]))
			}
			if err != nil {
				return
			}
		}
	}()
}

// release gives the standard output back
func (c *console) release() {
	if c.writer != nil {
		os.Stdout = c.output
		c.writer.Close()
	}
}

// add appends a piece of the output
func (c *console) add(text string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.changes++
	lines := strings.Split(c.partial+text, "\n")
	c.partial = lines[len(lines)-1]
	for _, line := range lines[:len(lines)-1] {
		line = strings.TrimRight(line, "\r")
		if len(line) > consoleLineLength {
			line = line[:consoleLineLength]
		}
		if len(c.lines) < consoleLines {
			c.lines = append(c.lines, line)
		} else {
			c.lines[c.first] = line
			c.first = (c.first + 1) % consoleLines
		}
	}
}

func (c *console) clear() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.lines = nil
	c.first = 0
	c.changes++
}

// snapshot returns the lines kept that have a text, and the number of changes
// made so far
func (c *console) snapshot(filter string) ([]string, int) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	filter = strings.ToLower(filter)
	lines := make([]string, 0, len(c.lines))
	for i := range c.lines {
		line := c.lines[(c.first+i)%len(c.lines)]
		if filter == "" || strings.Contains(strings.ToLower(line), filter) {
			lines = append(lines, line)
		}
	}
	return lines, c.changes
}

func (c *console) changeCount() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.changes
}

var consoleWindow fyne.Window

// showConsole shows the console on its own window
func (u *ui) showConsole() {
	if consoleWindow != nil {
		consoleWindow.RequestFocus()
		return
	}
	win := u.app.NewWindow("Console - " + appName)
	consoleWindow = win

	var lines []string
	shown := -1
	list := widget.NewList(
		func() int { return len(lines) },
		func() fyne.CanvasObject {
			label := newEllipsisLabel("")
			label.TextStyle.Monospace = true
			label.SizeName = theme.SizeNameCaptionText
			return container.New(&tightLine{}, label)
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			if id < len(lines) {
				setText(object.(*fyne.Container).Objects[0].(*widget.Label), lines[id])
			}
		})
	list.HideSeparators = true

	// The long lines are cut on the list, the one selected is shown complete
	selected := widget.NewLabel("")
	selected.Wrapping = fyne.TextWrapBreak
	selected.TextStyle.Monospace = true
	selected.SizeName = theme.SizeNameCaptionText
	selected.Hide()
	list.OnSelected = func(id widget.ListItemID) {
		if id < len(lines) {
			selected.SetText(lines[id])
			selected.Show()
		}
	}

	filter := widget.NewEntry()
	filter.SetPlaceHolder("Filter")
	follow := widget.NewCheck("Follow", nil)
	follow.Checked = true

	refresh := func() {
		lines, shown = u.console.snapshot(filter.Text)
		list.Refresh()
		if follow.Checked {
			list.ScrollToBottom()
		}
	}
	filter.OnChanged = func(string) { refresh() }

	tools := container.NewHBox(
		widget.NewButtonWithIcon("Tracers", iconBug, nil),
		layout.NewSpacer(),
		follow,
		widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() {
			u.app.Clipboard().SetContent(strings.Join(lines, "\n"))
		}),
		widget.NewButtonWithIcon("Save...", theme.DocumentSaveIcon(), func() {
			text := strings.Join(lines, "\n") + "\n"
			u.chooseNewFile(win, "Save the console", "izapple2.log", func(path string) {
				if err := os.WriteFile(path, []byte(text), 0644); err != nil {
					u.showError("The console can't be saved", err)
				}
			})
		}),
		widget.NewButtonWithIcon("Clear", theme.DeleteIcon(), func() {
			u.console.clear()
			refresh()
		}),
	)
	tracers := tools.Objects[0].(*widget.Button)
	tracers.OnTapped = func() {
		for _, i := range u.toolsMenu().Items {
			if i.ChildMenu != nil && !i.Disabled {
				widget.ShowPopUpMenuAtRelativePosition(i.ChildMenu, win.Canvas(), fyne.NewPos(0, tracers.Size().Height), tracers)
			}
		}
	}

	win.SetContent(container.NewBorder(container.NewVBox(tools, filter), selected, nil, nil, list))
	win.Resize(fyne.NewSize(860, 480))
	stop := repeat(consoleRefreshTime, func() {
		if u.console.changeCount() != shown {
			refresh()
		}
	})
	win.SetOnClosed(func() {
		stop()
		consoleWindow = nil
	})
	refresh()
	win.Show()
}

// tightLine shows a label on a line without margins
type tightLine struct{}

func (l *tightLine) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(0, -5))
	objects[0].Resize(fyne.NewSize(size.Width, size.Height+10))
}

func (l *tightLine) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(100, 14) }

// repeat calls a function on the main thread every period until the function
// returned is called. The tests replace it, as the main thread there is any.
var repeat = repeatOnMainThread

func repeatOnMainThread(period time.Duration, f func()) (stop func()) {
	ticker := time.NewTicker(period)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-ticker.C:
				fyne.Do(func() {
					select {
					case <-done:
					default:
						f()
					}
				})
			case <-done:
				ticker.Stop()
				return
			}
		}
	}()
	return sync.OnceFunc(func() { close(done) })
}

var printerWindow fyne.Window

// showPrinter shows what the machine has printed
func (u *ui) showPrinter() {
	filename := u.printerFile()
	if filename == "" {
		u.showConfirm("There is no printer",
			"The machine does not have a Parallel Printer Interface card. It usually goes in slot 1.",
			"Configure slot 1...", func() { u.showConfigureSlot(1) })
		return
	}

	if printerWindow != nil {
		printerWindow.RequestFocus()
		return
	}
	win := u.app.NewWindow("Printer - " + appName)
	printerWindow = win
	paper := widget.NewTextGrid()
	scroll := container.NewScroll(paper) // The grid can't be scrolled before it is on a window
	size := int64(-1)
	refresh := func() {
		info, err := os.Stat(filename)
		if err != nil || info.Size() == size {
			return
		}
		size = info.Size()
		paper.SetText(readPrinted(filename))
		scroll.ScrollToBottom()
	}
	refresh()

	win.SetContent(container.NewBorder(
		container.NewBorder(nil, nil, nil, widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() {
			u.app.Clipboard().SetContent(paper.Text())
		}), newCaption(filename)),
		nil, nil, nil, scroll))
	win.Resize(fyne.NewSize(720, 560))
	stop := repeat(time.Second, refresh)
	win.SetOnClosed(func() {
		stop()
		printerWindow = nil
	})
	win.Show()
	scroll.ScrollToBottom()
}

// readPrinted returns the end of the output of the printer, as text
func readPrinted(filename string) string {
	const maxPrinted = 64 * 1024

	file, err := os.Open(filename)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > maxPrinted {
		file.Seek(-maxPrinted, io.SeekEnd)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return ""
	}
	return printedText(data)
}

// printedText converts what is sent to the printer to text. The Apple II prints
// with the high bit set, and ends the lines with a return.
func printedText(data []byte) string {
	var text strings.Builder
	for _, char := range data {
		char &= 0x7f
		switch {
		case char == '\r':
			text.WriteByte('\n')
		case char >= ' ' && char < 0x7f:
			text.WriteByte(char)
		}
	}
	return text.String()
}
