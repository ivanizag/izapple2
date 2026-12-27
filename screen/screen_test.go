package screen

import (
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestSnapshots(t *testing.T) {
	// Verifies all the scenarios on the ./test_resources folder
	files, err := os.ReadDir("./test_resources/")
	if err != nil {
		t.Fatal(err)
	}
	for _, fileInfo := range files {
		if !fileInfo.IsDir() &&
			strings.HasSuffix(fileInfo.Name(), ".json") {
			testScenario(t, "./test_resources/"+fileInfo.Name())
		}
	}
}

func testScenario(t *testing.T, fileName string) {
	ts, err := loadTestScenario(fileName)
	if err != nil {
		t.Fatal(err)
	}

	ts.generateSnapshots(fileName, true)

	for _, screenMode := range ts.ScreenModes {
		referenceName := buildImageName(fileName, screenMode, false)
		actualName := buildImageName(fileName, screenMode, true)

		// The same image can be encoded in different ways
		if !isSameImage(readImage(t, referenceName), readImage(t, actualName)) {
			t.Errorf("Files %s and %s should be equal", referenceName, actualName)
			replaceIfNeeded(referenceName, actualName)
		} else {
			os.Remove(actualName)
		}

	}
}

func readImage(t *testing.T, filename string) image.Image {
	t.Helper()
	file, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func isSameImage(a image.Image, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}

func replaceIfNeeded(referenceName string, actualName string) {
	// If the "update" argument is passed to test. The new images replace the old.
	// Run the tests with: "go test . -args update"
	for _, arg := range os.Args {
		if arg == "update" {
			os.Remove(referenceName)
			os.Rename(actualName, referenceName)
		}
	}
}

func TestPartsWith80Columns(t *testing.T) {
	ts, err := loadTestScenario("test_resources/gr-mix80_161703993.json")
	if err != nil {
		t.Fatal(err)
	}
	ts.VideoMode = VideoText80
	expected := snapshotByMode(ts, VideoText80, ScreenModeGreen)
	expected = mixFourSnapshots([]*image.RGBA{expected, expected, expected, expected})
	actual := SnapshotParts(ts, ScreenModeGreen)

	// The text is on the second quadrant, at the top right
	bounds := expected.Bounds()
	for y := range bounds.Dy() / 2 {
		for x := bounds.Dx() / 2; x < bounds.Dx(); x++ {
			if expected.At(x, y) != actual.At(x, y) {
				t.Fatalf("the text is not the one of 80 columns at %v,%v", x, y)
			}
		}
	}
}
