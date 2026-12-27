package izapple2

import (
	"bytes"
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

func TestDisk2KeepsTheLastWrite(t *testing.T) {
	other := writableCopy(t, "<internal>/dos33.dsk")
	endings := map[string]func(a *Apple2) error{
		"nothing": func(a *Apple2) error { return nil },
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

func TestWozKeepsTheLastWrite(t *testing.T) {
	other := wozCopy(t, false)
	for _, card := range wozWriteCards {
		for name, end := range map[string]func(a *Apple2) error{
			"swap":  func(a *Apple2) error { return a.LoadDisk(0, other) },
			"kill":  func(a *Apple2) error { a.SendCommand(CommandKill); a.drainCommands(); return nil },
			"pause": func(a *Apple2) error { a.SendCommand(CommandPause); a.drainCommands(); return nil },
		} {
			t.Run(card+" "+name, func(t *testing.T) {
				woz := wozCopy(t, false)
				before := readFile(t, woz)
				a, keys := bootWoz(t, card, woz, "")
				a.RunCycles(20_000_000)
				typeLine(t, a, keys, "UNLOCK HELLO")
				if err := end(a); err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(before, readFile(t, woz)) {
					t.Error("the change was lost")
				}
			})
		}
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

// captureOutput returns what is printed while running a function
func captureOutput(t *testing.T, run func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	stdout := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = stdout }()
	run()
	return string(readFile(t, file.Name()))
}

func TestDiskettesThatCanNotBeSaved(t *testing.T) {
	readOnly := writableCopy(t, "<internal>/dos33.dsk")
	if err := os.Chmod(readOnly, 0o444); err != nil {
		t.Fatal(err)
	}
	if isWritableFile(readOnly) {
		t.Skip("the user can write on read only files")
	}
	readOnlyWoz := wozCopy(t, false)
	if err := os.Chmod(readOnlyWoz, 0o444); err != nil {
		t.Fatal(err)
	}
	saves := filepath.Join(t.TempDir(), "not", "there", "yet")
	for name, test := range map[string]struct {
		s6       string
		warnings int
	}{
		"internal":              {"diskii,disk1=<internal>/dos33.dsk", 1},
		"read only file":        {"diskii,disk1=\"" + readOnly + "\"", 1},
		"woz":                   {"diskii,disk1=\"" + readOnlyWoz + "\"", 1},
		"woz on the sequencer":  {"diskiiseq,disk1=\"" + readOnlyWoz + "\"", 1},
		"internal with savedir": {"diskii,disk1=<internal>/dos33.dsk,savedir=\"" + saves + "\"", 0},
	} {
		t.Run(name, func(t *testing.T) {
			output := captureOutput(t, func() {
				a, keys := dosMachine(t, test.s6)
				typeLine(t, a, keys, "SAVE QA")
				if strings.Contains(a.ScreenText(), "WRITE PROTECTED") {
					t.Errorf("the diskette is write protected:\n%v", a.ScreenText())
				}
				// The software reads back what it wrote
				typeLine(t, a, keys, "VERIFY QA")
				if strings.Contains(a.ScreenText(), "NOT FOUND") {
					t.Errorf("the file saved is not there:\n%v", a.ScreenText())
				}
			})
			if got := strings.Count(output, "Warning: the changes to"); got != test.warnings {
				t.Errorf("there are %v warnings, not %v:\n%v", got, test.warnings, output)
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

	// The changes to these are not saved
	_, err = CreateAppleFromModel("2plus", map[string]string{
		"s6": "diskii,disk1=<internal>/dos33.dsk,disk2=<internal>/dos33.dsk",
	}, nil)
	if err != nil {
		t.Errorf("a disk that is not saved can't be in two drives: %v", err)
	}
}
