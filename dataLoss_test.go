package izapple2

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dosMachine is a machine at the prompt of DOS 3.3, with a keyboard to type on
func dosMachine(t *testing.T, s6 string) (*Apple2, *strobedKeys) {
	t.Helper()
	a, err := CreateAppleFromModel("2plus", map[string]string{"s6": s6}, nil)
	if err != nil {
		t.Fatal(err)
	}
	keys := &strobedKeys{}
	a.SetKeyboardProvider(keys)
	a.Init()
	cyclesToText(t, a, "DOS VERSION 3.3", 100_000_000)
	a.RunCycles(5_000_000)
	return a, keys
}

// typeLine types a command and returns once the prompt is back, without giving
// time for the motor of the drive to stop
func typeLine(t *testing.T, a *Apple2, keys *strobedKeys, line string) {
	t.Helper()
	keys.pending = append(keys.pending, []uint8("HOME\r"+line+"\r")...)
	start := a.GetCycles()
	for len(keys.pending) > 0 || strings.Count(a.ScreenText(), "]") < 2 {
		if a.GetCycles()-start > 200_000_000 {
			t.Fatalf("%q does not end:\n%v", line, a.ScreenText())
		}
		a.RunCycles(10_000)
	}
}

func readFile(t *testing.T, path string) []uint8 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDisk2KeepsTheLastWrite(t *testing.T) {
	other := writableCopy(t, "<internal>/dos33.dsk")
	endings := map[string]func(a *Apple2) error{
		"nothing": func(a *Apple2) error { return nil },
		"eject":   func(a *Apple2) error { return a.EjectDisk(0) },
		"swap":    func(a *Apple2) error { return a.LoadDisk(0, other) },
		"reset":   func(a *Apple2) error { a.reset(); return nil },
	}
	for name, end := range endings {
		t.Run(name, func(t *testing.T) {
			disk := writableCopy(t, "<internal>/dos33.dsk")
			before := readFile(t, disk)
			a, keys := dosMachine(t, "diskii,disk1=\""+disk+"\"")
			typeLine(t, a, keys, "UNLOCK HELLO")
			if err := end(a); err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(before, readFile(t, disk)) {
				t.Error("the change was lost")
			}
		})
	}
}

func TestDisk2StoresAPendingWriteWhenStopped(t *testing.T) {
	for name, command := range map[string]int{"kill": CommandKill, "pause": CommandPause} {
		t.Run(name, func(t *testing.T) {
			disk := writableCopy(t, "<internal>/dos33.dsk")
			before := readFile(t, disk)
			a, err := CreateAppleFromModel("2plus", map[string]string{"s6": "diskii,disk1=\"" + disk + "\""}, nil)
			if err != nil {
				t.Fatal(err)
			}
			a.Init()

			// Damage the first data field of the track with the motor still on
			card := a.cards[6].(*CardDisk2)
			card.softSwitchQ4(true)
			for card.drive[0].diskette.Read(0, 0) != 0xad {
			}
			for range 400 {
				card.drive[0].diskette.Write(0, 0x96, 0)
			}
			a.SendCommand(command)
			a.drainCommands()
			if bytes.Equal(before, readFile(t, disk)) {
				t.Error("the change was lost")
			}
		})
	}
}

func TestDisk2ReloadsTheSameDiskWithItsChanges(t *testing.T) {
	disk := writableCopy(t, "<internal>/dos33.dsk")
	a, keys := dosMachine(t, "diskii,disk1=\""+disk+"\"")
	typeLine(t, a, keys, "UNLOCK HELLO")
	if err := a.LoadDisk(0, disk); err != nil {
		t.Fatal(err)
	}
	// With the motor still on, the disk inserted has to turn
	// CATALOG stops when the screen is full, there is no prompt to wait for
	keys.pending = append(keys.pending, []uint8("CATALOG\r")...)
	cyclesToText(t, a, "BOOT13", 100_000_000)
	if text := a.ScreenText(); !strings.Contains(text, "\n A 003 HELLO") {
		t.Errorf("HELLO is not unlocked:\n%v", text)
	}
}

