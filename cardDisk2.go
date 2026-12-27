package izapple2

import (
	"fmt"
	"math/rand"
	"strconv"

	"github.com/ivanizag/izapple2/storage"
)

/*
https://applesaucefdc.com/woz/reference2/

Good explanation of the softswitches and the phases:
http://yesterbits.com/media/pubs/AppleOrchard/articles/disk-ii-part-1-1983-apr.pdf

"IMW Floppy Disk I/O Controller info" (https://www.brutaldeluxe.fr/documentation/iwm/apple2_IWM_INFO_19840510.pdf)

"Understanfing the Apple II, chapter 9"

35 tracks, 16 sectors, 256 bytes
NIB: 35 tracks 6656 bytes, 232960 bytes

*/

// CardDisk2 is a DiskII interface card
type CardDisk2 struct {
	cardBase
	sectors13 bool

	selected int  // q5, Only 0 and 1 supported
	power    bool // q4
	// motorOffCycle is when the motor of the selected drive stops, after q4
	// was turned off. 0 when it is not stopping.
	motorOffCycle uint64
	drive         [2]cardDisk2Drive
	fastMode      bool

	dataLatch uint8
	q6        bool
	q7        bool

	trackTracer trackTracer
}

type drive interface {
	insertDiskette(path string) error
	// insertData inserts a disk already loaded from the path
	insertData(path string, r *resource) error
	ejectDiskette()
	getMediaName() string
	// storesChanges returns whether what is written to the disk is saved
	storesChanges() bool
	// flush stores what has been written and is still only in memory
	flush()
}

type cardDisk2Drive struct {
	card *CardDisk2

	// saveDirectory keeps the changes written to the diskette apart from the
	// image, when it is not empty. It comes from the savedir parameter of the
	// card and is kept here for the diskettes inserted later on.
	saveDirectory string

	name      mediaName
	diskette  storage.Diskette
	random    *rand.Rand // Given to the diskettes, the global source if nil
	phases    uint8      // q3, q2, q1 and q0 with q0 on the LSB. Magnets that are active on the stepper motor
	trackStep int        // Stepmotor for tracks position. 4 steps per track
}

func newCardDisk2Builder() *cardBuilder {
	return &cardBuilder{
		name:        "Disk II",
		description: "Disk II interface card",
		defaultParams: &[]paramSpec{
			{"disk1", "Diskette image for drive 1", ""},
			{"disk2", "Diskette image for drive 2", ""},
			{"tracktracer", "Trace how the disk head moves between tracks", "false"},
			{"fast", "Enable CPU burst when accessing the disk", "true"},
			{"sectors13", "Use 13 sectors per track ROM", "false"},
			saveDirParamSpec,
		},
		buildFunc: func(params map[string]string) (Card, error) {
			var c CardDisk2
			c.sectors13 = paramsGetBool(params, "sectors13")

			saveDirectory := paramsGetSaveDir(params)
			for i := range c.drive {
				c.drive[i].card = &c
				c.drive[i].saveDirectory = saveDirectory
			}

			disk1 := applyDiskAliases(paramsGetPath(params, "disk1"))
			if disk1 != "" {
				err := c.drive[0].insertDiskette(disk1)
				if err != nil {
					return nil, err
				}
				if c.drive[0].diskette.Is13Sectors() && !c.sectors13 {
					// Auto configure for 13 sectors per track
					c.sectors13 = true
				}
			}
			disk2 := applyDiskAliases(paramsGetPath(params, "disk2"))
			if disk2 != "" {
				err := c.drive[1].insertDiskette(disk2)
				if err != nil {
					return nil, err
				}
			}

			P5RomFile := "<internal>/Apple Disk II 16 Sector Interface Card ROM P5 - 341-0027.bin"
			if c.sectors13 {
				P5RomFile = "<internal>/Apple Disk II 13 Sector Interface Card ROM P5 - 341-0009.bin"
			}

			err := c.loadRomFromResource(P5RomFile, cardRomSimple)
			if err != nil {
				return nil, err
			}

			trackTracer := paramsGetBool(params, "tracktracer")
			if trackTracer {
				c.trackTracer = makeTrackTracerLogger()
			}
			c.fastMode = paramsGetBool(params, "fast")
			return &c, nil
		},
	}
}

