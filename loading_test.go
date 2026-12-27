package izapple2

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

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
	if err := a.LoadDisk(0, server.URL+"/bad.dsk"); err == nil {
		t.Error("the page with the error is taken as a disk")
	}
	if err := a.LoadDisk(0, server.URL+"/good.dsk"); err != nil {
		t.Fatal(err)
	}
	if name := a.GetRemovableMediaDrives()[0].Media; name != server.URL+"/good.dsk" {
		t.Errorf("the drive has %q", name)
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