func TestDisk2BootsADisketteInsertedWhileItTurns(t *testing.T) {
	a, err := CreateAppleFromModel("2plus", map[string]string{"s6": "diskii"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.Init()
	a.RunCycles(3_000_000)
	if err := a.LoadDisk(0, writableCopy(t, "<internal>/dos33.dsk")); err != nil {
		t.Fatal(err)
	}
	cyclesToText(t, a, "DOS VERSION 3.3", 100_000_000)
}

func TestDisk2SaysWhenItCanNotStoreTheChanges(t *testing.T) {
	readOnly := writableCopy(t, "<internal>/dos33.dsk")
	if err := os.Chmod(readOnly, 0o444); err != nil {
		t.Fatal(err)
	}
	if isWritableFile(readOnly) {
		t.Skip("the user can write on read only files")
	}
	saves := filepath.Join(t.TempDir(), "not", "there", "yet")
	for name, test := range map[string]struct {
		s6        string
		protected bool
	}{
		"internal":              {"diskii,disk1=<internal>/dos33.dsk", true},
		"read only file":        {"diskii,disk1=\"" + readOnly + "\"", true},
		"woz":                   {"diskii,disk1=\"woz_test_images/DOS 3.3 System Master.woz\"", true},
		"internal with savedir": {"diskii,disk1=<internal>/dos33.dsk,savedir=\"" + saves + "\"", false},
	} {
		t.Run(name, func(t *testing.T) {
			a, keys := dosMachine(t, test.s6)
			typeLine(t, a, keys, "SAVE QA")
			if got := strings.Contains(a.ScreenText(), "WRITE PROTECTED"); got != test.protected {
				t.Errorf("write protected is %v:\n%v", got, a.ScreenText())
			}
		})
	}
	if _, err := os.Stat(filepath.Join(saves, "dos33.dsk.ovl")); err != nil {
		t.Errorf("the changes are not in the save directory: %v", err)
	}
}

func TestADiskCanNotBeInTwoDrives(t *testing.T) {
	disk := writableCopy(t, "<internal>/dos33.dsk")
	link := filepath.Join(filepath.Dir(disk), "link.dsk")
	if err := os.Symlink(disk, link); err != nil {
		t.Skip(err)
	}
	_, err := CreateAppleFromModel("2plus", map[string]string{
		"s6": "diskii,disk1=\"" + disk + "\",disk2=\"" + link + "\"",
	}, nil)
	if err == nil {
		t.Error("the machine starts with the same disk twice")
	}

	a, err := CreateAppleFromModel("2plus", map[string]string{"s6": "diskii,disk1=\"" + disk + "\""}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.LoadDisk(1, link) == nil {
		t.Error("the same disk can be inserted twice")
	}
	if err := a.LoadDisk(0, disk); err != nil {
		t.Errorf("the disk can't be reloaded on its drive: %v", err)
	}

	// Nothing is written on these
	_, err = CreateAppleFromModel("2plus", map[string]string{
		"s6": "diskii,disk1=<internal>/dos33.dsk,disk2=<internal>/dos33.dsk",
	}, nil)
	if err != nil {
		t.Errorf("a read only disk can't be in two drives: %v", err)
	}
}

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

func TestBootKeepsTheParametersOfTheCard(t *testing.T) {
	for _, test := range []struct{ key, current, file, expected string }{
		{"s6", `diskii,disk1=old.dsk,disk2=other.dsk,savedir=saves`, "resources/dos33.dsk",
			`diskii,disk1="resources/dos33.dsk",savedir=saves`},
		{"s6", `diskiiseq,disk1=old.woz,tracktracer`, "woz_test_images/DOS 3.3 System Master.woz",
			`diskiiseq,disk1="woz_test_images/DOS 3.3 System Master.woz",tracktracer=true`},
		{"s6", `diskiiseq,disk1=old.woz`, "resources/dos33.dsk", `diskii,disk1="resources/dos33.dsk"`},
		{"s7", `smartport,image1=old.hdv,savedir=saves`, "resources/A2DeskTop-1.4-en_800k.2mg",
			`smartport,image1="resources/A2DeskTop-1.4-en_800k.2mg",savedir=saves`},
	} {
		settings := map[string]string{test.key: test.current}
		if err := AddMediaToConfiguration(settings, []string{test.file}); err != nil {
			t.Fatal(err)
		}
		if settings[test.key] != test.expected {
			t.Errorf("%v with %v is %v", test.current, test.file, settings[test.key])
		}
	}
}

func TestBadConfigurationsAreErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	short := write("short.bin", strings.Repeat("x", 100))
	loop := filepath.Join(dir, "loop.cfg")
	write("loop.cfg", "name: Loop\nparent: "+loop)

	for name, test := range map[string]struct {
		model     string
		overrides map[string]string
	}{
		"parent loop":        {loop, nil},
		"swyft":              {"2enh", map[string]string{"s4": "swyftcard"}},
		"ramworks":           {"2enh", map[string]string{"ramworks": "-64"}},
		"quote":              {"2enh", map[string]string{"s6": `"`}},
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

	if _, err := CreateAppleFromModel(write("orphan.cfg", "name: x\nboard: 2e\n"+
		"rom: <internal>/Apple2e_Enhanced.rom\ncharrom: <internal>/Apple IIe Video Enhanced.bin"), nil, nil); err != nil {
		t.Errorf("a configuration without a parent fails: %v", err)
	}
}

func TestTheServerErrorsAreNotDisks(t *testing.T) {
	disk := readFile(t, "resources/dos33.dsk")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/good.dsk" {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Write(disk)
	}))
	defer server.Close()

	a, err := CreateAppleFromModel("2plus", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.PrepareDisk(0, server.URL+"/bad.dsk"); err == nil {
		t.Error("the page with the error is taken as a disk")
	}
	insert, err := a.PrepareDisk(0, server.URL+"/good.dsk")
	if err != nil {
		t.Fatal(err)
	}
	if err := insert(); err != nil {
		t.Fatal(err)
	}
	if name := a.GetRemovableMediaDrives()[0].Media; name != server.URL+"/good.dsk" {
		t.Errorf("the drive has %q", name)
	}
}

func TestTheMouseCardWorksWithoutAMouse(t *testing.T) {
	a, err := CreateAppleFromModel("2enh", map[string]string{"s4": "mouse"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range uint16(14) {
		if i != 1 {
			a.mmu.Poke(0xc0c0+i, 0x0f)
		}
	}
	if x, y, pressed := a.cards[4].(*CardMouse).readMouse(); x != 0 || y != 0 || pressed {
		t.Error("the mouse moves")
	}
	if value := clampMouse(0xffff, 100, 200); value != 199 {
		t.Errorf("the end of the bounds is %v", value)
	}
	if value := clampMouse(0, 100, 200); value != 100 {
		t.Errorf("the start of the bounds is %v", value)
	}
}

func TestFujinetSurvivesMalformedCalls(t *testing.T) {
	d := NewSmartPortFujinetNetwork(nil)
	for _, code := range []uint8{'O', 'P', 'Q', 0xfc} {
		d.control(nil, code)
	}
	d.control([]uint8{1}, 0xfc)
	d.control(nil, 'P')
	d.control([]uint8("\x0c\x00N:http://a b:%zz"), 'O')
	d.control([]uint8{1}, 0xfc)
	d.control(nil, 'P')
}

func TestSendingCommandsNeverBlocks(t *testing.T) {
	a, err := CreateAppleFromModel("2plus", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for range 1000 {
		a.SendFunction(func() { count++ })
	}
	a.drainCommands()
	if count != 1000 {
		t.Errorf("%v functions called", count)
	}
}

func TestOverlayOutOfTheDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk.po")
	if err := os.WriteFile(path, make([]uint8, 280*512), 0o644); err != nil {
		t.Fatal(err)
	}
	disk, err := LoadBlockDisk(path, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := disk.Read(100_000); err == nil {
		t.Error("there is no error")
	}
}
