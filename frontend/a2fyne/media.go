package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
	disks "github.com/ivanizag/izapple2/storage"
)

/*
The disks and tapes. A file can be:

- inserted on a drive while the machine runs, for the diskettes.
- booted: the machine is turned off and on with it, also for the hard disks.
- put on the tape player, for the WAV files.
*/

const (
	internalPrefix = "<internal>/"
	tapeExtension  = ".wav"
	configFilter   = ".cfg"
)

var (
	diskExtensions = []string{".dsk", ".do", ".po", ".nib", ".woz", ".2mg", ".hdv", ".img", ".zip", ".gz"}
	bootExtensions = append(slices.Clone(diskExtensions), tapeExtension)
	romExtensions  = []string{".rom", ".bin"}
)

// mediaTitle returns the name of a file without the path, to show it
func mediaTitle(name string) string {
	name = strings.TrimPrefix(name, internalPrefix)
	if i := strings.LastIndexAny(name, "/\\"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func isTape(name string) bool {
	return strings.EqualFold(filepath.Ext(name), tapeExtension)
}

// File dialogs

// chooseFile asks for a file that exists, and calls chosen with its path
func (u *ui) chooseFile(win fyne.Window, title string, extensions []string, chosen func(path string)) {
	d := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
		if err != nil {
			u.showError("The file can't be opened", err)
			return
		}
		if file == nil {
			return // Canceled
		}
		file.Close()
		path := file.URI().Path()
		u.prefs.setFolder(filepath.Dir(path))
		chosen(path)
	}, win)
	d.SetTitleText(title)
	if extensions != nil {
		d.SetFilter(storage.NewExtensionFileFilter(extensions))
	}
	u.showFileDialog(d, win)
}

// chooseNewFile asks for a file to write
func (u *ui) chooseNewFile(win fyne.Window, title string, name string, chosen func(path string)) {
	d := dialog.NewFileSave(func(file fyne.URIWriteCloser, err error) {
		if err != nil {
			u.showError("The file can't be saved", err)
			return
		}
		if file == nil {
			return // Canceled
		}
		file.Close()
		path := file.URI().Path()
		u.prefs.setFolder(filepath.Dir(path))
		chosen(path)
	}, win)
	d.SetTitleText(title)
	d.SetFileName(name)
	u.showFileDialog(d, win)
}

func (u *ui) chooseFolder(win fyne.Window, chosen func(path string)) {
	u.showFileDialog(dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
		if err == nil && folder != nil {
			chosen(folder.Path())
		}
	}, win), win)
}

func (u *ui) showFileDialog(d *dialog.FileDialog, win fyne.Window) {
	if folder := u.prefs.folder(); isFolder(folder) {
		if location, err := storage.ListerForURI(storage.NewFileURI(folder)); err == nil {
			d.SetLocation(location)
		}
	}
	if win == u.win {
		u.trackDialog(d)
	} else {
		d.SetOnClosed(u.focusScreen)
	}
	d.Show()
	size := win.Canvas().Size()
	d.Resize(fyne.NewSize(min(size.Width*0.9, 900), min(size.Height*0.9, 640)))
}

// Drives

// insert loads a diskette on a drive of the running machine, numbered as in the
// status
func (u *ui) insert(drive int, path string) {
	m, s := u.machine, u.status
	if m == nil || s == nil || drive >= len(s.drives) {
		return
	}
	info := s.drives[drive]
	u.showMessage(fmt.Sprintf("Loading %s in %s...", mediaTitle(path), info.Label))

	done := func(err error) {
		if err != nil {
			u.showMessage("")
			u.insertFailed(path, err)
			return
		}
		setSlotParam(m.settings, info.Slot, fmt.Sprintf("disk%v", info.Drive), path)
		u.mediaUsed(path)
		u.showMessage(fmt.Sprintf("%s is in %s", mediaTitle(path), info.Label))
	}
	load := func() {
		insert, err := m.a.PrepareDisk(drive, path)
		if err != nil {
			fyne.Do(func() { done(err) })
			return
		}
		m.do(func() {
			err := insert()
			fyne.Do(func() { done(err) })
		})
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		// The machine and the window go on while the network answers
		u.showMessage("Loading " + mediaTitle(path) + "...")
		go load()
	} else {
		load()
	}
}

// insertFailed tells why a file can't be inserted. The hard disks can't go in a
// diskette drive, the machine needs another card for them and it offers to boot
// them.
func (u *ui) insertFailed(path string, err error) {
	if !errors.Is(err, disks.ErrNotDiskette) {
		u.forgetMissing(path, err)
		u.showError(mediaTitle(path)+" can't be inserted", err)
		return
	}
	u.messageUntil = time.Time{} // It is not loading anymore
	u.showConfirm("Not a diskette",
		fmt.Sprintf("%s can't go in a diskette drive: %v.\n\nIf it is a hard disk or a 3.5\" disk the machine can be "+
			"restarted with it on a SmartPort card.", mediaTitle(path), err),
		"Restart with it", func() { u.boot(path) })
}

