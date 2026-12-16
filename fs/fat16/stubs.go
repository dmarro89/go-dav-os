//go:build testing

package fat16

// SetMockCreateFileErr enables mock mode for CreateFileWithErr with the given status.
func SetMockCreateFileErr(err int) {
	mockCreateFileActive = true
	mockCreateFileErr = err
}

// SetMockReadFile enables mock mode for ReadFileWithErr with the given size and status.
func SetMockReadFile(size uint32, err int) {
	mockReadFileActive = true
	mockReadFileSize = size
	mockReadFileErr = err
}

// SetInitializedForTesting overrides the FAT16 initialized flag for tests.
func SetInitializedForTesting(init bool) {
	initialized = init
}

// ResetForTesting restores default test state and clears mock overrides.
func ResetForTesting() {
	BytesPerSec = 0
	SecPerClust = 0
	ReservedSec = 0
	NumFATs = 0
	RootEntCnt = 0
	TotSec16 = 0
	FatSz16 = 0
	fatStart = 0
	rootStart = 0
	dataStart = 0
	rootSectors = 0
	initialized = true
	fatBuf = [512]byte{}
	mockCreateFileActive = false
	mockCreateFileErr = ErrFileNotFound
	mockReadFileActive = false
	mockReadFileErr = ErrFileNotFound
	mockReadFileSize = 0
}
