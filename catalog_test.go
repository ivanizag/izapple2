package izapple2

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestEveryModelCanBeBuiltFromItsConfiguration(t *testing.T) {
	models, err := GetModels()
	if err != nil {
		t.Fatal(err)
	}

	for _, model := range models {
		t.Run(model.Name, func(t *testing.T) {
			t.Chdir(t.TempDir()) // The printer card creates its output file

			settings, err := GetModelConfiguration(model.Name)
			if err != nil {
				t.Fatal(err)
			}
			a, err := CreateAppleFromConfiguration(settings)
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != model.Description {
				t.Errorf("name is '%s', expected '%s'", a.Name, model.Description)
			}
		})
	}
}

func TestSavedConfigurationIsLoadedBack(t *testing.T) {
	settings, err := GetModelConfiguration("2enh")
	if err != nil {
		t.Fatal(err)
	}
	settings["name"] = "My machine"
	settings["speed"] = "2.5"
	settings["s6"] = `diskii,disk1="/disks/a,b.dsk"`

	filename := filepath.Join(t.TempDir(), "mine.cfg")
	err = SaveConfiguration(filename, settings)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := GetModelConfiguration(filename)
	if err != nil {
		t.Fatal(err)
	}

	for key, value := range settings {
		if key != confModel && key != confParent && loaded[key] != value {
			t.Errorf("%s is '%s', expected '%s'", key, loaded[key], value)
		}
	}
}

func TestSlotConfigurationBackAndForth(t *testing.T) {
	cases := []struct {
		config   string
		card     string
		params   map[string]string
		expected string // When it is not the same as config
	}{
		{"empty", "empty", map[string]string{}, ""},
		{"", "empty", map[string]string{}, "empty"},
		{"mouse", "mouse", map[string]string{}, ""},
		{"diskii,disk1=a b.dsk", "diskii", map[string]string{"disk1": "a b.dsk"}, ""},
		{`diskii,disk1="a,b=c.dsk"`, "diskii", map[string]string{"disk1": "a,b=c.dsk"}, ""},
		{"diskii,sectors13", "diskii", map[string]string{"sectors13": "true"}, "diskii,sectors13=true"},
		{"diskii,disk1=,fast=true", "diskii", map[string]string{"disk1": "", "fast": "true"}, "diskii"},
	}

	for _, c := range cases {
		card, params := ParseSlotConfiguration(c.config)
		if card != c.card || !reflect.DeepEqual(params, c.params) {
			t.Errorf("'%s' parsed as '%s' %v", c.config, card, params)
		}
		expected := c.expected
		if expected == "" {
			expected = c.config
		}
		if formatted := FormatSlotConfiguration(card, params); formatted != expected {
			t.Errorf("'%s' formatted as '%s', expected '%s'", c.config, formatted, expected)
		}
	}
}

func TestAvailableCardsHaveTheCommonParams(t *testing.T) {
	for _, card := range GetAvailableCards() {
		hasTrace := slices.ContainsFunc(card.Params, func(p ParamInfo) bool { return p.Name == "trace" })
		if card.Name == "" || !hasTrace {
			t.Errorf("incomplete information for the card %v", card)
		}
	}
}

func TestInternalMediaCanBeLoaded(t *testing.T) {
	media := GetInternalMedia()
	if !slices.Contains(media, "<internal>/dos33.dsk") {
		t.Fatalf("DOS 3.3 is not on the internal media: %v", media)
	}
	for _, name := range media {
		if _, _, err := LoadResource(name); err != nil {
			t.Error(err)
		}
	}
}

func TestConfigurationsWorkFromAnyFolder(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := GetModelConfiguration("2plus")
	if err != nil {
		t.Fatal(err)
	}
	settings["s6"] = "diskii,disk1=resources/dos33.dsk"
	if err := SaveConfiguration(filepath.Join(dir, "base.cfg"), settings); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "child.cfg")
	if err := os.WriteFile(child, []byte("name: child\nparent: base.cfg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := GetModelConfiguration(child)
	if err != nil {
		t.Fatal(err)
	}
	_, params := ParseSlotConfiguration(loaded["s6"])
	if expected := filepath.Join(cwd, "resources", "dos33.dsk"); params["disk1"] != expected {
		t.Errorf("the disk is %q", params["disk1"])
	}
	if loaded["rom"] != settings["rom"] || loaded["tape"] != settings["tape"] {
		t.Error("the values that are not paths have changed")
	}
}

func TestSavedNamesInOneLine(t *testing.T) {
	settings, err := GetModelConfiguration("2plus")
	if err != nil {
		t.Fatal(err)
	}
	settings["name"] = "One\ntwo"
	path := filepath.Join(t.TempDir(), "a.cfg")
	if err := SaveConfiguration(path, settings); err != nil {
		t.Fatal(err)
	}
	if loaded, err := GetModelConfiguration(path); err != nil || loaded["name"] != "One two" {
		t.Errorf("%q, %v", loaded["name"], err)
	}
}