// forgetMissing removes from the recent files the ones that are not there
func (u *ui) forgetMissing(path string, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		u.prefs.removeRecent(path)
		u.refreshMenus()
	}
}

func (u *ui) eject(drive int) {
	m, s := u.machine, u.status
	if m == nil || s == nil || drive >= len(s.drives) {
		return
	}
	info := s.drives[drive]
	m.do(func() {
		if m.a.EjectDisk(drive) != nil {
			return
		}
		fyne.Do(func() {
			setSlotParam(m.settings, info.Slot, fmt.Sprintf("disk%v", info.Drive), "")
			u.saveLastMachine()
			u.refreshMenus()
			u.showMessage(info.Label + " is empty")
		})
	})
}

func (u *ui) insertDialog(drive int) {
	u.chooseFile(u.win, "Insert a diskette", diskExtensions, func(path string) { u.insert(drive, path) })
}

// mediaUsed remembers a file used
func (u *ui) mediaUsed(path string) {
	if !strings.HasPrefix(path, internalPrefix) {
		u.prefs.addRecent(path)
	}
	u.saveLastMachine()
	u.refreshMenus()
}

// Tape

func (u *ui) loadTape(path string) {
	m := u.machine
	if m == nil {
		return
	}
	go func() {
		// The machine goes on while the file is loaded
		insert, err := m.a.PrepareTape(path)
		if err != nil {
			fyne.Do(func() {
				u.forgetMissing(path, err)
				u.showError("The tape can't be loaded", err)
			})
			return
		}
		m.do(func() {
			insert()
			fyne.Do(func() {
				m.settings["tape"] = path
				u.mediaUsed(path)
				u.showMessage("Tape ready. Type LOAD, the tape plays by itself")
			})
		})
	}()
}

func (u *ui) tapeDialog() {
	u.chooseFile(u.win, "Load a tape", []string{tapeExtension}, u.loadTape)
}

func (u *ui) ejectTape() {
	if u.machine != nil {
		u.machine.settings["tape"] = "none"
		u.withMachine((*izapple2.Apple2).EjectTape)
		u.saveLastMachine()
	}
}

func (u *ui) rewindTape() {
	u.withMachine((*izapple2.Apple2).RewindTape)
}

// Boot

// boot turns the machine off and on with the files given
func (u *ui) boot(paths ...string) {
	settings := u.currentSettings()
	if settings == nil {
		var err error
		settings, err = izapple2.GetModelConfiguration(defaultModel)
		if err != nil {
			u.showError("There is no machine to boot", err)
			return
		}
	}

	u.showMessage("Reading " + mediaTitle(paths[0]) + "...")
	go func() {
		// The files are read to know what they are, and can be on the network
		err := prepareBoot(settings, paths)
		fyne.Do(func() {
			if err != nil {
				if len(paths) == 1 {
					u.forgetMissing(paths[0], err)
				}
				u.showError(mediaTitle(paths[0])+" can't be booted", err)
				return
			}
			u.startThen(settings, func(err error) {
				if err != nil {
					u.showError(mediaTitle(paths[0])+" can't be booted", err)
					return
				}
				for _, path := range paths {
					u.mediaUsed(path)
				}
			})
		})
	}()
}

// hasBlockDevices returns whether a card has hard disks or 3.5" ones, on the
// parameters image1, image2...
func hasBlockDevices(card string) bool {
	return slices.Contains([]string{"smartport", "prodosblock", "liron", "iicdisk"}, card)
}

// prepareBoot changes the settings to boot the files given. The machine boots
// from the highest slot with a disk, so the hard disk that could be in slot 7
// has to go to boot from a diskette.
func prepareBoot(settings map[string]string, paths []string) error {
	for _, path := range paths {
		if _, _, err := izapple2.LoadResource(path); err != nil {
			return err
		}
	}

	hasDisk := slices.ContainsFunc(paths, func(path string) bool { return !isTape(path) })
	if hasDisk && !slices.ContainsFunc(paths, func(path string) bool {
		return !isTape(path) && !izapple2.IsDiskette(path)
	}) {
		card, _ := izapple2.ParseSlotConfiguration(settings["s7"])
		if hasBlockDevices(card) {
			settings["s7"] = izapple2.EmptySlot
		}
	}
	return izapple2.AddMediaToConfiguration(settings, paths)
}

// currentSettings returns a copy of the settings of the machine on, or of the
// last one that was. It returns nil if there has been none.
func (u *ui) currentSettings() map[string]string {
	if u.machine != nil {
		return maps.Clone(u.machine.settings)
	}
	return maps.Clone(u.lastSettings)
}

