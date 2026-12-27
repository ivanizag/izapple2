package izapple2

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

/*
Apple II Parallel Printer Interface card.

See:
	https://mirrors.apple2.org.za/Apple%20II%20Documentation%20Project/Interface%20Cards/Parallel/Apple%20II%20Parallel%20Printer%20Interface%20Card/

*/

// CardParallelPrinter represents a Parallel Printer Interface card
type CardParallelPrinter struct {
	cardBase
	filename string
	file     *os.File // Opened with the first byte printed
	ascii    bool
	printed  int   // Bytes sent to the printer
	err      error // Why the output can't be stored
}

func newCardParallelPrinterBuilder() *cardBuilder {
	return &cardBuilder{
		name:        "Parallel Printer Interface",
		description: "Card to dump to a file what would be printed to a parallel printer",
		defaultParams: &[]paramSpec{
			{"file", "File to store the printed code", "printer.out"},
			{"ascii", "Remove the 7 bit. Useful for normal text printing, but breaks graphics printing ", "false"},
		},
		buildFunc: func(params map[string]string) (Card, error) {
			var c CardParallelPrinter
			c.ascii = paramsGetBool(params, "ascii")
			c.filename = normalizeFilename(paramsGetPath(params, "file"))
			if absolute, err := filepath.Abs(c.filename); err == nil {
				c.filename = absolute
			}
			err := c.loadRomFromResource("<internal>/Apple II Parallel Printer Interface Card ROM fixed.bin", cardRomSimple)
			if err != nil {
				return nil, err
			}
			return &c, nil
		},
	}
}

// GetInfo returns the file with the output and how much has been printed
func (c *CardParallelPrinter) GetInfo() map[string]string {
	info := map[string]string{
		"file":    c.filename,
		"ascii":   strconv.FormatBool(c.ascii),
		"printed": fmt.Sprintf("%v bytes", c.printed),
	}
	if c.err != nil {
		info["error"] = c.err.Error()
	}
	return info
}

func (c *CardParallelPrinter) assign(a *Apple2, slot int) {
	c.addCardSoftSwitchW(0, func(value uint8) {
		c.printByte(value)
	}, "PARALLELDEVW")

	c.addCardSoftSwitchR(4, func() uint8 {
		return 0xff // TODO: What are the bit values?
	}, "PARALLELSTATUSR")

	c.cardBase.assign(a, slot)
}

func (c *CardParallelPrinter) printByte(value uint8) {
	if c.ascii {
		// As text the MSB has to be removed, but if done, graphics modes won't work
		value &= 0x7f // Remove the MSB bit
	}

	err := c.store(value)
	if err != nil {
		if c.err == nil {
			fmt.Printf("The output of the printer can't be stored: %v\n", err)
		}
		c.err = err
		return
	}
	c.err = nil
	c.printed++
}

func (c *CardParallelPrinter) store(value uint8) error {
	if c.file == nil {
		file, err := os.OpenFile(c.filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		c.file = file
	}
	_, err := c.file.Write([]byte{value})
	return err
}
