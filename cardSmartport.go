package izapple2

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ivanizag/izapple2/storage"
)

/*
To implement a hard drive we just have to support boot from #PR7 and the PRODOS expectations.

See:
	Beneath Prodos, section 6-6, 7-13 and 5-8. (http://www.apple-iigs.info/doc/fichiers/beneathprodos.pdf)
	Apple IIc Technical Reference, 2nd Edition. Chapter 8. https://ia800207.us.archive.org/19/items/AppleIIcTechnicalReference2ndEd/Apple%20IIc%20Technical%20Reference%202nd%20ed.pdf
	https://prodos8.com/docs/technote/21/
	https://prodos8.com/docs/technote/20/


*/

// CardSmartPort represents a SmartPort card
type CardSmartPort struct {
	cardBase
	devices               []smartPortDevice
	hardDiskBlocks        uint32 // Of the unit of the last ProDOS call
	proDOSBlockDeviceType uint8  // 0 for SmartPort, non zero or ff for ProDOS

	mliParams uint16
	trace     bool
}

func newCardSmartPortStorageBuilder() *cardBuilder {
	return &cardBuilder{
		name:        "SmartPort",
		description: "SmartPort interface card",
		defaultParams: &[]paramSpec{
			{"image1", "Disk image for unit 1", ""},
			{"image2", "Disk image for unit 2", ""},
			{"image3", "Disk image for unit 3", ""},
			{"image4", "Disk image for unit 4", ""},
			{"image5", "Disk image for unit 5", ""},
			{"image6", "Disk image for unit 6", ""},
			{"image7", "Disk image for unit 7", ""},
			{"image8", "Disk image for unit 8", ""},
			{"tracesp", "Trace SmartPort calls", "false"},
			{"tracehd", "Trace image accesses", "false"},
			saveDirParamSpec,
		},
		buildFunc: func(params map[string]string) (Card, error) {
			var c CardSmartPort
			c.trace = paramsGetBool(params, "tracesp")
			traceHD := paramsGetBool(params, "tracehd")
			saveDirectory := paramsGetSaveDir(params)
			for i := 1; i <= 8; i++ {
				image := applyDiskAliases(paramsGetPath(params, "image"+strconv.Itoa(i)))
				if image != "" {
					err := c.LoadImage(image, traceHD, saveDirectory)
					if err != nil {
						return nil, err
					}
				}
			}
			return &c, nil
		},
	}
}

func newCardProDOSBlockStorageBuilder() *cardBuilder {
	return &cardBuilder{
		name:        "ProDOS",
		description: "ProDOS block device interface card",
		defaultParams: &[]paramSpec{
			{"image1", "Disk image for unit 1", ""},
			{"image2", "Disk image for unit 2", ""},
			{"tracehd", "Trace image accesses", "false"},
			saveDirParamSpec,
		},
		buildFunc: func(params map[string]string) (Card, error) {
			var c CardSmartPort
			traceHD := paramsGetBool(params, "tracehd")
			saveDirectory := paramsGetSaveDir(params)
			for i := 1; i <= 8; i++ {
				image := applyDiskAliases(paramsGetPath(params, "image"+strconv.Itoa(i)))
				if image != "" {
					err := c.LoadImage(image, traceHD, saveDirectory)
					if err != nil {
						return nil, err
					}
				}
			}
			c.proDOSBlockDeviceType = 0x01 // Generic ProDOS ID
			return &c, nil
		},
	}
}

func newCardSmartPortFujinetBuilder() *cardBuilder {
	return &cardBuilder{
		name:        "Fujinet",
		description: "SmartPort interface card hosting the Fujinet",
		defaultParams: &[]paramSpec{
			{"tracesp", "Trace SmartPort calls", "false"},
			{"tracenet", "Trace on the network device", "false"},
			{"traceclock", "Trace on the clock device", "false"},
		},
		buildFunc: func(params map[string]string) (Card, error) {
			var c CardSmartPort
			c.trace = paramsGetBool(params, "tracesp")

			net := NewSmartPortFujinetNetwork()
			net.trace = paramsGetBool(params, "tracenet")
			c.AddDevice(net)

			clock := NewSmartPortFujinetClock(func() time.Time { return c.a.Now() })
			clock.trace = paramsGetBool(params, "traceclock")
			c.AddDevice(clock)

			return &c, nil
		},
	}
}

