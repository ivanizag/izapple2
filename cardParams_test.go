package izapple2

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBadCardsAreErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	short := write("short.bin", strings.Repeat("x", 100))

	for name, test := range map[string]struct {
		model     string
		overrides map[string]string
	}{
		"swyft":              {"2enh", map[string]string{"s4": "swyftcard"}},
		"ramworks":           {"2enh", map[string]string{"ramworks": "-64"}},
		"multirom":           {"2plus", map[string]string{"s0": "multirom,rom=" + short}},
		"brainboard2":        {"2plus", map[string]string{"s0": "brainboard2,rom=" + short}},
		"brainboard2 bank":   {"2plus", map[string]string{"s0": "brainboard2,bank=7"}},
		"ProDOS ROM drive":   {"2enh", map[string]string{"s7": "prodosromdrive,image=" + short}},
		"save directory":     {"2enh", map[string]string{"saveDir": filepath.Join(short, "saves")}},
		"empty hard disk":    {"2enh", map[string]string{"s7": "smartport,image1=" + write("empty.hdv", "")}},
		"not a hard disk":    {"2enh", map[string]string{"s7": "smartport,image1=" + short}},
		"card with no value": {"2enh", map[string]string{"s6": "diskii,nothing=1"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := CreateAppleFromModel(test.model, test.overrides, nil); err == nil {
				t.Error("there is no error")
			}
		})
	}
}

func TestInvalidCardParameters(t *testing.T) {
	for config, isValid := range map[string]bool{
		"diskii,sectors13=abc":  false,
		"diskii,sectors13=TRUE": true,
		"diskii,sectors13":      true,
		"multirom,basic=5":      false,
		"multirom,bank=99":      false,
		"multirom,bank=6":       true,
		"brainboard2,bank=abc":  false,
		"dan2sd,slot1file=20":   false,
	} {
		_, err := CreateAppleFromModel("2plus", map[string]string{"s4": config}, nil)
		if (err == nil) != isValid {
			t.Errorf("%v: %v", config, err)
		}
	}
}

func TestEmptyParametersHaveTheDefaultValue(t *testing.T) {
	a, err := CreateAppleFromModel("2enh", map[string]string{
		"s3": "videx,rom=",
		"s5": "smartport,image1=",
		"s6": `diskii,disk1="",fast=`,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if card := a.cards[6].(*CardDisk2); !card.fastMode || card.drive[0].getMediaName() != "" {
		t.Error("the card does not have the default values")
	}
}

func TestMainROMSizes(t *testing.T) {
	dir := t.TempDir()
	for size, boards := range map[int]string{
		0: "", 100: "", 12345: "", 70 * 1024: "", 8 * 1024: "2plus", 12 * 1024: "2plus", 16 * 1024: "2plus 2e",
	} {
		path := filepath.Join(dir, fmt.Sprint(size))
		if err := os.WriteFile(path, bytes.Repeat([]uint8{0xea}, size), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, model := range []string{"2plus", "2e"} {
			_, err := CreateAppleFromModel(model, map[string]string{"rom": path}, nil)
			if (err == nil) != strings.Contains(boards, model) {
				t.Errorf("%v bytes on %v: %v", size, model, err)
			}
		}
	}
}
