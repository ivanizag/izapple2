package izapple2

import (
	"fmt"

	"github.com/ivanizag/izapple2/storage"
)

/*
To implement a smartPort hard drive we have to support the smartPort commands.

See:
	Beneath Prodos, section 6-6, 7-13 and 5-8. (http://www.apple-iigs.info/doc/fichiers/beneathprodos.pdf)
	Apple IIc Technical Reference, 2nd Edition. Chapter 8. https://ia800207.us.archive.org/19/items/AppleIIcTechnicalReference2ndEd/Apple%20IIc%20Technical%20Reference%202nd%20ed.pdf

*/

// SmartPortHardDisk represents a hard disk
type SmartPortHardDisk struct {
	host     *CardSmartPort // For DMA
	filename string
	trace    bool
	disk     storage.BlockDisk
}

// NewSmartPortHardDisk creates a new hard disk with the smartPort interface.
// An empty saveDirectory writes the changes back to the image.
func NewSmartPortHardDisk(host *CardSmartPort, filename string, saveDirectory string) (*SmartPortHardDisk, error) {
	var d SmartPortHardDisk
	d.host = host
	d.filename = filename

	hd, err := LoadBlockDisk(filename, saveDirectory)
	if err != nil {
		return nil, err
	}
	d.disk = hd

	return &d, nil
}

func (d *SmartPortHardDisk) exec(call *smartPortCall) uint8 {
	var result uint8

	switch call.command {
	case smartPortCommandStatus:
		address := call.param16(2)
		result = d.status(call.statusCode(), address)

	case smartPortCommandReadBlock:
		address := call.param16(2)
		block := call.param24(4)
		result = d.readBlock(block, address)

	case smartPortCommandWriteBlock:
		address := call.param16(2)
		block := call.param24(4)
		result = d.writeBlock(block, address)

	default:
		// Prodos device command not supported
		result = smartPortErrorIO
	}

	if d.trace {
		fmt.Printf("[SmartPortHardDisk] Command %v, return %s \n",
			call, smartPortErrorMessage(result))
	}

	return result
}

func (d *SmartPortHardDisk) readBlock(block uint32, dest uint16) uint8 {
	if d.trace {
		fmt.Printf("[SmartPortHardDisk] Read block %v into $%x.\n", block, dest)
	}

	data, err := d.disk.Read(block)
	if err != nil {
		return smartPortErrorIO
	}

	// Byte by byte transfer to memory using the full Poke code path
	for i := uint16(0); i < uint16(len(data)); i++ {
		d.host.a.mmu.Poke(dest+i, data[i])
	}

	return smartPortNoError
}

func (d *SmartPortHardDisk) writeBlock(block uint32, source uint16) uint8 {
	if d.trace {
		fmt.Printf("[SmartPortHardDisk] Write block %v from $%x.\n", block, source)
	}

	if d.disk.IsReadOnly() {
		return smartPortErrorWriteProtected
	}

	// Byte by byte transfer from memory using the full Peek code path
	buf := make([]uint8, storage.ProDosBlockSize)
	for i := uint16(0); i < uint16(len(buf)); i++ {
		buf[i] = d.host.a.mmu.Peek(source + i)
	}

	err := d.disk.Write(block, buf)
	if err != nil {
		return smartPortErrorIO
	}

	return smartPortNoError
}

func (d *SmartPortHardDisk) status(code uint8, dest uint16) uint8 {
	if d.trace {
		fmt.Printf("[SmartPortHardDisk] Status %v into $%x.\n", code, dest)
	}

	// See the Apple IIc Technical Reference, chapter 8, STATUS
	status := smartPortStatusCodeTypeBlock | smartPortStatusCodeTypeWrite |
		smartPortStatusCodeTypeRead | smartPortStatusCodeTypeOnline
	if d.disk.IsReadOnly() {
		status |= smartPortStatusCodeTypeProtected
	}
	blocks := d.disk.GetSizeInBlocks()
	deviceStatus := []uint8{status, uint8(blocks), uint8(blocks >> 8), uint8(blocks >> 16)}

	switch code {
	case smartPortStatusCodeDevice:
		d.host.a.mmu.pokeRange(dest, deviceStatus)

	case smartPortStatusCodeDeviceInfo:
		const name = "IZAPPLE2 DISK"
		d.host.a.mmu.pokeRange(dest, deviceStatus)
		d.host.a.mmu.pokeRange(dest+4, []uint8{uint8(len(name))})
		d.host.a.mmu.pokeRange(dest+5, []uint8(fmt.Sprintf("%-16s", name)))
		d.host.a.mmu.pokeRange(dest+21, []uint8{
			0x02,       // Type hard disk
			0x20,       // Subtype not removable
			0x00, 0x01, // Firmware version
		})

	default:
		return smartPortErrorBadControl
	}

	return smartPortNoError
}