// GetInfo returns smartPort info
func (c *CardSmartPort) GetInfo() map[string]string {
	info := make(map[string]string)
	info["trace"] = strconv.FormatBool(c.trace)
	for i, device := range c.devices {
		key := fmt.Sprintf("unit %v", i+1)
		switch d := device.(type) {
		case *SmartPortHardDisk:
			info[key] = d.filename
			info[key+" size"] = fmt.Sprintf("%v KB", d.disk.GetSizeInBlocks()/2)
			info[key+" read only"] = strconv.FormatBool(d.disk.IsReadOnly())
		case *SmartPortFujinetNetwork:
			info[key] = "Fujinet network"
		case *SmartPortFujinetClock:
			info[key] = "Fujinet clock"
		}
	}
	return info
}

// LoadImage loads a disk image. An empty saveDirectory writes the changes back
// to the image.
func (c *CardSmartPort) LoadImage(filename string, trace bool, saveDirectory string) error {
	device, err := NewSmartPortHardDisk(filename, saveDirectory)
	if err == nil {
		device.trace = trace
		c.devices = append(c.devices, device)
	}
	return err
}

// LoadImage loads a disk image
func (c *CardSmartPort) AddDevice(device smartPortDevice) {
	c.devices = append(c.devices, device)
}

// hardDiskCount returns how many of the devices are disks
func (c *CardSmartPort) hardDiskCount() int {
	count := 0
	for _, device := range c.devices {
		if _, ok := device.(*SmartPortHardDisk); ok {
			count++
		}
	}
	return count
}

// proDOSStatus answers the ProDOS STATUS call, with the size of the unit ready
// for the driver to return it
func (c *CardSmartPort) proDOSStatus(unit uint8) uint8 {
	c.hardDiskBlocks = 0
	if int(unit) > len(c.devices) {
		return smartPortErrorNoDevice
	}
	if hd, ok := c.devices[unit-1].(*SmartPortHardDisk); ok {
		// The size is given in 16 bits
		c.hardDiskBlocks = min(hd.disk.GetSizeInBlocks(), 0xffff)
	}
	return smartPortNoError
}

func (c *CardSmartPort) assign(a *Apple2, slot int) {
	c.loadRom(buildHardDiskRom(slot, c.proDOSBlockDeviceType, c.hardDiskCount()), cardRomSimple)

	c.addCardSoftSwitchR(0, func() uint8 {
		// Prodos entry point
		command := a.mmu.Peek(0x42)
		// ProDOS gives the unit as DSSS0000, D is the drive and SSS the slot
		unit := a.mmu.Peek(0x43)>>7 + 1

		// Generate Smarport compatible params
		var params []uint8
		if command == smartPortCommandStatus {
			result := c.proDOSStatus(unit)
			if c.trace {
				fmt.Printf("[CardSmartPort] ProDOS status of unit %v on slot %v => result %s.\n",
					unit, c.slot, smartPortErrorMessage(result))
			}
			return result
		} else if command == smartPortCommandReadBlock || command == smartPortCommandWriteBlock {
			params = []uint8{
				3, // 3args
				unit,
				a.mmu.Peek(0x44), a.mmu.Peek(0x45), // data address
				a.mmu.Peek(0x46), a.mmu.Peek(0x47), 0, // block number
			}
		} else {
			return smartPortBadCommand
		}

		return c.execFromMemory(command, params)
	}, "SMARTPORTPRODOSCOMMAND")

	c.addCardSoftSwitchR(1, func() uint8 {
		// Blocks available, low byte
		return uint8(c.hardDiskBlocks)
	}, "HDBLOCKSLO")
	c.addCardSoftSwitchR(2, func() uint8 {
		// Blocks available, high byte
		return uint8(c.hardDiskBlocks >> 8)
	}, "HDBLOCKHI")

	c.addCardSoftSwitchR(3, func() uint8 {
		// Smart port entry point
		command := c.a.mmu.Peek(c.mliParams + 1)
		paramsAddress := uint16(c.a.mmu.Peek(c.mliParams+2)) + uint16(c.a.mmu.Peek(c.mliParams+3))<<8

		params := make([]uint8, smartPortParamsMaxLength)
		for i := range params {
			params[i] = c.a.mmu.Peek(paramsAddress + uint16(i))
		}
		return c.execFromMemory(command, params)
	}, "SMARTPORTEXEC")

	c.addCardSoftSwitchW(4, func(value uint8) {
		c.mliParams = (c.mliParams & 0xff00) + uint16(value)
	}, "HDSMARTPORTLO")
	c.addCardSoftSwitchW(5, func(value uint8) {
		c.mliParams = (c.mliParams & 0x00ff) + (uint16(value) << 8)
	}, "HDSMARTPORTHI")

	c.cardBase.assign(a, slot)
}

