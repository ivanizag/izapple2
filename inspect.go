package izapple2

import (
	"fmt"
	"strings"

	"github.com/ivanizag/izapple2/screen"
)

/*
What a program driving the machine with RunCycles needs to look at it and to
change its media, the way a person at the keyboard would: the text on the
screen, the memory, and the diskettes. They must be called from the goroutine
that calls RunCycles, or while the machine is not running. With Run or Start,
use SendFunction to have them called.
*/

// ScreenText returns the text shown on the screen, in 40 or 80 columns or on
// a Videx card in slot 3 when it is the one shown, with a line per row.
// Inverse and flashing characters are returned as the normal ones.
func (a *Apple2) ScreenText() string {
	if a.video.GetCurrentVideoMode()&screen.VideoBaseMask == screen.VideoVidex {
		switch videx := a.cards[3].(type) {
		case *CardVidexVideoterm:
			return videx.getText()
		case *CardVidexUltraterm:
			return videx.getText()
		}
	}

	is80Columns := a.io.isSoftSwitchActive(ioFlag80Col)
	isSecondPage := a.io.isSoftSwitchActive(ioFlagSecondPage) && !a.mmu.store80Active
	isAltText := a.io.isSoftSwitchActive(ioFlagAltChar)
	return screen.RenderTextModeString(a.video, is80Columns, isSecondPage, isAltText, a.hasLowerCase, false)
}

// Peek returns the byte the processor would read at an address, with the
// memory banks as they are now. The I/O area from 0xc000 to 0xcfff returns
// 0, as reading it can change the state of the machine.
func (a *Apple2) Peek(address uint16) uint8 {
	if address >= 0xc000 && address < 0xd000 {
		return 0
	}
	return a.mmu.Peek(address)
}

// GetPC returns the program counter of the processor
func (a *Apple2) GetPC() uint16 {
	pc, _ := a.cpu.GetPCAndSP()
	return pc
}

// LoadDisk inserts a file on a removable media drive, numbered in the order
// of GetRemovableMediaDrives, right away. SendLoadDisk does the same from
// another goroutine, and only reports the errors on the console.
func (a *Apple2) LoadDisk(unit int, path string) error {
	return a.changeDisk(unit, path)
}

// EjectDisk removes the media of a removable media drive, numbered in the order
// of GetRemovableMediaDrives
func (a *Apple2) EjectDisk(unit int) error {
	if unit < 0 || unit >= len(a.removableMediaDrives) {
		return fmt.Errorf("unit %v not defined", unit)
	}
	a.removableMediaDrives[unit].drive.ejectDiskette()
	return nil
}

// Step executes a single instruction. It is meant to be used while the machine
// is paused.
func (a *Apple2) Step() {
	a.stepInstruction()
}

// CPUState has the registers of the 6502 or 65c02
type CPUState struct {
	PC            uint16
	SP            uint8
	A, X, Y, P    uint8
	Cycles        uint64
	DMA           bool // The processor is stopped, a card has taken over the bus
	DMASlot       int
	IRQ           bool // The interrupt line is asserted
	TraceEnabled  bool
	FastRequested bool
}

// GetCPUState returns the registers of the processor
func (a *Apple2) GetCPUState() CPUState {
	var s CPUState
	s.PC, s.SP = a.cpu.GetPCAndSP()
	s.A, s.X, s.Y, s.P = a.cpu.GetAXYP()
	s.Cycles = a.cycles
	s.DMA = a.dmaActive
	s.DMASlot = a.dmaSlot
	s.IRQ = a.irqRequests != 0
	s.TraceEnabled = a.cpuTrace
	s.FastRequested = a.IsFastModeRequested()
	return s
}

// Instruction is a disassembled instruction
type Instruction struct {
	Address uint16
	Bytes   []uint8
	Text    string
}

