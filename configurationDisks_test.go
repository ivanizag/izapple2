package izapple2

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParentsOfAConfiguration(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	loop := filepath.Join(dir, "loop.cfg")
	write("loop.cfg", "name: Loop\nparent: "+loop)
	if _, err := CreateAppleFromModel(loop, nil, nil); err == nil {
		t.Error("a configuration can be its own parent")
	}

	orphan := write("orphan.cfg", "name: x\nboard: 2e\nrom: <internal>/Apple2e_Enhanced.rom\n"+
		"charrom: <internal>/Apple IIe Video Enhanced.bin\ns0: language")
	if _, err := CreateAppleFromModel(orphan, nil, nil); err != nil {
		t.Errorf("a configuration without a parent fails: %v", err)
	}
	child := write("child.cfg", "name: child\nparent: orphan.cfg\n")
	if _, err := CreateAppleFromModel(child, nil, nil); err != nil {
		t.Errorf("the parent next to the file is not found: %v", err)
	}
}

func TestUnknownNamesOnTheSlots(t *testing.T) {
	_, err := CreateAppleFromModel("2plus", map[string]string{"s4": "nosuch"}, nil)
	if err == nil || !strings.Contains(err.Error(), "no card") {
		t.Errorf("the error is not clear: %v", err)
	}
	if _, err := CreateAppleFromModel("2enh", map[string]string{"s6": `"`}, nil); err == nil {
		t.Error("a lone quote is accepted")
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
		if err := processPositionalFilenames(&configuration{data: settings}, []string{test.file}); err != nil {
			t.Fatal(err)
		}
		if settings[test.key] != test.expected {
			t.Errorf("%v with %v is %v", test.current, test.file, settings[test.key])
		}
	}
}

func TestManyFilesOnTheCommandLine(t *testing.T) {
	disk := "<internal>/dos33.dsk"
	hd := filepath.Join(t.TempDir(), "hd")
	for i := range 3 {
		if err := os.WriteFile(fmt.Sprint(hd, i), make([]uint8, 1600*512), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	settings := map[string]string{}
	files := []string{disk, disk, disk, disk, hd + "0", hd + "1"}
	if err := processPositionalFilenames(&configuration{data: settings}, files); err != nil {
		t.Fatal(err)
	}
	all := settings["s5"] + settings["s6"] + settings["s7"]
	if strings.Count(all, disk) != 4 || strings.Count(all, hd) != 2 {
		t.Errorf("files missing: %v", settings)
	}
	if processPositionalFilenames(&configuration{data: settings}, append(files, hd+"2")) == nil {
		t.Error("files are dropped without an error")
	}
}
