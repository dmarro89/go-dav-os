package fat16

// ClusterToSector converts a FAT16 cluster number to an LBA sector
func ClusterToSector(dataStart uint32, secPerClust uint8, cluster uint16) uint32 {
	if cluster < 2 {
		return dataStart // Fallback for invalid cluster
	}
	return dataStart + uint32(cluster-2)*uint32(secPerClust)
}

// MatchName checks if a directory entry matches the requested 8.3 filename
func MatchName(entry []byte, name *[8]byte, ext *[3]byte) bool {
	if len(entry) < 11 {
		return false
	}
	for i := 0; i < 8; i++ {
		if entry[i] != name[i] {
			return false
		}
	}
	for i := 0; i < 3; i++ {
		if entry[8+i] != ext[i] {
			return false
		}
	}
	return true
}

// ParseEntry reads the cluster and size from a 32-byte FAT16 directory entry
func ParseEntry(entry []byte) (cluster uint16, size uint32) {
	if len(entry) < 32 {
		return 0, 0
	}
	cluster = uint16(entry[26]) | uint16(entry[27])<<8
	size = uint32(entry[28]) | uint32(entry[29])<<8 | uint32(entry[30])<<16 | uint32(entry[31])<<24
	return cluster, size
}

// IsRegularFileEntry reports whether a 32-byte FAT16 directory entry describes
// a regular file (excluding volume labels, long-file-name entries, and
// subdirectories).
func IsRegularFileEntry(entry []byte) bool {
	if len(entry) < 32 {
		return false
	}
	// Bit 3 (0x08) marks volume labels (and LFN entries 0x0F); bit 4 (0x10) marks directories.
	return (entry[11] & 0x18) == 0
}

// ResolveTotSec returns the volume's sector count from the BPB, falling back
// to BPB_TotSec32 (bytes 32..35) when BPB_TotSec16 is zero.
func ResolveTotSec(totSec16 uint16, bpb []byte) uint32 {
	if totSec16 != 0 {
		return uint32(totSec16)
	}
	if len(bpb) < 36 {
		return 0
	}
	return uint32(bpb[32]) | uint32(bpb[33])<<8 | uint32(bpb[34])<<16 | uint32(bpb[35])<<24
}

// MaxCluster returns the highest valid data cluster number for a volume.
// Returns 0 when the volume geometry is invalid or has no usable data clusters.
func MaxCluster(totSec uint32, dataStart uint32, secPerClust uint8) uint16 {
	const markerLimit = 0xFFF6
	if totSec == 0 || secPerClust == 0 || totSec <= dataStart {
		return 0
	}
	last := (totSec-dataStart)/uint32(secPerClust) + 1
	if last < 2 {
		return 0
	}
	if last > markerLimit {
		return markerLimit
	}
	return uint16(last)
}

// CheckEntry decides how ReadFile should treat a matched directory entry.
// readData is true only when a data sector must be read. ok is false when a
// non-empty entry points outside the valid data cluster range 2..maxCluster.
// Zero-length regular files need no data I/O, whatever their cluster field holds.
func CheckEntry(cluster uint16, size uint32, maxCluster uint16) (readData bool, ok bool) {
	if size == 0 {
		return false, true
	}
	if cluster < 2 || cluster > maxCluster {
		return false, false
	}
	return true, true
}

// FindFreeClusterInSector scans a 512-byte FAT16 sector for the first free
// cluster (0x0000 entry) in 2..maxCluster, rejecting indices above maxCluster
// before narrowing to uint16.
func FindFreeClusterInSector(sector []byte, sec uint32, maxCluster uint16) (uint16, bool) {
	const entriesPerSector = 256
	if len(sector) < entriesPerSector*2 {
		return 0, false
	}
	for i := 0; i < entriesPerSector; i++ {
		cluster := sec*entriesPerSector + uint32(i)
		if cluster < 2 {
			continue
		}
		if cluster > uint32(maxCluster) {
			return 0, false
		}
		entry := uint16(sector[i*2]) | uint16(sector[i*2+1])<<8
		if entry == 0x0000 {
			return uint16(cluster), true
		}
	}
	return 0, false
}
