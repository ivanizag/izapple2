package storage

import (
	"errors"
	"fmt"
	"math/rand"
)

// ErrNotDiskette is the error for the files that are not a diskette
var ErrNotDiskette = errors.New("diskette format not supported")

// Diskette represents a diskette and it's RW mechanism
type Diskette interface {
	PowerOn(cycle uint64)
	PowerOff(cycle uint64)
	Read(quarterTrack int, cycle uint64) uint8
	Write(quarterTrack int, value uint8, cycle uint64)
	Is13Sectors() bool

	// IsWriteProtected is what the drive tells the software. The diskettes
	// that can't be saved are not protected, the writes are kept in memory.
	IsWriteProtected() bool

	// StoresChanges returns whether what is written is saved, on the image or
	// on an overlay
	StoresChanges() bool

	// Commit stores what has been written and is still only in memory
	Commit()
}

// warnNotStored tells the user that the changes to a diskette will be lost
func warnNotStored(filename string) {
	fmt.Printf("Warning: the changes to %v can't be saved, they are only in memory and will be lost\n", filename)
}

// SetRandomSource sets the source of the random bits a drive reads where a
// diskette has no flux, for the formats that have them. With nil, the global
// source of math/rand is used.
func SetRandomSource(d Diskette, random *rand.Rand) {
	if r, ok := d.(interface{ setRandomSource(*rand.Rand) }); ok {
		r.setRandomSource(random)
	}
}

// randomIntn returns rand.Intn(n) from random, or from the global source if nil
func randomIntn(random *rand.Rand, n int) int {
	if random == nil {
		return rand.Intn(n)
	}
	return random.Intn(n)
}

// IsDiskette returns true if the files looks like a 5 1/4 diskette
func IsDiskette(data []byte) bool {
	return isFileNib(data) || isFileDsk(data) || isFileWoz(data)
}

/*
MakeDiskette returns a Diskette by detecting the format.

With an overlayFilename, the changes the software writes are kept in that file
and the image loaded is never modified. It also makes writable the diskettes
that could not be written otherwise, the ones loaded from a compressed file, an
URL or the embedded resources. An empty overlayFilename writes the changes back
to the image, which only works for the DSK, PO and WOZ files on disk.
*/
func MakeDiskette(data []byte, filename string, writeable bool, overlayFilename string) (Diskette, error) {
	if isFileD13(data) {
		return nil, errors.New("files with .d13 format are not supported for 13 sectors disk, use .nib or .woz")
	}

	if isFileNib(data) {
		var d disketteNib
		d.nib = newFileNib(data)
		d.nib.filename = filename
		return &d, nil
	}

	if isFileDsk(data) {
		var overlay *overlay
		if overlayFilename != "" {
			// Only now is it worth identifying the image, which means reading
			// all of it. The checksum is of the image as it was loaded, before
			// anything saved before is put back on top of it.
			var err error
			overlay, err = openOverlay(overlayFilename, bytesPerTrack, numberOfTracks,
				checksumOfBytes(data))
			if err != nil {
				return nil, err
			}
			if err := overlay.applyTo(data); err != nil {
				return nil, err
			}
		}

		var d disketteNibWritable
		d.nib = newFileDsk(data, filename)
		d.nib.overlay = overlay
		d.nib.supportsWrite = overlay != nil || (d.nib.supportsWrite && writeable)
		return &d, nil
	}

	if isFileWoz(data) {
		f, err := NewFileWoz(data)
		if err != nil {
			return nil, err
		}
		if err := f.PrepareWrite(filename, writeable, overlayFilename); err != nil {
			return nil, err
		}

		return newDisquetteWoz(f)
	}

	return nil, ErrNotDiskette
}
