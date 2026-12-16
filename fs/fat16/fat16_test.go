package fat16

import (
	"testing"
	"unsafe"

	"github.com/dmarro89/go-dav-os/drivers/ata"
	"github.com/dmarro89/go-dav-os/terminal"
)

type mockDisk struct {
	sectors   map[uint32][512]byte
	failRead  func(lba uint32) bool
	failWrite func(lba uint32) bool

	driveHead byte
	lbaLo     byte
	lbaMid    byte
	lbaHi     byte
	curLBA    uint32
	pendingOp byte
	waitStage int
}

func newMockDisk() *mockDisk {
	return &mockDisk{
		sectors: make(map[uint32][512]byte),
	}
}

func (d *mockDisk) install() {
	ata.ResetMocks()
	ata.MockOutb = func(port uint16, value byte) {
		switch port {
		case ata.DriveHead:
			d.driveHead = value
		case ata.LBALo:
			d.lbaLo = value
		case ata.LBAMid:
			d.lbaMid = value
		case ata.LBAHi:
			d.lbaHi = value
		case ata.StatusCmd:
			switch value {
			case ata.CmdRead, ata.CmdWrite:
				d.curLBA = uint32(d.lbaLo) |
					uint32(d.lbaMid)<<8 |
					uint32(d.lbaHi)<<16 |
					uint32(d.driveHead&0x0F)<<24
				d.pendingOp = value
				d.waitStage = 1
			case ata.CmdFlush:
				d.pendingOp = 0
				d.waitStage = 0
			}
		}
	}
	ata.MockInb = func(port uint16) byte {
		if port != ata.StatusCmd {
			return 0
		}
		if d.waitStage == 1 {
			d.waitStage = 0
			if d.pendingOp == ata.CmdRead && d.failRead != nil && d.failRead(d.curLBA) {
				d.pendingOp = 0
				return 0x01 // ERR
			}
			if d.pendingOp == ata.CmdWrite && d.failWrite != nil && d.failWrite(d.curLBA) {
				d.pendingOp = 0
				return 0x01 // ERR
			}
			return 0x08 // DRQ ready
		}
		return 0x00 // Not busy
	}
	ata.MockInsw = func(port uint16, addr *byte, count int) {
		if port != ata.Data || count != 256 {
			return
		}
		sec := d.sectors[d.curLBA]
		dst := unsafe.Slice(addr, 512)
		copy(dst, sec[:])
	}
	ata.MockOutsw = func(port uint16, addr *byte, count int) {
		if port != ata.Data || count != 256 {
			return
		}
		var sec [512]byte
		src := unsafe.Slice(addr, 512)
		copy(sec[:], src)
		d.sectors[d.curLBA] = sec
	}
}

func setupFormattedFAT16(t *testing.T) *mockDisk {
	t.Helper()
	terminal.Init()
	terminal.ResetOutputForTesting()
	ResetForTesting()

	d := newMockDisk()
	d.install()
	t.Cleanup(func() {
		ata.ResetMocks()
		ResetForTesting()
	})

	if !Format() {
		t.Fatal("Format() failed on mock disk")
	}
	if !Init() {
		t.Fatal("Init() failed on mock disk")
	}
	return d
}

func name8(s string) [8]byte {
	var out [8]byte
	for i := range out {
		out[i] = ' '
	}
	copy(out[:], s)
	return out
}

func ext3(s string) [3]byte {
	var out [3]byte
	for i := range out {
		out[i] = ' '
	}
	copy(out[:], s)
	return out
}

func TestCreateAndReadFileWithErr_NotInitialized(t *testing.T) {
	ResetForTesting()
	defer ResetForTesting()
	SetInitializedForTesting(false)

	name := name8("HELLO")
	ext := ext3("TXT")
	var data [512]byte
	var out [512]byte

	if got := CreateFileWithErr(&name, &ext, &data, 5); got != ErrNotInitialized {
		t.Fatalf("CreateFileWithErr() = %d, want %d (ErrNotInitialized)", got, ErrNotInitialized)
	}
	if size, got := ReadFileWithErr(&name, &ext, &out); got != ErrNotInitialized || size != 0 {
		t.Fatalf("ReadFileWithErr() = (%d, %d), want (0, %d)", size, got, ErrNotInitialized)
	}
}

