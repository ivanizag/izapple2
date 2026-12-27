package izapple2

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheKeysTypedWhilePausedAreNotLost(t *testing.T) {
	a, err := CreateAppleFromModel("2plus", map[string]string{"s6": "empty"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	keyboard := NewKeyboardChannel(a)
	a.Init()
	cyclesToText(t, a, "]", 10_000_000)

	text := strings.Repeat("ABCDEFGHIJ", 12)
	keyboard.PutText(text) // Without the machine running, and without blocking
	a.RunCycles(10_000_000)
	if screen := strings.ReplaceAll(a.ScreenText(), "\n", ""); !strings.Contains(screen, text) {
		t.Errorf("there are letters missing:\n%v", a.ScreenText())
	}
}

func TestKeyPacer(t *testing.T) {
	var p KeyPacer
	p.Given(1000)
	if p.Ready(false, 1010) {
		t.Error("a key replaces one that is being read")
	}
	if !p.Ready(false, 1000+keyPatience) {
		t.Error("a key waits forever for the software that does not take them")
	}
	p.Given(1000 + keyPatience)
	if !p.Ready(false, 1001+keyPatience) {
		t.Error("the software that does not take the keys gets them late")
	}
	p.Ready(true, 2000+keyPatience)
	p.Given(2000 + keyPatience)
	if p.Ready(false, 2001+keyPatience) {
		t.Error("a key replaces one that is being read, after a pause")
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
	if text := FormatSlotConfiguration("videx", map[string]string{"rom": ""}); text != "videx" {
		t.Errorf("the configuration is %q", text)
	}
}

func TestDiskAliasesOnTheSlots(t *testing.T) {
	for _, slot := range []string{"dos33", `"dos33"`, "diskii,disk1=dos33", "prodos,cardcat"} {
		a, err := CreateAppleFromModel("2enh", map[string]string{"s6": slot}, nil)
		if err != nil {
			t.Errorf("%v: %v", slot, err)
			continue
		}
		if name := a.GetRemovableMediaDrives()[0].Media; !strings.HasPrefix(name, internalPrefix) {
			t.Errorf("%v has the disk %q", slot, name)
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

func TestCompressedDisksBoot(t *testing.T) {
	image, _, err := LoadResource("<internal>/ProDOS_2_4_3.po")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []uint8) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	var gz, zipped bytes.Buffer
	gzWriter := gzip.NewWriter(&gz)
	gzWriter.Write(image)
	gzWriter.Close()
	zipWriter := zip.NewWriter(&zipped)
	entry, err := zipWriter.Create("folder/disk.PO")
	if err != nil {
		t.Fatal(err)
	}
	entry.Write(image)
	zipWriter.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(image) }))
	defer server.Close()

	gzFile, zipFile := write("disk.po.gz", gz.Bytes()), write("disk.zip", zipped.Bytes())
	for name, overrides := range map[string]map[string]string{
		"gzip":          {"s6": `diskii,disk1="` + gzFile + `"`},
		"zip":           {"s6": `diskii,disk1="` + zipFile + `"`},
		"url":           {"s6": `diskii,disk1="` + server.URL + `/disk.po?token=1"`},
		"gzip harddisk": {"s6": "empty", "s7": `smartport,image1="` + gzFile + `"`},
		"zip harddisk":  {"s6": "empty", "s7": `smartport,image1="` + zipFile + `"`},
	} {
		t.Run(name, func(t *testing.T) {
			a, err := CreateAppleFromModel("2enh", overrides, nil)
			if err != nil {
				t.Fatal(err)
			}
			a.Init()
			cyclesToText(t, a, "NEW VOL", 60_000_000)
		})
	}
}
