package fat16

import (
	"testing"
)

func TestClusterToSector(t *testing.T) {
	dataStart := uint32(100)
	secPerClust := uint8(4)

	// cluster 2 should be at dataStart (cluster 0 and 1 are reserved)
	if s := ClusterToSector(dataStart, secPerClust, 2); s != 100 {
		t.Errorf("expected 100, got %d", s)
	}

	// cluster 3 should be at dataStart + 4
	if s := ClusterToSector(dataStart, secPerClust, 3); s != 104 {
		t.Errorf("expected 104, got %d", s)
	}
}

func TestMatchName(t *testing.T) {
	name := [8]byte{'F', 'I', 'L', 'E', ' ', ' ', ' ', ' '}
	ext := [3]byte{'T', 'X', 'T'}

	entry := make([]byte, 32)
	copy(entry[0:8], name[:])
	copy(entry[8:11], ext[:])

	if !MatchName(entry, &name, &ext) {
		t.Errorf("expected exact match to succeed")
	}

	badExt := ext
	badExt[0] = 'B'
	if MatchName(entry, &name, &badExt) {
		t.Errorf("expected mismatch on ext to fail")
	}

	badName := name
	badName[0] = 'X'
	if MatchName(entry, &badName, &ext) {
		t.Errorf("expected mismatch on name to fail")
	}
}

func TestParseEntry(t *testing.T) {
	entry := make([]byte, 32)
	// Cluster = 0x1234 (offset 26)
	entry[26] = 0x34
	entry[27] = 0x12
	// Size = 0xDEADBEEF (offset 28)
	entry[28] = 0xEF
	entry[29] = 0xBE
	entry[30] = 0xAD
	entry[31] = 0xDE

	cluster, size := ParseEntry(entry)
	if cluster != 0x1234 {
		t.Errorf("expected cluster 0x1234, got 0x%X", cluster)
	}
	if size != 0xDEADBEEF {
		t.Errorf("expected size 0xDEADBEEF, got 0x%X", size)
	}
}

func TestIsRegularFileEntry(t *testing.T) {
	makeEntry := func(attr byte) []byte {
		e := make([]byte, 32)
		copy(e[0:8], "NOTES   ")
		copy(e[8:11], "   ")
		e[11] = attr
		return e
	}

	if !IsRegularFileEntry(makeEntry(0x00)) {
		t.Fatal("expected attr 0x00 regular file to be accepted")
	}
	if !IsRegularFileEntry(makeEntry(0x20)) {
		t.Fatal("expected attr 0x20 archive file to be accepted")
	}
	if IsRegularFileEntry(makeEntry(0x10)) {
		t.Fatal("expected attr 0x10 directory entry to be rejected")
	}
	if IsRegularFileEntry(makeEntry(0x08)) {
		t.Fatal("expected attr 0x08 volume label entry to be rejected")
	}
	if IsRegularFileEntry(makeEntry(0x0F)) {
		t.Fatal("expected attr 0x0F LFN entry to be rejected")
	}
	if IsRegularFileEntry(make([]byte, 10)) {
		t.Fatal("expected short entry to be rejected")
	}
}

func TestResolveTotSecAndMaxCluster(t *testing.T) {
	bpb := make([]byte, 512)
	// BPB_TotSec16 == 0, BPB_TotSec32 == 70000 (0x00011170)
	bpb[32] = 0x70
	bpb[33] = 0x11
	bpb[34] = 0x01
	bpb[35] = 0x00

	totSec32 := ResolveTotSec(0, bpb)
	if totSec32 != 70000 {
		t.Fatalf("ResolveTotSec(0, bpb) = %d, want 70000", totSec32)
	}
	if got := ResolveTotSec(2048, bpb); got != 2048 {
		t.Fatalf("ResolveTotSec(2048, bpb) = %d, want 2048", got)
	}

	// With BPB_TotSec32=70000, dataStart=100, secPerClust=4:
	// last = (70000 - 100) / 4 + 1 = 17476
	if got := MaxCluster(totSec32, 100, 4); got != 17476 {
		t.Fatalf("MaxCluster(totSec32) = %d, want 17476", got)
	}

	// Invalid geometry must return 0 (rejecting all data clusters)
	invalidCases := []struct {
		name        string
		totSec      uint32
		dataStart   uint32
		secPerClust uint8
	}{
		{"zero totSec", 0, 100, 4},
		{"zero secPerClust", 1000, 100, 0},
		{"totSec equals dataStart", 100, 100, 4},
		{"totSec less than dataStart", 50, 100, 4},
		{"fewer than one data cluster", 102, 100, 4},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaxCluster(tc.totSec, tc.dataStart, tc.secPerClust); got != 0 {
				t.Fatalf("MaxCluster(%d, %d, %d) = %d, want 0", tc.totSec, tc.dataStart, tc.secPerClust, got)
			}
		})
	}
}

