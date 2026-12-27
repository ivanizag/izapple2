package izapple2

import (
	"fmt"
	"strconv"
	"strings"

	"maps"
	"slices"
)

type paramSpec struct {
	name         string
	description  string
	defaultValue string
}

type cardBuilder struct {
	name          string
	description   string
	defaultParams *[]paramSpec
	requiresIIe   bool
	onlySlot      int // The slot the card has to be in, 0 for any
	requiresIIc   bool
	hide          bool
	buildFunc     func(params map[string]string) (Card, error)
}

const noCardName = "empty"

const saveDirParamName = "savedir"

/*
saveDirParamSpec is declared by the cards that write to their disk images, so
that the changes can be kept apart and the images left alone.

Left empty, the card uses the save directory of the machine, the saveDir
command line option. Set to 'none' it writes back to the image even when the
machine has one.
*/
var saveDirParamSpec = paramSpec{
	saveDirParamName,
	"directory to keep what is written to the disks of this card, leaving the images unmodified. Defaults to the saveDir of the machine, 'none' to write back to the images",
	"",
}

// paramsGetSaveDir returns the directory a card keeps the changes to its disks
// in, empty when they go back to the images
func paramsGetSaveDir(params map[string]string) string {
	value := paramsGetPath(params, saveDirParamName)
	if value == "none" {
		return ""
	}
	return value
}

/*
slotParamName is added by setupCard to the parameters given to buildFunc,
for the cards that need to know the slot they are built for. It can't be set
in the configuration.
*/
const slotParamName = "slot"

// paramsGetSlot returns the slot the card is built for, 0 if not known
func paramsGetSlot(params map[string]string) int {
	slot, err := paramsGetInt(params, slotParamName)
	if err != nil {
		return 0
	}
	return slot
}

var commonParams = []paramSpec{
	{"trace", "Enable debug messages", "false"},
	{"tracess", "Trace softswitches", "false"},
	{"panicss", "Panic on unimplemented softswitches", "false"},
	{"tracemem", "Trace slot addressing accesses", "false"},
}

var cardFactory map[string]*cardBuilder

func getCardFactory() map[string]*cardBuilder {
	if cardFactory != nil {
		return cardFactory
	}
	cardFactory = make(map[string]*cardBuilder)
	cardFactory["applicard"] = newCardApplicardBuilder()
	cardFactory["brainboard"] = newCardBrainBoardBuilder()
	cardFactory["brainboard2"] = newCardBrainBoardIIBuilder()
	cardFactory["dan2sd"] = newCardDan2ControllerBuilder()
	cardFactory["diskii"] = newCardDisk2Builder()
	cardFactory["diskiiseq"] = newCardDisk2SequencerBuilder()
	cardFactory["fastchip"] = newCardFastChipBuilder()
	cardFactory["forthrom"] = newCardForthRomBuilder()
	cardFactory["fujinet"] = newCardSmartPortFujinetBuilder()
	cardFactory["iicdisk"] = newCardDiskIIcBuilder()
	cardFactory["iicmemory"] = newCardMemoryExpansionIIcBuilder()
	cardFactory["iicserial"] = newCardSerialIIcBuilder()
	cardFactory["inout"] = newCardInOutBuilder()
	cardFactory["language"] = newCardLanguageBuilder()
	cardFactory["softswitchlogger"] = newCardLoggerBuilder()
	cardFactory["liron"] = newCardLironBuilder()
	cardFactory["memexp"] = newCardMemoryExpansionBuilder()
	cardFactory["mockingboard"] = newCardMockingboardBuilder()
	cardFactory["mouse"] = newCardMouseBuilder()
	cardFactory["multirom"] = newMultiRomCardBuilder()
	cardFactory["parallel"] = newCardParallelPrinterBuilder()
	cardFactory["prodosblock"] = newCardProDOSBlockStorageBuilder()
	cardFactory["prodosromdrive"] = newCardProDOSRomDriveBuilder()
	cardFactory["prodosromcard3"] = newCardProDOSRomCard3Builder()
	// cardFactory["prodosnvramdrive"] = newCardProDOSNVRAMDriveBuilder()
	cardFactory["profile"] = newCardProfileBuilder()
	cardFactory["saturn"] = newCardSaturnBuilder()
	cardFactory["smartport"] = newCardSmartPortStorageBuilder()
	cardFactory["ssc"] = newCardSuperSerialBuilder()
	cardFactory["swyftcard"] = newCardSwyftBuilder()
	cardFactory["thunderclock"] = newCardThunderClockPlusBuilder()
	cardFactory["videx"] = newCardVidexVideotermBuilder()
	cardFactory["videxultraterm"] = newCardVidexUltratermBuilder()
	cardFactory["vidhd"] = newCardVidHDBuilder()
	cardFactory["z80softcard"] = newCardZ80SoftCardBuilder()
	cardFactory["z80softcard2"] = newCardZ80SoftCard2Builder()
	return cardFactory
}

func availableCards() []string {
	names := slices.Collect(maps.Keys(getCardFactory()))
	slices.Sort(names)
	return names
}

func (cb *cardBuilder) fullDefaultParams() map[string]string {
	finalParams := make(map[string]string)
	for _, commonParam := range commonParams {
		finalParams[commonParam.name] = commonParam.defaultValue
	}
	if cb.defaultParams != nil {
		for _, defaultParam := range *cb.defaultParams {
			finalParams[defaultParam.name] = defaultParam.defaultValue
		}
	}

	return finalParams
}