// The longest parameter list, the one of READ and WRITE
const smartPortParamsMaxLength = 9

/*
execFromMemory runs a call made through the firmware of the card. The data
the call carries is taken from the memory of the Apple, and the data it
gives is stored there, on the buffer address of the parameter list.
*/
func (c *CardSmartPort) execFromMemory(command uint8, params []uint8) uint8 {
	call := newSmartPortCall(command, params, nil)
	buffer := call.param16(2)

	switch command {
	case smartPortCommandWriteBlock:
		call.data = c.peekData(buffer, int(storage.ProDosBlockSize))
	case smartPortCommandControl:
		// The control list has its length in the first two bytes
		call.data = c.peekData(buffer+2, int(c.a.mmu.peekWord(buffer)))
	case smartPortCommandWrite:
		call.data = c.peekData(buffer, int(call.param16(4)))
	}

	result, data := c.exec(call)

	// Byte by byte transfer to memory using the full Poke code path
	for i := range data {
		c.a.mmu.Poke(buffer+uint16(i), data[i])
	}
	return result
}

// peekData reads data from memory using the full Peek code path
func (c *CardSmartPort) peekData(address uint16, length int) []uint8 {
	data := make([]uint8, length)
	for i := range data {
		data[i] = c.a.mmu.Peek(address + uint16(i))
	}
	return data
}

func (c *CardSmartPort) exec(call *smartPortCall) (uint8, []uint8) {
	var result uint8
	var data []uint8
	unit := int(call.unit())

	if call.command == smartPortCommandStatus &&
		// Call to the host
		call.statusCode() == smartPortStatusCodeDevice {

		result, data = c.hostStatus()
	} else {
		if unit == 0 {
			unit = 1 // For unit 0(host) use the first device
		}

		if unit > len(c.devices) {
			result = smartPortErrorNoDevice
		} else {
			result, data = c.devices[unit-1].exec(call)
		}
	}

	if c.trace {
		fmt.Printf("[CardSmartPort] Command %v on slot %v => result %s.\n",
			call, c.slot, smartPortErrorMessage(result))
	}
	return result, data
}

func (c *CardSmartPort) hostStatus() (uint8, []uint8) {
	if c.trace {
		fmt.Printf("[CardSmartPort] Host status.\n")
	}

	// See http://www.1000bit.it/support/manuali/apple/technotes/smpt/tn.smpt.2.html
	return smartPortNoError, []uint8{
		uint8(len(c.devices)),
		0xff, // No interrupt
		0x00,
		0x00, // Unknown manufacturer
		0x01,
		0x00, // Version 1.0 final
		0x00,
		0x00, // Reserved
	}
}

