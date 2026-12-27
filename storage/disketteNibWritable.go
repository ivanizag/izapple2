package storage

/*
See:
	"Beneath Apple DOS" https://fabiensanglard.net/fd_proxy/prince_of_persia/Beneath%20Apple%20DOS.pdf
	https://github.com/TomHarte/CLK/wiki/Apple-GCR-disk-encoding
*/

type disketteNibWritable struct {
	nib      *fileNib
	position int
	powered  bool
	shifting bool // The next read is the latch shifting in a nibble

	// Needed to write back
	hasDirtyTrack bool
	dirtyTrack    int
}

func (d *disketteNibWritable) PowerOn(cycle uint64) {
	d.powered = true
}
func (d *disketteNibWritable) PowerOff(_ uint64) {
	d.powered = false
	d.Commit()
}

func (d *disketteNibWritable) Read(quarterTrack int, cycle uint64) uint8 {
	track := d.nib.track[quarterTrack/4]
	if !d.powered {
		// The disk is still, the latch keeps what it has
		return track[d.position]
	}
	if d.shifting {
		d.shifting = false
		return latchShifting(track[d.position])
	}
	value := track[d.position]
	d.position = (d.position + 1) % nibBytesPerTrack
	d.shifting = true
	return value
}

func (d *disketteNibWritable) Write(quarterTrack int, value uint8, _ uint64) {
	track := quarterTrack / 4

	if d.hasDirtyTrack && track != d.dirtyTrack {
		d.Commit()
	}

	d.shifting = false
	if !d.IsWriteProtected() {
		d.nib.track[track][d.position] = value
		d.hasDirtyTrack = true
		d.dirtyTrack = track
	}
	if d.powered { // the position can't change if the drive is off
		d.position = (d.position + 1) % nibBytesPerTrack
	}
}

// IsWriteProtected is true when the changes can't go back to the image and
// there is no overlay for them
func (d *disketteNibWritable) IsWriteProtected() bool {
	return !d.nib.supportsWrite
}

// Commit stores the track being written
func (d *disketteNibWritable) Commit() {
	if d.hasDirtyTrack {
		d.nib.saveTrack(d.dirtyTrack)
		d.hasDirtyTrack = false
	}
}

func (d *disketteNibWritable) Is13Sectors() bool {
	// It amy be 13 sectors but we don't know
	return false
}
