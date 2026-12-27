package izapple2

import (
	"fmt"
	"os"
	"sync/atomic"
)

/*
The removable media drives are the drives a file can be loaded on while the
emulation runs, by command or by dragging a file on the window. They are
registered by the cards that own them, in the order the frontends and the
CommandLoadDisk command use to address them.
*/

// mediaName is the name of the media loaded on a removable media drive. It is
// written by the emulation goroutine when a file is inserted, and read by the
// frontends to show what each drive has, hence the atomic access.
type mediaName struct {
	value atomic.Value
}

func (m *mediaName) set(name string) {
	m.value.Store(name)
}

func (m *mediaName) get() string {
	name, _ := m.value.Load().(string)
	return name
}

// removableMediaDrive is a drive registered as a target for the files loaded
// while the emulation runs
type removableMediaDrive struct {
	label    string // Slot and drive number, for example "S6D1"
	slot     int
	number   int // Position of the drive on its card, starting with 1
	drive    drive
	activity driveActivity
}

// driveActivity returns whether the drive is turning and the track its head is
// on
type driveActivity func() (spinning bool, track float64)

func (a *Apple2) registerRemovableMediaDrive(d drive, slot int, number int, activity driveActivity) {
	a.removableMediaDrives = append(a.removableMediaDrives, removableMediaDrive{
		label:    fmt.Sprintf("S%vD%v", slot, number),
		slot:     slot,
		number:   number,
		drive:    d,
		activity: activity,
	})
}

// DriveInfo describes a removable media drive as seen from outside
type DriveInfo struct {
	Label string // Slot and drive number, for example "S6D1"
	Media string // Name of the media inserted, empty when the drive is empty

	Slot     int
	Drive    int     // Position of the drive on its card, starting with 1
	Spinning bool    // Whether the drive is in use
	Track    float64 // Track the head is on
}

// GetRemovableMediaDrives returns the drives a file can be loaded on, in the
// order SendLoadDisk() addresses them, and what they are doing. To be called
// only from the emulation goroutine.
func (a *Apple2) GetRemovableMediaDrives() []DriveInfo {
	drives := a.GetRemovableMedia()
	for i, d := range a.removableMediaDrives {
		drives[i].Spinning, drives[i].Track = d.activity()
	}
	return drives
}

// GetRemovableMedia is GetRemovableMediaDrives without what the drives are doing.
// It can be called from any goroutine. The frontends use it to show where a
// dragged file can be dropped and what each drive has inserted.
func (a *Apple2) GetRemovableMedia() []DriveInfo {
	drives := make([]DriveInfo, len(a.removableMediaDrives))
	for i, d := range a.removableMediaDrives {
		drives[i] = DriveInfo{
			Label: d.label,
			Media: d.drive.getMediaName(),
			Slot:  d.slot,
			Drive: d.number,
		}
	}
	return drives
}

// FlushDisks stores on the disks what has been written and is still only in
// memory. The drives do it when the software turns them off, this is for the
// machines stopped before that. To be called only from the emulation goroutine.
func (a *Apple2) FlushDisks() {
	for _, d := range a.removableMediaDrives {
		d.drive.flush()
	}
}

/*
PrepareDisk gets a disk ready to be inserted and returns the function to insert
it. The network is only used on the call to PrepareDisk, that can be done on any
goroutine to not stop the emulation. The function returned has to be called on
the emulation one, as LoadDisk.
*/
func (a *Apple2) PrepareDisk(unit int, path string) (insert func() error, err error) {
	if !isHTTPResource(path) {
		return func() error { return a.changeDisk(unit, path) }, nil
	}

	r, err := loadResource(path)
	if err != nil {
		return nil, err
	}
	return func() error {
		d, err := a.driveFor(unit, path)
		if err != nil {
			return err
		}
		return d.insertData(path, r)
	}, nil
}

func (a *Apple2) changeDisk(unit int, path string) error {
	d, err := a.driveFor(unit, path)
	if err != nil {
		return err
	}
	d.flush() // It could be the same file that is going to be loaded
	return d.insertDiskette(path)
}

// driveFor returns the drive to insert a file on, or an error if it can't be
// there because another drive has it
func (a *Apple2) driveFor(unit int, path string) (drive, error) {
	if unit < 0 || unit >= len(a.removableMediaDrives) {
		return nil, fmt.Errorf("unit %v not defined", unit)
	}
	d := a.removableMediaDrives[unit]
	for _, use := range a.writableMedia() {
		if use.label != d.label && isSameFile(use.path, path) {
			return nil, sharedMediaError(path, use.label)
		}
	}
	return d.drive, nil
}

// smartPortHolder is a card with SmartPort devices, that can be disks
type smartPortHolder interface {
	smartPortDevices() []smartPortDevice
}

// mediaUse is a file that a drive writes to
type mediaUse struct {
	label string
	path  string
}

// writableMedia returns the files where what the software writes is saved
func (a *Apple2) writableMedia() []mediaUse {
	var uses []mediaUse
	for _, d := range a.removableMediaDrives {
		if name := d.drive.getMediaName(); name != "" && d.drive.storesChanges() {
			uses = append(uses, mediaUse{d.label, name})
		}
	}
	for slot, card := range a.cards {
		holder, ok := card.(smartPortHolder)
		if !ok {
			continue
		}
		for i, device := range holder.smartPortDevices() {
			if hd, ok := device.(*SmartPortHardDisk); ok && !hd.disk.IsReadOnly() {
				uses = append(uses, mediaUse{fmt.Sprintf("S%v unit %v", slot, i+1), hd.filename})
			}
		}
	}
	return uses
}

// checkSharedMedia returns an error if two drives write to the same file. Each
// one would overwrite what the other saves, without knowing.
func (a *Apple2) checkSharedMedia() error {
	uses := a.writableMedia()
	for i, use := range uses {
		for _, other := range uses[:i] {
			if isSameFile(use.path, other.path) {
				return sharedMediaError(use.path, other.label)
			}
		}
	}
	return nil
}

func sharedMediaError(path string, label string) error {
	return fmt.Errorf("%s is already in %s, a disk can't be in two drives at the same time", path, label)
}

func isSameFile(a string, b string) bool {
	a, b = normalizeFilename(a), normalizeFilename(b)
	if a == b {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