func buildHardDiskRom(slot int, proDOSBlockDeviceType uint8, disks int) []uint8 {
	data := make([]uint8, 256)
	ssBase := 0x80 + uint8(slot<<4)

	copy(data, []uint8{
		// Preamble bytes to comply with the expectation in $Cn01, 3, 5 and 7
		0xa9, 0x20, // LDA #$20
		0xa9, 0x00, // LDA #$00
		0xa9, 0x03, // LDA #$03
		0xa9, proDOSBlockDeviceType, // LDA #$xx
		0xd0, 0x36, // BNE bootcode, there is no space for a jmp
	})

	if proDOSBlockDeviceType == 0 {
		data[0x08] = 0xf0 // BEQ bootcode, the last LDA has set the zero flag
	}

	if slot == 7 {
		// It should be 0 for SmartPort, but with 0 it's not bootable with the II+ ROM
		// See http://www.1000bit.it/support/manuali/apple/technotes/udsk/tn.udsk.2.html
		data[0x07] = 0x3c
		data[0x08] = 0xd0 // BNE bootcode
	}

	copy(data[0x0a:], []uint8{
		// Entrypoints and SmartPort body it has to be in $Cx0a
		0x4c, 0x80, 0xc0 + uint8(slot), // JMP $cs80 ; Prodos Entrypoint

		// 3 bytes later, smartPort entrypoint. Uses the ProDos MLI calling convention
		0x68,                   // PLA
		0x8d, ssBase + 4, 0xc0, // STA $c0n4 ; Softswitch 4, store LO(cmdBlock)
		0xa8,                   // TAY ; We will need it later
		0x68,                   // PLA
		0x8d, ssBase + 5, 0xc0, // STA $c0n5 ; Softswitch 5, store HI(cmdBlock)
		0x48,       // PHA
		0x98,       // TYA
		0x18,       // CLC
		0x69, 0x03, // ADC #$03 ; Fix return address past the cmdblock
		0x48,                   // PHA
		0xad, ssBase + 3, 0xc0, // LDA $C0n3 ; Softswitch 3, execute command. Error code in reg A.
		0x18,       // CLC ; Clear carry for no errors.
		0xF0, 0x01, // BEQ $01 ; Skips the SEC if reg A is zero
		0x38, // SEC ; Set carry on errors
		0x60, // RTS
	})

	copy(data[0x40:], []uint8{
		// Boot code: SS will load block 0 in address $0800. The jump there.
		// Note: after execution the first block expects $42 to $47 to have
		// valid values to read block 0. At least Total Replay expects that.
		0xa9, 0x01, // LDA·#$01
		0x85, 0x42, // STA $42 ; Command READ(1)
		0xa9, 0x00, // LDA·#$00
		0x85, 0x43, // STA $43 ; Unit 0
		0x85, 0x44, // STA $44 ; Dest LO($0800)
		0x85, 0x46, // STA $46 ; Block LO(0)
		0x85, 0x47, // STA $47 ; Block HI(0)
		0xa9, 0x08, // LDA·#$08
		0x85, 0x45, // STA $45 ; Dest HI($0800)

		0xad, ssBase, 0xc0, // LDA $C0n1 ;Call to softswitch 0.
		0xd0, 0x05, // BNE nodisk
		0xa2, uint8(slot << 4), // LDX $s7 ; Slot on hign nibble of X
		0x4c, 0x01, 0x08, // JMP $801 ; Jump to loaded boot sector

		// nodisk: if the autostart ROM is looking for a disk, on $00 and $01
		// there is the address of this slot. Let it go on with the next one.
		0xa5, 0x00, // LDA $00
		0xd0, 0x09, // BNE basic
		0xa5, 0x01, // LDA $01
		0xc9, 0xc0 + uint8(slot), // CMP #$Cs
		0xd0, 0x03, // BNE basic
		0x4c, 0xba, 0xfa, // JMP $FABA ; SLOOP on the monitor
		0x4c, 0x00, 0xe0, // basic: JMP $E000
	})

	// Prodos entrypoint body
	copy(data[0x80:], []uint8{
		0xad, ssBase + 0, 0xc0, // LDA $C0n0 ; Softswitch 0, execute command. Error code in reg A.
		0x48,                   // PHA
		0xae, ssBase + 1, 0xc0, // LDX $C0n1 ; Softswitch 1, LO(Blocks), STATUS needs that in reg X.
		0xac, ssBase + 2, 0xc0, // LDY $C0n2 ; Softswitch 2, HI(Blocks). STATUS needs that in reg Y.
		0x18,       // CLC ; Clear carry for no errors.
		0x68,       // PLA ; Sets Z if no error
		0xF0, 0x01, // BEQ $01 ; Skips the SEC if reg A is zero
		0x38, // SEC ; Set carry on errors
		0x60, // RTS
	})

	data[0xfc] = 0
	data[0xfd] = 0
	data[0xfe] = 3 // Status and Read. No write, no format. Single volume
	if disks > 1 {
		data[0xfe] |= 1 << 4 // Two volumes, all that ProDOS can use on a slot
	}
	data[0xff] = 0x0a // Driver entry point  // Must be $0a

	return data
}

func (c *CardSmartPort) smartPortDevices() []smartPortDevice {
	return c.devices
}
