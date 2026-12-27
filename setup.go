package izapple2

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ivanizag/iz6502"

	"github.com/ivanizag/izapple2/screen"
)

func configure(configuration *configuration) (*Apple2, error) {

	if configuration.getFlag(confShowConfig) {
		configuration.dump()
		os.Exit(0)
	}

	// The base configuration, used with the model 'none', does not have them
	for _, key := range []string{confBoard, confRom, confCharRom} {
		if !configuration.has(key) {
			return nil, fmt.Errorf("%s is not configured, it is needed when the model is '%s'", key, noModel)
		}
	}

	var a Apple2
	a.Name = configuration.get(confName)
	a.mmu = newMemoryManager(&a)
	a.video = newVideo(&a)
	a.io = newIoC0Page(&a)

	// Before the cards, that take the random source when built
	err := a.setStartTime(configuration.get(confStartTime))
	if err != nil {
		return nil, err
	}

	// Configure the board
	board := configuration.get(confBoard)
	a.board = board

	err = setupCharactedGenerator(&a, board, configuration.get(confCharRom))
	if err != nil {
		return nil, err
	}

	addApple2SoftSwitches(a.io)
	switch board {
	case "2plus":
		a.mmu.initMainRAM()
	case "2e":
		// The Apple IIe has the RAM of a language card on its board, a IIe
		// without it doesn't exist and the software that expects it fails
		s0 := splitConfigurationString(configuration.get(confS0), ',')[0]
		if s0 != "language" {
			return nil, fmt.Errorf("the language card is built in the Apple IIe, s0 must be 'language'")
		}
		a.isApple2e = true
		a.mmu.initMainRAM()
		a.mmu.initExtendedRAM(1)
		a.hasLowerCase = true
		addApple2ESoftSwitches(a.io)
	case "2c":
		err := checkApple2cConfiguration(configuration)
		if err != nil {
			return nil, err
		}
		a.isApple2c = true
		a.mmu.initMainRAM()
		a.mmu.initExtendedRAM(1)
		a.hasLowerCase = true
		addApple2ESoftSwitches(a.io)
		addApple2cSoftSwitches(a.io)
	case "base64a":
		a.mmu.initMainRAM()
		a.hasLowerCase = true
		addBase64aSoftSwitches(a.io)
	case "basis108":
		memBasis108 := newMemoryRangeBasis108()
		videoBasis108 := newVideoBasis108(&a, memBasis108)
		a.mmu.initCustomRAM(memBasis108)
		a.video = videoBasis108
		a.hasLowerCase = true
		addBasis108SoftSwitches(a.io, memBasis108, videoBasis108, a.cg)
	default:
		return nil, fmt.Errorf("board %s not supported it must be '2plus', '2e', '2c', 'base64a', 'basis108", board)
	}

	cpu := configuration.get(confCpu)
	switch cpu {
	case "6502":
		a.cpu = iz6502.NewNMOS6502(a.mmu)
	case "65c02":
		a.cpu = iz6502.NewCMOS65c02(a.mmu)
	default:
		return nil, fmt.Errorf("cpu %s not supported, must be '6502' or '65c02'", cpu)
	}

	a.cpuMemory = a.mmu

	err = a.loadRom(configuration.get(confRom))
	if err != nil {
		return nil, err
	}

	a.setProfiling(configuration.getFlag(confProfile))
	a.SetForceCaps(configuration.getFlag(confForceCaps))
	a.SetIIc80ColumnSwitch(configuration.getFlag(confIIc80ColumnSwitch))

	a.screenMode, err = screen.ScreenModeByName(configuration.get(confScreen))
	if err != nil {
		return nil, err
	}

	err = a.SetClockSpeed(configuration.get(confSpeed))
	if err != nil {
		return nil, err
	}

	// Where the cards that write to their disks keep the changes, unless they
	// name a directory of their own
	saveDir := configuration.get(confSaveDir)
	if saveDir == "none" {
		saveDir = ""
	}

	// Add cards on the slots
	for i := range 8 {
		cardConfig := configuration.get(fmt.Sprintf("s%v", i))
		if cardConfig != "" {
			_, err := setupCard(&a, i, cardConfig, saveDir)
			if err != nil {
				return nil, err
			}
		}
	}

	err = a.checkSharedMedia()
	if err != nil {
		return nil, err
	}

	// Add mods
	mods := strings.SplitSeq(configuration.get(confMods), ",")
	for mod := range mods {
		switch strings.TrimSpace(mod) {
		// case "shift":
		//	 setupShiftedKeyboard(a)
		case "four-colors":
			// This removes the mod to have 6 colors sent by Wozniak to Byte
			// magazine. See: https://archive.org/details/byte-magazine-1979-06/page/n67/mode/2up?view=theater
			a.isFourColors = true
		}
	}

	// Add optional accesories including the aux slot
	ramWorksSize := configuration.get(confRamworks)
	if ramWorksSize != "" && ramWorksSize != "none" {
		err = setupRAMWorksCard(&a, ramWorksSize)
		if err != nil {
			return nil, err
		}
	}

	if configuration.getFlag(confRgb) {
		setupRGBCard(&a)
	}

	tape := configuration.get(confTape)
	if tape != "" && tape != "none" {
		err = a.LoadTape(tape)
		if err != nil {
			return nil, err
		}
	}

	nsc := configuration.get(confNsc)
	if nsc != "none" && nsc != "" {
		err = setupNoSlotClock(&a, nsc)
		if err != nil {
			return nil, err
		}
	}

	if configuration.getFlag(confRomx) {
		err := setupRomX(&a)
		if err != nil {
			return nil, err
		}
	}

	err = setupTracers(&a, configuration.get(confTrace))
	if err != nil {
		return nil, err
	}

	return &a, nil
}