// Disassemble returns up to count instructions from an address, with the
// memory banks as they are now. It stops before going where a read could change
// the state of the machine: the soft switches and the page of another slot.
func (a *Apple2) Disassemble(address uint16, count int) []Instruction {
	// Fetching from the slots area selects the owner of the expansion ROM
	activeSlot, intC8ROMActive := a.mmu.activeSlot, a.mmu.intC8ROMActive
	defer func() {
		a.mmu.activeSlot, a.mmu.intC8ROMActive = activeSlot, intC8ROMActive
	}()

	const maxInstructionSize = 3
	isSafe := func(address uint16) bool {
		return address < 0xc000 || address > addressLimitIO && address != ioC8Off
	}

	instructions := make([]Instruction, 0, count)
	start := address
	for range count {
		last := address + maxInstructionSize - 1
		if last < address || !isSafe(address) || !isSafe(address+1) || !isSafe(last) {
			break
		}
		if address > addressLimitIO && address <= addressLimitSlots && address>>8 != start>>8 {
			break
		}

		line, next := a.cpu.DisasmInstruction(address)
		if next == address {
			next++ // Unknown opcode
		}

		// The line is "0x1234 LDA $1234,X  : [1 2 3]"
		_, text, _ := strings.Cut(line, " ")
		if i := strings.LastIndex(text, ":"); i >= 0 {
			text = text[:i]
		}

		instruction := Instruction{Address: address, Text: strings.TrimSpace(text)}
		for i := address; i < next; i++ {
			instruction.Bytes = append(instruction.Bytes, a.mmu.PeekCode(i))
		}
		instructions = append(instructions, instruction)
		address = next
	}
	return instructions
}

// SoftSwitch is the state of a switch of the machine
type SoftSwitch struct {
	Name        string
	Description string
	Active      bool
}

// GetSoftSwitches returns the state of the switches for the video and the
// memory banks. The ones only found on the Apple //e are left out on the other
// machines.
func (a *Apple2) GetSoftSwitches() []SoftSwitch {
	flag := a.io.isSoftSwitchActive
	switches := []SoftSwitch{
		{"TEXT", "Text mode", flag(ioFlagText)},
		{"MIXED", "Four lines of text under the graphics", flag(ioFlagMixed)},
		{"PAGE2", "Second video page", flag(ioFlagSecondPage)},
		{"HIRES", "High resolution graphics", flag(ioFlagHiRes)},
		{"AN0", "Annunciator 0", flag(ioFlagAnnunciator0)},
		{"AN1", "Annunciator 1", flag(ioFlagAnnunciator1)},
		{"AN2", "Annunciator 2", flag(ioFlagAnnunciator2)},
		{"AN3", "Annunciator 3, off for double resolution", flag(ioFlagAnnunciator3)},
		{"LCREAD", "Read the language card RAM", a.mmu.lcActiveRead},
		{"LCWRITE", "Write the language card RAM", a.mmu.lcActiveWrite},
		{"LCBANK2", "Second 4 KB bank of the language card", a.mmu.lcAltBank},
	}
	if a.isApple2e {
		switches = append(switches, []SoftSwitch{
			{"80COL", "80 columns display", flag(ioFlag80Col)},
			{"ALTCHAR", "Alternate character set", flag(ioFlagAltChar)},
			{"80STORE", "PAGE2 selects the auxiliary video memory", a.mmu.store80Active},
			{"RAMRD", "Read the auxiliary RAM", a.mmu.altMainRAMActiveRead},
			{"RAMWRT", "Write the auxiliary RAM", a.mmu.altMainRAMActiveWrite},
			{"ALTZP", "Auxiliary zero page and stack", a.mmu.altZeroPage},
			{"SLOTC3ROM", "ROM of the card in slot 3", a.mmu.slotC3ROMActive},
			{"INTCXROM", "Internal ROM on the slots area", a.mmu.intCxROMActive},
			{"SHR", "Super high resolution graphics", flag(ioDataNewVideo)},
		}...)
	}
	return switches
}

// GetAuxiliaryBank returns the 64 KB bank of the auxiliary RAM selected and how
// many there are
func (a *Apple2) GetAuxiliaryBank() (int, int) {
	return int(a.mmu.extendedRAMBlock), len(a.mmu.physicalExtRAM)
}