func (u *ui) bootDialog() {
	u.chooseFile(u.win, "Boot a disk", bootExtensions, func(path string) { u.boot(path) })
}

// urlDialog asks for the address of a disk
func (u *ui) urlDialog() {
	entry := widget.NewEntry()
	entry.SetPlaceHolder("https://...")
	entry.Validator = func(text string) error {
		if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
			return nil
		}
		return errors.New("it has to start with http:// or https://")
	}
	d := dialog.NewForm("Open a disk from the network", "Open", "Cancel",
		[]*widget.FormItem{widget.NewFormItem("Address", entry)}, func(ok bool) {
			if ok {
				u.openMedia(strings.TrimSpace(entry.Text))
			}
		}, u.win)
	d.Resize(fyne.NewSize(560, 180))
	u.showDialog(d)
	u.win.Canvas().Focus(entry)
}

// openMedia asks what to do with a file
func (u *ui) openMedia(path string) {
	if u.machine == nil || u.status == nil {
		u.boot(path)
		return
	}

	var d *dialog.CustomDialog
	option := func(label string, icon fyne.Resource, action func()) *widget.Button {
		button := widget.NewButtonWithIcon(label, icon, func() {
			d.Hide()
			action()
		})
		button.Alignment = widget.ButtonAlignLeading
		return button
	}

	options := container.NewVBox()
	if isTape(path) {
		options.Add(option("Put it on the tape player", iconTape, func() { u.loadTape(path) }))
	} else {
		for i, drive := range u.status.drives {
			label := fmt.Sprintf("Insert it in slot %v, drive %v", drive.Slot, drive.Drive)
			if drive.Media != "" {
				label += ", replacing " + shorten(mediaTitle(drive.Media), 32)
			}
			options.Add(option(label, iconFloppy, func() { u.insert(i, path) }))
		}
	}
	boot := option("Restart the machine with it", iconPower, func() { u.boot(path) })
	boot.Importance = widget.HighImportance
	options.Add(boot)

	d = dialog.NewCustom(shorten(mediaTitle(path), 60), "Cancel", options, u.win)
	d.Resize(fyne.NewSize(480, 0))
	u.showDialog(d)
}

func shorten(text string, size int) string {
	runes := []rune(text)
	if len(runes) <= size {
		return text
	}
	return string(runes[:size-1]) + "…"
}

// dropped receives the files dropped on the window. They go to the drive of the
// side panel they are dropped on, or the user is asked.
func (u *ui) dropped(position fyne.Position, files []fyne.URI) {
	if len(files) == 0 || u.win.Canvas().Overlays().Top() != nil {
		return
	}
	u.win.RequestFocus()

	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path()
	}
	path := paths[0]
	if isFolder(path) {
		u.showMessage("Folders can't be used as a disk")
		return
	}

	switch drive := u.sidebar.driveAt(position); {
	case strings.EqualFold(filepath.Ext(path), configFilter):
		u.openConfiguration(path)
	case drive >= 0 && !isTape(path) && len(paths) == 1:
		u.insert(drive, path)
	case len(paths) > 1:
		u.showConfirm("Restart with these files?", strings.Join(titles(paths), "\n"),
			"Restart", func() { u.boot(paths...) })
	default:
		u.openMedia(path)
	}
}

func titles(paths []string) []string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = mediaTitle(path)
	}
	return names
}

// typeFile types the content of a text file on the machine
func (u *ui) typeFile() {
	d := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
		if err != nil || file == nil {
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil {
			u.showError("The file can't be read", err)
			return
		}
		u.typeText(string(data))
	}, u.win)
	d.SetTitleText("Type a text file")
	u.showFileDialog(d, u.win)
}

// mediaMenu returns the menu with the ways to fill a drive
func (u *ui) mediaMenu(open func(path string)) []*fyne.MenuItem {
	builtIn := fyne.NewMenuItem("Built-in disks", nil)
	builtIn.ChildMenu = fyne.NewMenu("")
	for _, name := range izapple2.GetInternalMedia() {
		builtIn.ChildMenu.Items = append(builtIn.ChildMenu.Items,
			fyne.NewMenuItem(strings.TrimSuffix(mediaTitle(name), filepath.Ext(name)), func() { open(name) }))
	}

	recent := fyne.NewMenuItemWithIcon("Recent", theme.HistoryIcon(), nil)
	recent.ChildMenu = fyne.NewMenu("")
	for _, name := range u.prefs.recents() {
		recent.ChildMenu.Items = append(recent.ChildMenu.Items,
			fyne.NewMenuItem(shorten(mediaTitle(name), 60), func() { open(name) }))
	}
	if len(recent.ChildMenu.Items) == 0 {
		recent.ChildMenu = nil
		recent.Disabled = true
	}
	return []*fyne.MenuItem{recent, builtIn}
}