func TestCreateAndReadFileWithErr_InvalidName(t *testing.T) {
	d := setupFormattedFAT16(t)
	// Fail any unexpected disk I/O to prove validation happens before disk access.
	d.failRead = func(uint32) bool { return true }
	d.failWrite = func(uint32) bool { return true }

	validName := name8("VALID")
	validExt := ext3("TXT")
	var data [512]byte
	var out [512]byte

	invalidCases := []struct {
		desc string
		name *[8]byte
		ext  *[3]byte
	}{
		{"nil name", nil, &validExt},
		{"nil ext", &validName, nil},
		{"leading space", &[8]byte{' ', 'A', ' ', ' ', ' ', ' ', ' ', ' '}, &validExt},
		{"nul byte", &[8]byte{0, 'A', ' ', ' ', ' ', ' ', ' ', ' '}, &validExt},
		{"slash in name", &[8]byte{'A', '/', 'B', ' ', ' ', ' ', ' ', ' '}, &validExt},
		{"slash in ext", &validName, &[3]byte{'T', '/', 'T'}},
		{"dot in name", &[8]byte{'A', '.', 'B', ' ', ' ', ' ', ' ', ' '}, &validExt},
		{"embedded space in name", &[8]byte{'A', ' ', 'B', ' ', ' ', ' ', ' ', ' '}, &validExt},
		{"embedded space in ext", &validName, &[3]byte{'T', ' ', 'X'}},
		{"control byte in name", &[8]byte{'A', '\n', ' ', ' ', ' ', ' ', ' ', ' '}, &validExt},
	}

	for _, tc := range invalidCases {
		t.Run("create/"+tc.desc, func(t *testing.T) {
			if got := CreateFileWithErr(tc.name, tc.ext, &data, 3); got != ErrInvalidName {
				t.Fatalf("CreateFileWithErr() = %d, want %d (ErrInvalidName)", got, ErrInvalidName)
			}
		})
		t.Run("read/"+tc.desc, func(t *testing.T) {
			if size, got := ReadFileWithErr(tc.name, tc.ext, &out); got != ErrInvalidName || size != 0 {
				t.Fatalf("ReadFileWithErr() = (%d, %d), want (0, %d)", size, got, ErrInvalidName)
			}
		})
	}
}

func TestCreateAndReadFileWithErr_SuccessExistsAndNotFound(t *testing.T) {
	setupFormattedFAT16(t)

	name := name8("NOTE")
	ext := ext3("TXT")
	var data [512]byte
	payload := "hello fat16"
	copy(data[:], payload)

	var out [512]byte
	if size, got := ReadFileWithErr(&name, &ext, &out); got != ErrFileNotFound || size != 0 {
		t.Fatalf("ReadFileWithErr(missing) = (%d, %d), want (0, %d)", size, got, ErrFileNotFound)
	}

	if got := CreateFileWithErr(&name, &ext, &data, uint32(len(payload))); got != StatusOK {
		t.Fatalf("CreateFileWithErr() = %d, want %d (StatusOK)", got, StatusOK)
	}

	if got := CreateFileWithErr(&name, &ext, &data, uint32(len(payload))); got != ErrFileExists {
		t.Fatalf("CreateFileWithErr(duplicate) = %d, want %d (ErrFileExists)", got, ErrFileExists)
	}

	size, got := ReadFileWithErr(&name, &ext, &out)
	if got != StatusOK {
		t.Fatalf("ReadFileWithErr() = (%d, %d), want StatusOK", size, got)
	}
	if size != uint32(len(payload)) || string(out[:size]) != payload {
		t.Fatalf("ReadFileWithErr() payload = %q (len %d), want %q (len %d)", string(out[:size]), size, payload, len(payload))
	}

	other := name8("OTHER")
	blankExt := ext3("")
	if size, got := ReadFileWithErr(&other, &blankExt, &out); got != ErrFileNotFound || size != 0 {
		t.Fatalf("ReadFileWithErr(other) = (%d, %d), want (0, %d)", size, got, ErrFileNotFound)
	}
}

