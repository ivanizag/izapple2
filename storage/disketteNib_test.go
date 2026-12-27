package storage

import "testing"

func TestNibKeepsTheWritesInMemory(t *testing.T) {
	d, err := MakeDiskette(make([]byte, nibImageSize), "test.nib", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.IsWriteProtected() || d.StoresChanges() {
		t.Error("a NIB diskette can be written but not saved")
	}
	d.Write(0, 0xd5, 0)
	d.Commit()
	if got := d.(*disketteNib).nib.track[0][0]; got != 0xd5 {
		t.Errorf("the write is not in memory, there is %#x", got)
	}
}