func TestCheckEntry(t *testing.T) {
	const maxCluster = 0xFFF6
	tests := []struct {
		name         string
		cluster      uint16
		size         uint32
		max          uint16
		wantReadData bool
		wantOK       bool
	}{
		{"zero-length with cluster 0", 0, 0, maxCluster, false, true},
		{"zero-length with cluster 1", 1, 0, maxCluster, false, true},
		{"zero-length with marker cluster", 0xFFFF, 0, maxCluster, false, true},
		{"non-empty with cluster 0", 0, 10, maxCluster, false, false},
		{"non-empty with cluster 1", 1, 10, maxCluster, false, false},
		{"non-empty with cluster 2", 2, 10, maxCluster, true, true},
		{"non-empty with last data cluster", 0xFFF6, 512, maxCluster, true, true},
		{"non-empty with bad-cluster marker", 0xFFF7, 512, maxCluster, false, false},
		{"non-empty with end-of-chain marker", 0xFFFF, 512, maxCluster, false, false},
		{"non-empty at volume's last cluster", 26, 512, 26, true, true},
		{"non-empty past volume's last cluster", 27, 512, 26, false, false},
		{"non-empty with invalid geometry (maxCluster=0)", 2, 512, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotRead, gotOK := CheckEntry(tt.cluster, tt.size, tt.max)
			if gotRead != tt.wantReadData || gotOK != tt.wantOK {
				t.Fatalf("CheckEntry(%d, %d, %d) = (%v, %v), want (%v, %v)",
					tt.cluster, tt.size, tt.max, gotRead, gotOK, tt.wantReadData, tt.wantOK)
			}
		})
	}
}

func TestFindFreeClusterInSector(t *testing.T) {
	allUsedSector := func() []byte {
		sec := make([]byte, 512)
		for i := 0; i < 256; i++ {
			sec[i*2] = 0xFF
			sec[i*2+1] = 0xFF
		}
		return sec
	}

	t.Run("skips reserved clusters 0 and 1", func(t *testing.T) {
		sec := make([]byte, 512)
		got, ok := FindFreeClusterInSector(sec, 0, 100)
		if !ok || got != 2 {
			t.Fatalf("got (%d, %v), want (2, true)", got, ok)
		}
	})

	t.Run("allows cluster equal to maxCluster", func(t *testing.T) {
		sec := allUsedSector()
		sec[5*2] = 0x00
		sec[5*2+1] = 0x00
		got, ok := FindFreeClusterInSector(sec, 0, 5)
		if !ok || got != 5 {
			t.Fatalf("got (%d, %v), want (5, true)", got, ok)
		}
	})

	t.Run("rejects free cluster past maxCluster", func(t *testing.T) {
		sec := allUsedSector()
		sec[6*2] = 0x00
		sec[6*2+1] = 0x00
		got, ok := FindFreeClusterInSector(sec, 0, 5)
		if ok || got != 0 {
			t.Fatalf("got (%d, %v), want (0, false)", got, ok)
		}
	})

	t.Run("rejects all clusters when maxCluster is 0 (invalid geometry)", func(t *testing.T) {
		sec := make([]byte, 512)
		got, ok := FindFreeClusterInSector(sec, 0, 0)
		if ok || got != 0 {
			t.Fatalf("got (%d, %v), want (0, false)", got, ok)
		}
	})

	t.Run("rejects cluster above uint16 range", func(t *testing.T) {
		sec := make([]byte, 512)
		got, ok := FindFreeClusterInSector(sec, 256, 0xFFF6)
		if ok || got != 0 {
			t.Fatalf("got (%d, %v), want (0, false)", got, ok)
		}
	})
}