func TestCreateFileWithErr_NoFreeClusters(t *testing.T) {
	d := setupFormattedFAT16(t)

	var fullFAT [512]byte
	for i := 0; i < 512; i += 2 {
		fullFAT[i] = 0xFF
		fullFAT[i+1] = 0xFF
	}
	for sec := uint32(0); sec < uint32(FatSz16); sec++ {
		d.sectors[fatStart+sec] = fullFAT
	}

	name := name8("FULLFAT")
	ext := ext3("")
	var data [512]byte
	if got := CreateFileWithErr(&name, &ext, &data, 4); got != ErrNoFreeClusters {
		t.Fatalf("CreateFileWithErr() = %d, want %d (ErrNoFreeClusters)", got, ErrNoFreeClusters)
	}
}

func TestCreateFileWithErr_DirectoryFull(t *testing.T) {
	d := setupFormattedFAT16(t)

	var fullDir [512]byte
	for i := 0; i < 16; i++ {
		off := i * DirEntrySize
		copy(fullDir[off:off+11], "USEDFILETXT")
	}
	for sec := uint32(0); sec < rootSectors; sec++ {
		d.sectors[rootStart+sec] = fullDir
	}

	name := name8("NEWFILE")
	ext := ext3("")
	var data [512]byte
	if got := CreateFileWithErr(&name, &ext, &data, 4); got != ErrDirectoryFull {
		t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDirectoryFull)", got, ErrDirectoryFull)
	}
}

func TestCreateAndReadFileWithErr_DiskIO(t *testing.T) {
	t.Run("create fails on root dir read", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failRead = func(lba uint32) bool { return lba == rootStart }

		name := name8("IO1")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("create fails on FAT read instead of reporting no free clusters", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failRead = func(lba uint32) bool { return lba == fatStart }

		name := name8("IO2")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("create fails on FAT1 write", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failWrite = func(lba uint32) bool { return lba == fatStart }

		name := name8("IO3")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("create fails on FAT2 write", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		fat2Start := fatStart + uint32(FatSz16)
		d.failWrite = func(lba uint32) bool { return lba == fat2Start }

		name := name8("IO4")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("create fails on root dir write", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failWrite = func(lba uint32) bool { return lba == rootStart }

		name := name8("IO5")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("create fails on data sector write", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failWrite = func(lba uint32) bool { return lba == dataStart }

		name := name8("IO6")
		ext := ext3("")
		var data [512]byte
		if got := CreateFileWithErr(&name, &ext, &data, 1); got != ErrDiskIO {
			t.Fatalf("CreateFileWithErr() = %d, want %d (ErrDiskIO)", got, ErrDiskIO)
		}
	})

	t.Run("read fails on root dir read", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		d.failRead = func(lba uint32) bool { return lba == rootStart }

		name := name8("IO7")
		ext := ext3("")
		var out [512]byte
		if size, got := ReadFileWithErr(&name, &ext, &out); got != ErrDiskIO || size != 0 {
			t.Fatalf("ReadFileWithErr() = (%d, %d), want (0, %d)", size, got, ErrDiskIO)
		}
	})

	t.Run("read fails on data sector read", func(t *testing.T) {
		d := setupFormattedFAT16(t)
		name := name8("IO8")
		ext := ext3("")
		var data [512]byte
		copy(data[:], "abc")
		if got := CreateFileWithErr(&name, &ext, &data, 3); got != StatusOK {
			t.Fatalf("setup CreateFileWithErr() = %d, want StatusOK", got)
		}

		d.failRead = func(lba uint32) bool { return lba == dataStart }
		var out [512]byte
		if size, got := ReadFileWithErr(&name, &ext, &out); got != ErrDiskIO || size != 0 {
			t.Fatalf("ReadFileWithErr() = (%d, %d), want (0, %d)", size, got, ErrDiskIO)
		}
	})
}