// GetInfo returns smartPort info
func (c *CardDisk2) GetInfo() map[string]string {
	info := make(map[string]string)
	if c.sectors13 {
		info["rom"] = "13 sector"
	} else {
		info["rom"] = "16 sector"
	}
	info["power"] = strconv.FormatBool(c.power)

	info["D1 name"] = c.drive[0].name.get()
	info["D1 track"] = strconv.FormatFloat(float64(c.drive[0].trackStep)/4, 'f', 2, 64)

	info["D2 name"] = c.drive[1].name.get()
	info["D2 track"] = strconv.FormatFloat(float64(c.drive[1].trackStep)/4, 'f', 2, 64)
	return info
}

func (c *CardDisk2) reset() {
	// UtA2e 9-12, all switches forced to off
	drive := &c.drive[c.selected]
	drive.phases = 0      // q0, q1, q2, q3
	c.softSwitchQ4(false) // q4
	c.softSwitchQ5(0)     // q5
	c.q6 = false
	c.q7 = false
}

/*
disk2MotorOffCycles is how long the motor keeps turning after the drive is
turned off, about a second: the 556 timer of the controller holds it on. DOS
turns the drive off at the end of each access, and checks at the start of the
next whether the disk is still turning to skip the wait for it to come up to
speed. Without the delay, each sector DOS reads costs that wait.
*/
const disk2MotorOffCycles = uint64(1_020_484) // A second at 1.02 MHz

func (c *CardDisk2) setTrackTracer(tt trackTracer) {
	c.trackTracer = tt
}

func (c *CardDisk2) assign(a *Apple2, slot int) {
	for i := range c.drive {
		// The diskettes of the parameters are inserted before
		c.drive[i].random = a.random
		if c.drive[i].diskette != nil {
			storage.SetRandomSource(c.drive[i].diskette, a.random)
		}
		a.registerRemovableMediaDrive(&c.drive[i], slot, i+1, func() (bool, float64) {
			return c.isSpinning() && c.selected == i, float64(c.drive[i].trackStep) / 4
		})
	}

	// Q1, Q2, Q3 and Q4 phase control soft switches,
	for i := range uint8(4) {
		phase := i
		c.addCardSoftSwitchRW(phase<<1, func() uint8 {
			// Update magnets and position
			drive := &c.drive[c.selected]
			drive.phases &^= (1 << phase)
			drive.trackStep = moveDriveStepper(drive.phases, drive.trackStep)

			if c.trackTracer != nil {
				c.trackTracer.traceTrack(drive.trackStep, c.slot, c.selected)
			}

			return c.dataLatch // All even addresses return the last dataLatch
		}, fmt.Sprintf("PHASE%vOFF", phase))

		c.addCardSoftSwitchRW((phase<<1)+1, func() uint8 { // Update magnets and position
			drive := &c.drive[c.selected]
			drive.phases |= (1 << phase)
			drive.trackStep = moveDriveStepper(drive.phases, drive.trackStep)

			if c.trackTracer != nil {
				c.trackTracer.traceTrack(drive.trackStep, slot, c.selected)
			}

			return 0
		}, fmt.Sprintf("PHASE%vON", phase))
	}

	// Q4, power switch
	c.addCardSoftSwitchRW(0x8, func() uint8 {
		c.softSwitchQ4(false)
		return c.dataLatch
	}, "Q4DRIVEOFF")
	c.addCardSoftSwitchRW(0x9, func() uint8 {
		c.softSwitchQ4(true)
		return 0
	}, "Q4DRIVEON")

	// Q5, drive selecion
	c.addCardSoftSwitchRW(0xA, func() uint8 {
		c.softSwitchQ5(0)
		return c.dataLatch
	}, "Q5SELECT1")
	c.addCardSoftSwitchRW(0xB, func() uint8 {
		c.softSwitchQ5(1)
		return 0
	}, "Q5SELECT2")

	// Q6, Q7
	for i := uint8(0xC); i <= 0xF; i++ {
		iCopy := i
		c.addCardSoftSwitchR(iCopy, func() uint8 {
			return c.softSwitchQ6Q7(iCopy, 0)
		}, "Q6Q7")
		c.addCardSoftSwitchW(iCopy, func(value uint8) {
			c.softSwitchQ6Q7(iCopy, value)
		}, "Q6Q7")
	}

	a.registerTicker(c)
	c.cardBase.assign(a, slot)
}

// tick stops the motor when the delay after turning the drive off is over
func (c *CardDisk2) tick() uint64 {
	if c.motorOffCycle == 0 {
		return tickNever
	}
	if c.a.GetCycles() < c.motorOffCycle {
		return c.motorOffCycle
	}
	c.stopMotor()
	return tickNever
}

// isSpinning is whether the selected drive turns, on or still stopping
func (c *CardDisk2) isSpinning() bool {
	return c.power || c.motorOffCycle != 0
}