// Limits for the speed of the machine. Below the minimum a single instruction
// takes too long to be waited for.
const (
	minClockMhz = 0.001
	maxClockMhz = 100_000
)

// SetClockSpeed changes the speed of the machine. It can be 'ntsc', 'pal',
// 'full' or the speed in MHz. To be called only from the emulation goroutine
// once the machine is running.
func (a *Apple2) SetClockSpeed(speed string) error {
	if speed == "full" {
		a.cycleDurationNs = 0
	} else if speed == "ntsc" {
		a.cycleDurationNs = 1000.0 / CPUClockMhz
	} else if speed == "pal" {
		a.cycleDurationNs = 1000.0 / cpuClockEuroMhz
	} else {
		clockMhz, err := strconv.ParseFloat(speed, 64)
		if err != nil || !(clockMhz >= minClockMhz && clockMhz <= maxClockMhz) {
			return fmt.Errorf("invalid clock speed: %s, it has to be from %v to %v MHz, or 'full'", speed, minClockMhz, maxClockMhz)
		}
		a.cycleDurationNs = 1000.0 / clockMhz
	}
	return nil
}

func (a *Apple2) setProfiling(value bool) {
	a.profile = value
}

// SetForceCaps allows the caps state to be toggled at runtime
func (a *Apple2) SetForceCaps(value bool) {
	a.forceCaps = value
}

// setProcessorMemory places something between the processor and the memory
func (a *Apple2) setProcessorMemory(memory iz6502.Memory) {
	a.cpuMemory = memory
	a.cpu.SetMemory(memory)
}

func (a *Apple2) loadRom(filename string) error {
	if filename == "<custom>" {
		switch a.board {
		case "base64a":
			return loadBase64aRom(a)
		case "basis108":
			return loadBasis108Rom(a)
		default:
			return fmt.Errorf("no custom ROM defined for board %s", a.board)
		}
	}

	data, _, err := LoadResource(filename)
	if err != nil {
		return err
	}

	size := len(data)
	const kb = 1024
	if size < 2*kb || size > 32*kb || size%256 != 0 {
		return fmt.Errorf("%s is not a main ROM, it has %v bytes", filename, size)
	}
	if a.isApple2e && size < 16*kb {
		return fmt.Errorf("%s is not a ROM for the Apple IIe, it has to be of 16 KB", filename)
	}

	if a.isApple2c && size == apple2cBankedRomSize {
		// Two banks of 16 KB switched by $C028
		a.mmu.physicalROM = newMemoryRangePagedROM(0xc000, data, "Main ROM", 2)
		return nil
	}

	romBase := 0x10000 - size
	a.mmu.physicalROM = newMemoryRangeROM(uint16(romBase), data, "Main ROM")
	return nil
}

