package main

import (
	"fmt"
	"image"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
	"github.com/ivanizag/izapple2/screen"
)

// imageWindow is a window with an image taken from the machine
type imageWindow struct {
	win     fyne.Window
	picture *canvas.Image
	title   *widget.Label
	refresh func()
	pending *machine // The machine asked that has not answered. One that ends never does.
}

const imageWindowPeriod = 200 * time.Millisecond

// newImageWindow opens a window that shows what take returns, called on the
// goroutine of the emulation
func (u *ui) newImageWindow(name string, tools fyne.CanvasObject, closed func(),
	take func(a *izapple2.Apple2) (*image.RGBA, string)) *imageWindow {

	w := &imageWindow{win: u.app.NewWindow(name + " - " + appName), title: newTitle("")}
	w.picture = canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	w.picture.FillMode = canvas.ImageFillStretch
	w.picture.ScaleMode = canvas.ImageScaleFastest
	w.picture.SetMinSize(fyne.NewSize(pictureWidth/2, pictureHeight/2))

	w.refresh = func() {
		m := u.machine
		if m == nil || w.pending == m {
			return
		}
		w.pending = m
		m.do(func() {
			img, title := take(m.a)
			fyne.Do(func() {
				if w.pending == m {
					w.pending = nil
				}
				if u.machine != m {
					return
				}
				setText(w.title, title)
				w.picture.Image = img
				w.picture.Refresh()
			})
		})
	}
	stop := repeat(imageWindowPeriod, w.refresh)
	w.win.SetContent(container.NewBorder(container.NewBorder(nil, nil, nil, tools, w.title), nil, nil, nil, w.picture))
	w.win.SetOnClosed(func() {
		stop()
		closed()
	})
	w.win.Show()
	return w
}

// showPages shows the pages of video memory
func (u *ui) showPages() {
	if u.pages != nil {
		u.pages.win.Close()
		return
	}
	u.pages = u.newImageWindow("Video pages",
		widget.NewLabel("Screen | Text        Page 1 | Page 2"),
		func() { u.pages = nil },
		func(a *izapple2.Apple2) (*image.RGBA, string) {
			vs := a.GetVideoSource()
			img := screen.SnapshotParts(vs, int(u.renderedMode.Load()))
			return img, fmt.Sprintf("%s, %vx%v", screen.VideoModeName(vs), img.Rect.Dx()/2, img.Rect.Dy()/2)
		})
}

// showCharacters shows the character generator
func (u *ui) showCharacters() {
	if u.characters != nil {
		u.characters.win.Close()
		return
	}

	var alternate atomic.Bool
	check := widget.NewCheck("Alternate text", alternate.Store)
	next := widget.NewButton("Next page", func() {
		u.withMachine(func(a *izapple2.Apple2) {
			page, _ := a.GetCgPageInfo()
			a.SetCgPage(page + 1)
		})
	})
	u.characters = u.newImageWindow("Characters", container.NewHBox(check, next),
		func() { u.characters = nil },
		func(a *izapple2.Apple2) (*image.RGBA, string) {
			page, pages := a.GetCgPageInfo()
			return screen.SnapshotCharacterGenerator(a.GetVideoSource(), alternate.Load()),
				fmt.Sprintf("%s, page %v of %v", a.Name, page+1, pages)
		})
}

// saveScenario saves the video memory for the tests of the screen package
func (u *ui) saveScenario() {
	u.chooseFolder(u.win, func(folder string) {
		u.withMachine(func(a *izapple2.Apple2) {
			err := screen.AddScenario(a.GetVideoSource(), folder+"/")
			fyne.Do(func() {
				if err != nil {
					u.showError("The video memory can't be saved", err)
				} else {
					u.showMessage("Video memory saved in " + folder)
				}
			})
		})
	})
}
