package unit

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"
)

// refused runs f and reports whether it returned an error without allocating more than 64 MB. A guard that is
// missing may still end in an error (the read runs off the end), but only after the allocation it should have
// prevented, so the allocation is what the test looks at.
func refused(t *testing.T, what string, f func() error) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	err := f()
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Errorf("%s was accepted", what)
	}
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 64<<20 {
		t.Errorf("%s allocated %d MB before it was refused", what, grown>>20)
	}
}

// R3: counts that come from game data are refused before they size an allocation. Each case is one guard.

func craftedMesh(idx uint32) (MeshInfo, MeshLayout, []byte) {
	data := make([]byte, 64)
	binary.LittleEndian.PutUint32(data, idx)
	return MeshInfo{Groups: []MeshGroup{{NumVertices: 1, NumIndices: 1}}}, MeshLayout{NumIndices: 1, IndicesSize: 4, VertexStride: 12}, data
}

func TestHugeVertexCountIsRefused(t *testing.T) {
	info, layout, data := craftedMesh(0)
	info.Groups[0].NumVertices = 3221225472
	refused(t, "a vertex count of 3 billion", func() error { _, err := loadMesh(bytes.NewReader(data), info, layout); return err })
}

func TestHugeIndexCountIsRefused(t *testing.T) {
	info, layout, data := craftedMesh(0)
	info.Groups[0].NumIndices = 3221225472
	refused(t, "an index count of 3 billion", func() error { _, err := loadMesh(bytes.NewReader(data), info, layout); return err })
}

func TestZeroIndexLayoutIsRefused(t *testing.T) {
	info, layout, data := craftedMesh(0)
	layout.NumIndices = 0
	refused(t, "a layout with no indices", func() error { _, err := loadMesh(bytes.NewReader(data), info, layout); return err })
}

func lodFile(count uint32) []byte {
	var b bytes.Buffer
	hdr := Header{}
	hdr.LODGroupListOffset = uint32(binary.Size(hdr))
	binary.Write(&b, binary.LittleEndian, hdr)
	binary.Write(&b, binary.LittleEndian, count)
	return b.Bytes()
}

func TestHugeLODGroupCountIsRefused(t *testing.T) {
	refused(t, "a LOD group count of 4 billion", func() error { _, err := LoadInfo(bytes.NewReader(lodFile(4000000000))); return err })
}

// one LOD group whose footer and entry counts are given
func lodGroupFile(footers, entries uint32) []byte {
	var b bytes.Buffer
	hdr := Header{}
	hdr.LODGroupListOffset = uint32(binary.Size(hdr))
	binary.Write(&b, binary.LittleEndian, hdr)
	binary.Write(&b, binary.LittleEndian, uint32(1)) // one group
	binary.Write(&b, binary.LittleEndian, uint32(8)) // its offset: after the count and this offset
	binary.Write(&b, binary.LittleEndian, [3]uint32{})
	binary.Write(&b, binary.LittleEndian, footers)
	binary.Write(&b, binary.LittleEndian, entries)
	return b.Bytes()
}

func TestHugeLODEntryAndFooterCountsAreRefused(t *testing.T) {
	refused(t, "a LOD entry count of 4 billion", func() error { _, err := LoadInfo(bytes.NewReader(lodGroupFile(0, 4000000000))); return err })
	refused(t, "a LOD footer count of 4 billion", func() error { _, err := LoadInfo(bytes.NewReader(lodGroupFile(4000000000, 0))); return err })
}

func TestHugeLODEntryIndexCountIsRefused(t *testing.T) {
	b := bytes.NewBuffer(lodGroupFile(0, 1))
	binary.Write(b, binary.LittleEndian, uint32(24))       // the entry's offset from the group: right after this list
	binary.Write(b, binary.LittleEndian, [2]float32{1, 0}) // detail
	binary.Write(b, binary.LittleEndian, uint32(4000000000))
	refused(t, "a LOD entry index count of 4 billion", func() error { _, err := LoadInfo(bytes.NewReader(b.Bytes())); return err })
}

// A reader that sits past its end (an offset from the file can put it there) has nothing left; the remaining length
// must not wrap round into a huge number that lets any count through.
func TestFitsCountPastTheEnd(t *testing.T) {
	r := bytes.NewReader(make([]byte, 16))
	r.Seek(1000, 0)
	if err := fitsCount(r, 1<<40, 4); err == nil {
		t.Error("fitsCount accepted 2^40 records past the end")
	}
	if err := fitsCount(r, 0, 4); err != nil {
		t.Errorf("fitsCount refused zero records: %v", err)
	}
	r.Seek(0, 0)
	if err := fitsInData(r, 1<<40, 4); err == nil {
		t.Error("fitsInData accepted 2^40 records in 16 bytes")
	}
}