const pagedRomChipWindowSize = 0x800                                  // 2 KB
const pagedRomChipCount = 6                                           // There has to be six ROM chips
const pagedRomWindowSize = pagedRomChipWindowSize * pagedRomChipCount // To cover 0xd000 to 0xffff
func loadMultiPageRom(a *Apple2, filenames []string) error {
	if len(filenames) != pagedRomChipCount {
		return fmt.Errorf("expected %d ROM files, got %d", pagedRomChipCount, len(filenames))
	}

	// Load the 6 PROM dumps
	proms := make([][]uint8, pagedRomChipCount)
	banks := 1
	for i, filename := range filenames {
		var err error
		proms[i], _, err = LoadResource(filename)
		if err != nil {
			return err
		}
		pages := len(proms[i]) / pagedRomChipWindowSize
		if pages > banks {
			banks = pages
		}
	}

	// Init the array of banks
	romBanksBytes := make([][]uint8, banks)
	for bank := range romBanksBytes {
		romBanksBytes[bank] = make([]uint8, 0, pagedRomWindowSize)
	}

	// Distribute the per chip banks on the full rom banks
	for _, romData := range proms {
		for bank := range romBanksBytes {
			start := (bank * pagedRomChipWindowSize) % len(romData)
			romBanksBytes[bank] = append(romBanksBytes[bank], romData[start:start+pagedRomChipWindowSize]...)
		}
	}

	// Create paged ROM
	romData := make([]uint8, 0, pagedRomWindowSize*banks)
	for _, bank := range romBanksBytes {
		romData = append(romData, bank...)
	}
	rom := newMemoryRangePagedROM(0xd000, romData, "Multipage main ROM", uint8(banks))

	// Start with first bank active
	rom.setPage(0)

	a.mmu.physicalROM = rom
	return nil
}

// CreateConfiguredApple is a device independent main. Video, keyboard and speaker won't be defined
func CreateConfiguredApple() (*Apple2, error) {
	// Get configuration from defaults and the command line
	configuration, err := getConfigurationFromCommandLine()
	if err != nil {
		return nil, err
	}

	a, err := configure(configuration)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// CreateAppleFromModel builds a machine without reading the command line, for
// the frontends that get their settings elsewhere, like the libretro core.
// The model is the name of a preconfigured model, as returned by
// AvailableModels, or the path to a .cfg file. The overrides replace the
// values of the model, keyed as the command line flags. The filenames are the
// media to load, assigned to the slots as the positional arguments of the
// command line. Video, keyboard and speaker won't be defined.
func CreateAppleFromModel(model string, overrides map[string]string, filenames []string) (*Apple2, error) {
	models, _, err := loadConfigurationModelsAndDefault()
	if err != nil {
		return nil, err
	}

	overrideValues := newConfiguration()
	for key, value := range overrides {
		overrideValues.set(key, value)
	}

	configuration, err := models.getWithOverrides(model, overrideValues)
	if err != nil {
		return nil, err
	}

	err = expandSlotConfigurations(configuration)
	if err != nil {
		return nil, err
	}

	err = processPositionalFilenames(configuration, filenames)
	if err != nil {
		return nil, err
	}

	return configure(configuration)
}

// AvailableModels returns the names of the preconfigured models
func AvailableModels() ([]string, error) {
	models, _, err := loadConfigurationModelsAndDefault()
	if err != nil {
		return nil, err
	}
	return models.availableModels(), nil
}
