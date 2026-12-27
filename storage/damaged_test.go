package storage

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func TestNibDecodeKeepsTheSectorsItCanNotRead(t *testing.T) {
	data := bytes.Repeat([]byte{0x42}, bytesPerTrack)
	previous := bytes.Repeat([]byte{0x17}, bytesPerTrack)
	nib := nibEncodeTrack(data, 254, 3, &dos33SectorsLogicalOrder)

	// Break the data of the first sector, and give the second a number that
	// does not exist
	first := findProlog(diskPrologByte3Data, nib, 0)
	nib[first+20] = 0
	second := findProlog(diskPrologByte3Address, nib, first)
	copy(nib[second+4:], oddEvenEncodeByte(0xff))

	decoded, lost := nibDecodeTrack(nib, &dos33SectorsLogicalOrder, previous)
	if lost != 2 {
		t.Errorf("%v sectors lost", lost)
	}
	for physical, logical := range dos33SectorsLogicalOrder {
		expected := byte(0x42)
		if physical < 2 {
			expected = 0x17
		}
		sector := decoded[logical*bytesPerSector : (logical+1)*bytesPerSector]
		if !bytes.Equal(sector, bytes.Repeat([]byte{expected}, bytesPerSector)) {
			t.Errorf("the sector %v has %02x and not %02x", physical, sector[0], expected)
		}
	}
}

func wozImage(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../woz_test_images/DOS 3.3 System Master.woz")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDamagedWozFiles(t *testing.T) {
	image := wozImage(t)
	tmap := bytes.Index(image, []byte("TMAP")) + 8
	trks := bytes.Index(image, []byte("TRKS")) + 8

	for name, damage := range map[string]func(data []byte) []byte{
		"empty":     func(data []byte) []byte { return nil },
		"header":    func(data []byte) []byte { return data[:8] },
		"track out": func(data []byte) []byte { binary.LittleEndian.PutUint16(data[trks:], 60000); return data },
		"track low": func(data []byte) []byte { binary.LittleEndian.PutUint16(data[trks:], 0); return data },
		"bits":      func(data []byte) []byte { binary.LittleEndian.PutUint32(data[trks+4:], 1<<30); return data },
		"map":       func(data []byte) []byte { data[tmap] = 200; return data },
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewFileWoz(damage(bytes.Clone(image))); err == nil {
				t.Error("there is no error")
			}
		})
	}

	// A track that is not there reads as an empty one
	image[tmap] = 159
	f, err := NewFileWoz(image)
	if err != nil {
		t.Fatal(err)
	}
	f.GetNextBitAndPosition(0, 0, 0)
}

func TestWozReadAfterALongTime(t *testing.T) {
	d, err := MakeDiskette(wozImage(t), "a.woz", true, "")
	if err != nil {
		t.Fatal(err)
	}
	const late = uint64(1) << 60 // It would take years a bit at a time
	d.PowerOn(late)
	for i := range uint64(100_000) {
		if d.Read(0, late+i*8) >= 0x80 {
			d.Read(0, late*2)
			return
		}
	}
	t.Error("nothing is read")
}

func TestDamagedWavFiles(t *testing.T) {
	var wav bytes.Buffer
	data := make([]byte, 100_000)
	wav.WriteString("RIFF\x00\x00\x00\x00WAVEfmt ")
	for _, field := range []any{uint32(16), uint16(1), uint16(60000), uint32(44100), uint32(44100), uint16(1), uint16(8)} {
		binary.Write(&wav, binary.LittleEndian, field)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(len(data)))
	wav.Write(data)
	if _, err := MakeTape(wav.Bytes(), 1_020_000); err == nil {
		t.Error("there is no error")
	}
}

func Test2mgOutOfTheFile(t *testing.T) {
	header := file2mgHeader{Preamble: file2mgPreamble, Format: file2mgFormatProdos, Version: file2mgVersion,
		OffsetData: 0xffff_fff0, Blocks: 1}
	var data bytes.Buffer
	binary.Write(&data, binary.LittleEndian, &header)
	data.Write(make([]byte, 1024-data.Len()))
	disk, err := NewBlockDiskMemory(data.Bytes())
	if err != nil {
		return
	}
	disk.Read(0) // Taken as a raw image, but it must not panic
}
