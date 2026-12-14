package datalib

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/xypwn/filediver/stingray"
)

func mountRow(l mountLayout, size int) []byte {
	row := make([]byte, size)
	for i := 0; i < l.arrayLen; i++ {
		at := l.arrayOffset + i*l.arrayStride
		binary.LittleEndian.PutUint64(row[at+l.path:], uint64(100+i))
		binary.LittleEndian.PutUint32(row[at+l.attach:], uint32(200+i))
		binary.LittleEndian.PutUint32(row[at+l.side:], uint32(i%3))
		binary.LittleEndian.PutUint32(row[at+l.name:], uint32(300+i))
	}
	for i := l.arrayOffset + l.arrayStride*l.arrayLen; i < size; i++ {
		row[i] = 0xAA // trailing members of newer tables must not disturb the infos
	}
	return row
}

func TestMountRowsBothSizes(t *testing.T) {
	l, err := readMountLayout(typelib)
	if err != nil {
		t.Fatal(err)
	}
	if l.arrayLen != 5 || l.arrayStride != 24 {
		t.Fatalf("embedded layout: %+v", l)
	}
	for _, size := range []int{120, 128} {
		got, err := l.decode(mountRow(l, size))
		if err != nil {
			t.Fatalf("row size %d: %v", size, err)
		}
		for i, info := range got.Infos {
			want := MountInfo{Path: stingray.Hash{Value: uint64(100 + i)}, AttachNode: stingray.ThinHash{Value: uint32(200 + i)},
				MountSide: got.Infos[i].MountSide, Name: stingray.ThinHash{Value: uint32(300 + i)}}
			if info != want || uint32(info.MountSide) != uint32(i%3) {
				t.Errorf("row size %d info %d: %+v", size, i, info)
			}
		}
	}
	if _, err := l.decode(make([]byte, 119)); err == nil {
		t.Error("accepted a row shorter than its infos")
	}
}

func TestEmbeddedMountsDecode(t *testing.T) {
	mounts, err := ParseMountComponentsFromData(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries := 0
	for _, m := range mounts {
		for _, info := range m.Infos {
			if info.Path.Value != 0 {
				entries++
			}
		}
	}
	t.Logf("embedded: %d components, %d entries", len(mounts), entries)
	if len(mounts) == 0 || entries == 0 {
		t.Fatal("no mounts decoded from the embedded table")
	}
}

func TestElementStride(t *testing.T) {
	if got, err := elementStride(120, 5); err != nil || got != 24 {
		t.Errorf("120/5: %d, %v", got, err)
	}
	if _, err := elementStride(121, 5); err == nil {
		t.Error("accepted a size that is not a multiple of the count")
	}
}

func TestMountsRefuse32Bit(t *testing.T) {
	data := make([]byte, len(entities))
	copy(data, entities)
	signature := append([]byte("LDLD\x01\x00\x00\x00"), make([]byte, 4)...)
	binary.LittleEndian.PutUint32(signature[8:], uint32(Sum("MountComponentData")))
	at := bytes.Index(data, signature)
	if at < 0 {
		t.Fatal("no mount instance in the embedded table")
	}
	var header DLSubdataHeader
	if _, err := binary.Decode(data[at:], binary.LittleEndian, &header); err != nil || header.Is64Bit == 0 {
		t.Fatalf("expected a 64-bit instance: %v", err)
	}
	// Clear the instance's 64-bit flag by re-encoding its header.
	header.Is64Bit = 0
	if _, err := binary.Encode(data[at:], binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMountComponentsFromData(data, nil); err == nil {
		t.Error("accepted a 32-bit mount instance")
	}
}