// setupCard builds the card of a slot. saveDir is the one of the machine, used
// by the cards that write to their disk images and do not name one themselves.
func setupCard(a *Apple2, slot int, paramString string, saveDir string) (Card, error) {
	actualArgs := splitConfigurationString(paramString, ',')
	if len(actualArgs) == 0 {
		return nil, nil
	}

	cardName := actualArgs[0]
	if cardName == "" || cardName == noCardName {
		return nil, nil
	}

	builder, ok := getCardFactory()[cardName]
	if !ok {
		return nil, fmt.Errorf("unknown card %s", cardName)
	}

	if builder.requiresIIe && !a.isApple2e {
		return nil, fmt.Errorf("card %s requires an Apple IIe", builder.name)
	}
	if builder.requiresIIc && !a.isApple2c {
		return nil, fmt.Errorf("%s are built in the Apple IIc, they can't be added to other models", builder.name)
	}

	if builder.onlySlot != 0 && slot != builder.onlySlot {
		return nil, fmt.Errorf("card %s must be installed in slot %v", builder.name, builder.onlySlot)
	}

	finalParams := builder.fullDefaultParams()
	for i := 1; i < len(actualArgs); i++ {
		actualArgSides := splitConfigurationString(actualArgs[i], '=')
		if len(actualArgSides) == 0 {
			continue // Two commas together
		}
		actualArgName := strings.ToLower(actualArgSides[0])

		if _, ok := finalParams[actualArgName]; !ok {
			return nil, fmt.Errorf("unknown parameter %s", actualArgSides[0])
		}
		if len(actualArgSides) > 2 {
			return nil, fmt.Errorf("invalid parameter value for %s", actualArgSides[0])
		}
		if len(actualArgSides) == 1 && !strings.Contains(actualArgs[i], "=") {
			finalParams[actualArgName] = "true"
		} else if len(actualArgSides) == 2 && strings.Trim(actualArgSides[1], "\"") != "" {
			// Without a value it keeps the default one
			finalParams[actualArgName] = actualArgSides[1]
		}
	}

	// The flags are only true or false
	for name, defaultValue := range builder.fullDefaultParams() {
		if defaultValue != "true" && defaultValue != "false" {
			continue
		}
		value := strings.ToLower(strings.Trim(finalParams[name], "\""))
		if value != "true" && value != "false" {
			return nil, fmt.Errorf("%s has to be true or false, it is '%s'", name, finalParams[name])
		}
		finalParams[name] = value
	}

	// A card that writes to its disks and does not name a save directory of its
	// own uses the one of the machine
	if value, ok := finalParams[saveDirParamName]; ok && value == "" {
		finalParams[saveDirParamName] = saveDir
	}
	finalParams[slotParamName] = strconv.Itoa(slot)

	card, err := builder.buildFunc(finalParams)
	if err != nil {
		return nil, err
	}

	// Common parameters
	if paramsGetBool(finalParams, "tracess") {
		a.io.traceSlot(slot)
	}

	if paramsGetBool(finalParams, "panicss") {
		a.io.panicNotImplementedSlot(slot)
	}

	card.configure(
		builder.name,
		paramsGetBool(finalParams, "trace"),
		paramsGetBool(finalParams, "tracemem"),
	)

	card.assign(a, slot)
	a.cards[slot] = card
	return card, err
}

func paramsGetBool(params map[string]string, name string) bool {
	value, ok := params[name]
	if !ok {
		value = "false"
	}
	return value == "true"
}

func paramsGetString(params map[string]string, name string) string {
	value, ok := params[name]
	if !ok {
		value = ""
	}
	return value
}

func paramsGetPath(params map[string]string, name string) string {
	value := paramsGetString(params, name)
	if len(value) >= 2 && strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
		value = value[1 : len(value)-1]
	}
	return value
}

func paramsGetInt(params map[string]string, name string) (int, error) {
	value, ok := params[name]
	if !ok {
		return 0, fmt.Errorf("missing parameter %s", name)
	}
	return strconv.Atoi(value)
}

func paramsGetUInt8(params map[string]string, name string) (uint8, error) {
	value, ok := params[name]
	if !ok {
		return 0, fmt.Errorf("missing parameter %s", name)
	}
	result, err := strconv.ParseUint(value, 10, 8)
	return uint8(result), err
}

// paramsGetIntInRange returns a number that has to be between two values
func paramsGetIntInRange(params map[string]string, name string, first int, last int) (int, error) {
	value, err := paramsGetInt(params, name)
	if err != nil || value < first || value > last {
		return 0, fmt.Errorf("%s has to be a number from %v to %v, it is '%s'", name, first, last, params[name])
	}
	return value, nil
}

// Returns a 1 based array of bools
func paramsGetDIPs(params map[string]string, name string, size int) ([]bool, error) {
	value, ok := params[name]
	if !ok {
		return nil, fmt.Errorf("missing parameter %s", name)
	}
	if len(value) != 8 {
		return nil, fmt.Errorf("DIP switches must be 8 characters long")
	}
	result := make([]bool, size+1)
	for i := range 8 {
		result[i+1] = value[i] == '1'

	}
	return result, nil
}

func splitConfigurationString(s string, separator rune) []string {
	// Split by separator, but not inside quotes
	var result []string
	var current strings.Builder
	inQuote := false
	for _, c := range s {
		if c == '"' {
			inQuote = !inQuote
		}
		if c == separator && !inQuote {
			result = append(result, current.String())
			current.Reset()
		} else {
			current.WriteRune(c)
		}
	}
	if current.Len() > 0 {
		result = append(result, current.String())
	}
	return result
}
