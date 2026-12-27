package izapple2

import (
	"os"
	"testing"
)

func newTestMachine(t *testing.T, model string, overrides map[string]string, filenames ...string) *Apple2 {
	t.Helper()
	a, err := CreateAppleFromModel(model, overrides, filenames)
	if err != nil {
		t.Fatal(err)
	}
	a.Init()
	return a
}

func readFile(t *testing.T, path string) []uint8 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
