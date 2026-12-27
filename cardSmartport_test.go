package izapple2

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSmartPortDrivesAreSeparate(t *testing.T) {
	const blocks = 1600
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "one.po"), filepath.Join(dir, "two.po")}
	for i, path := range paths {
		data := bytes.Repeat([]uint8{uint8(0x11 * (i + 1))}, (blocks+i)*512)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, slot := range []int{5, 7} {
		a, err := CreateAppleFromModel("2enh", map[string]string{
			[]string{5: "s5", 7: "s7"}[slot]: "smartport,image1=\"" + paths[0] + "\",image2=\"" + paths[1] + "\"",
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		call := func(command uint8, drive int, buffer uint16, block uint16) uint8 {
			a.mmu.pokeRange(0x42, []uint8{command, uint8(drive<<7 | slot<<4),
				uint8(buffer), uint8(buffer >> 8), uint8(block), uint8(block >> 8)})
			return a.mmu.Peek(0xc080 + uint16(slot)<<4)
		}

		for drive := range 2 {
			a.mmu.Poke(0x2000, 0xee)
			if call(smartPortCommandStatus, drive, 0x2000, 0) != smartPortNoError {
				t.Error("status fails")
			}
			size := int(a.mmu.Peek(0xc081+uint16(slot)<<4)) + int(a.mmu.Peek(0xc082+uint16(slot)<<4))<<8
			if size != blocks+drive {
				t.Errorf("drive %v has %v blocks", drive+1, size)
			}
			if a.mmu.Peek(0x2000) != 0xee {
				t.Error("status writes on the buffer")
			}
		}

		a.mmu.pokeRange(0x2000, bytes.Repeat([]uint8{0xaa}, 512))
		if call(smartPortCommandWriteBlock, 1, 0x2000, uint16(slot)) != smartPortNoError {
			t.Error("write fails")
		}
		if one, two := readFile(t, paths[0]), readFile(t, paths[1]); one[slot*512] != 0x11 || two[slot*512] != 0xaa {
			t.Errorf("slot %v: the write to drive 2 left %02x on drive 1 and %02x on drive 2",
				slot, one[slot*512], two[slot*512])
		}
		call(smartPortCommandReadBlock, 1, 0x3000, 0)
		if value := a.mmu.Peek(0x3000); value != 0x22 {
			t.Errorf("drive 2 reads %02x", value)
		}
		if volumes := a.mmu.Peek(0xc0fe+uint16(slot)<<8) >> 4 & 3; volumes != 1 {
			t.Errorf("the card has %v volumes more", volumes)
		}
	}
}

func TestProDOSFindsTheSecondHardDisk(t *testing.T) {
	image := func() string { return writableCopy(t, "<internal>/ProDOS_2_4_3.po") }
	for _, test := range []struct {
		slot, card string
		units      []uint8
	}{
		{"s7", "smartport", []uint8{0x70, 0xf0}},
		{"s7", "prodosblock", []uint8{0x70, 0xf0}},
		{"s5", "smartport", []uint8{0x50, 0xd0}},
		{"s5", "prodosblock", []uint8{0x50, 0xd0}},
	} {
		overrides := map[string]string{"s6": "empty"}
		if test.slot != "s7" {
			overrides["s6"] = `diskii,disk1="` + image() + `"`
			overrides["s7"] = "empty"
		}
		overrides[test.slot] = test.card + `,image1="` + image() + `",image2="` + image() + `"`
		a, err := CreateAppleFromModel("2enh", overrides, nil)
		if err != nil {
			t.Fatal(err)
		}
		a.Init()
		a.RunCycles(30_000_000)

		// The list of devices on the global page
		var units []uint8
		for i := range uint16(a.mmu.Peek(0xbf31)) + 1 {
			units = append(units, a.mmu.Peek(0xbf32+i)&0xf0)
		}
		for _, unit := range test.units {
			if !slices.Contains(units, unit) {
				t.Errorf("%v on %v: the unit %02x is not in % 02x", test.card, test.slot, unit, units)
			}
		}
	}
}

func TestSmartPortBoot(t *testing.T) {
	image := writableCopy(t, "<internal>/ProDOS_2_4_3.po")
	for name, overrides := range map[string]map[string]string{
		"slot 5":            {"s5": `smartport,image1="` + image + `"`, "s6": "empty"},
		"slot 7":            {"s7": `smartport,image1="` + image + `"`, "s6": "empty"},
		"prodosblock":       {"s5": `prodosblock,image1="` + image + `"`, "s6": "empty"},
		"empty over slot 6": {"s7": "smartport", "s6": `diskii,disk1="` + image + `"`},
	} {
		for _, model := range []string{"2e", "2enh"} {
			t.Run(model+" "+name, func(t *testing.T) {
				a := newTestMachine(t, model, overrides)
				if overrides["s5"] != "" {
					// The computer only starts by itself from slot 5 with a Disk II
					keyboard := NewKeyboardChannel(a)
					a.RunCycles(3_000_000)
					a.reset()
					a.RunCycles(1_000_000)
					keyboard.PutText("PR#5")
					keyboard.PutChar(13)
				}
				if model == "2e" {
					cyclesToText(t, a, "2.4.3", 60_000_000)
				} else {
					cyclesToText(t, a, "NEW VOL", 60_000_000)
				}
			})
		}
	}
}
