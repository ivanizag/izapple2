package izapple2

import (
	"fmt"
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
// order SendLoadDisk() addresses them. The frontends use it to show where a
// dragged file can be dropped and what each drive has inserted.
func (a *Apple2) GetRemovableMediaDrives() []DriveInfo {
	drives := make([]DriveInfo, len(a.removableMediaDrives))
	for i, d := range a.removableMediaDrives {
		spinning, track := d.activity()
		drives[i] = DriveInfo{
			Label:    d.label,
			Media:    d.drive.getMediaName(),
			Slot:     d.slot,
			Drive:    d.number,
			Spinning: spinning,
			Track:    track,
		}
	}
	return drives
}