// stopMotor stops the selected drive
func (c *CardDisk2) stopMotor() {
	c.motorOffCycle = 0
	drive := &c.drive[c.selected]
	if drive.diskette != nil {
		drive.diskette.PowerOff(c.a.GetCycles())
	}
}

func (c *CardDisk2) softSwitchQ4(value bool) {
	if !value && c.power {
		// Turn off. The motor stops after the delay
		c.power = false
		if c.fastMode {
			c.a.ReleaseFastMode()
		}
		c.motorOffCycle = c.a.GetCycles() + disk2MotorOffCycles
		c.a.requestTickAt(c.motorOffCycle)
		// The software is done with the disk. Without waiting for the motor to
		// stop, whatever happens to the emulator now what was written is safe.
		c.drive[c.selected].flush()
	} else if value && !c.power {
		// Turn on
		spinning := c.isSpinning()
		c.power = true
		c.motorOffCycle = 0
		if c.fastMode {
			c.a.RequestFastMode()
		}
		drive := &c.drive[c.selected]
		if !spinning && drive.diskette != nil {
			drive.diskette.PowerOn(c.a.GetCycles())
		}
	}
}

func (c *CardDisk2) softSwitchQ5(selected int) {
	if c.isSpinning() && c.selected != selected {
		// Selected changed with power on, power goes to the other disk
		if c.drive[c.selected].diskette != nil {
			c.drive[c.selected].diskette.PowerOff(c.a.GetCycles())
		}
		if c.drive[selected].diskette != nil {
			c.drive[selected].diskette.PowerOn(c.a.GetCycles())
		}
	}

	c.selected = selected
}

// Q6: shift/load
// Q7: read/write

func (c *CardDisk2) softSwitchQ6Q7(index uint8, in uint8) uint8 {
	switch index {
	case 0xC: // Q6L
		c.q6 = false
	case 0xD: // Q6H
		c.q6 = true
	case 0xE: // Q7L
		c.q7 = false
	case 0xF: // Q7H
		c.q7 = true
	}

	c.processQ6Q7(in)
	if index&1 == 0 {
		// All even addresses return the last dataLatch
		return c.dataLatch
	}
	return 0
}

func (c *CardDisk2) processQ6Q7(in uint8) {
	d := &c.drive[c.selected]
	if d.diskette == nil {
		return
	}
	if !c.q6 { // shift
		if !c.q7 { // Q6L-Q7L: Read
			c.dataLatch = d.diskette.Read(d.trackStep, c.a.GetCycles())
		} else { // Q6L-Q7H: Write the dataLatch value to disk. Shift data out
			d.diskette.Write(d.trackStep, c.dataLatch, c.a.GetCycles())
		}
	} else { // load
		if !c.q7 { // Q6H-Q7L: Sense write protect / prewrite state
			// Bit 7 of the control status register means write protected
			c.dataLatch = 0
			if d.diskette.IsWriteProtected() {
				c.dataLatch = 0x80
			}
		} else { // Q6H-Q7H: Load data into the controller
			c.dataLatch = in
		}
	}

	/*
		if c.dataLatch >= 0x80 {
			fmt.Printf("Datalach: 0x%.2x in cycle %v\n", c.dataLatch, c.a.GetCycles())
		}
	*/
}

func (d *cardDisk2Drive) insertDiskette(name string) error {
	r, err := loadResource(name)
	if err != nil {
		return err
	}
	return d.insertData(name, r)
}

func (d *cardDisk2Drive) insertData(name string, r *resource) error {
	diskette, err := makeDiskette(r, name, d.saveDirectory)
	if err != nil {
		return err
	}
	d.setDiskette(diskette, name)
	return nil
}

// setDiskette replaces the diskette, that starts to turn if the drive does
func (d *cardDisk2Drive) setDiskette(diskette storage.Diskette, name string) {
	d.flush()
	if diskette != nil {
		storage.SetRandomSource(diskette, d.random)
	}
	d.name.set(name)
	d.diskette = diskette
	if diskette != nil && d.card.isSpinning() && d == &d.card.drive[d.card.selected] {
		diskette.PowerOn(d.card.a.GetCycles())
	}
}

func (d *cardDisk2Drive) ejectDiskette() {
	d.setDiskette(nil, "")
}

func (d *cardDisk2Drive) getMediaName() string {
	return d.name.get()
}

func (d *cardDisk2Drive) storesChanges() bool {
	return d.diskette != nil && d.diskette.StoresChanges()
}

func (d *cardDisk2Drive) flush() {
	if d.diskette != nil {
		d.diskette.Commit()
	}
}
