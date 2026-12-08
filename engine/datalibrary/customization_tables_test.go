package datalib

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestReadPiecesBounds(t *testing.T) {
	for _, size := range []int{0, 8, 40, 56, 71, 1 << 30} {
		if _, err := readPieces(DLArray{Count: 1}, bytes.NewReader(nil), 0, size); err == nil {
			t.Errorf("accepted piece size %d", size)
		}
	}
	for _, size := range []int{72, 96, PieceInfoSize} {
		data := bytes.NewReader(make([]byte, size))
		if got, err := readPieces(DLArray{Count: 1}, data, 0, size); err != nil || len(got) != 1 {
			t.Errorf("piece size %d: got %d pieces, %v", size, len(got), err)
		}
		if _, err := readPieces(DLArray{Count: 1 << 62}, data, 0, size); err == nil {
			t.Errorf("accepted out-of-range count at piece size %d", size)
		}
	}
}

func TestPassiveSettingsLayouts(t *testing.T) {
	size, ok := TypeSizeFromTypelib(nil, Sum("HelldiverCustomizationPassiveBonusSettings"))
	if !ok || size < binary.Size(rawHelldiverCustomizationPassiveBonusSettings{}) {
		t.Fatalf("bad size %d for current passive layout", size)
	}
	for _, layout := range []int{32, 48, size} {
		data := make([]byte, layout)
		binary.LittleEndian.PutUint32(data, 12)
		if layout >= 48 {
			binary.LittleEndian.PutUint64(data[40:], 2)
		}
		got, err := readPassiveSettings(bytes.NewReader(data), layout, size)
		if err != nil || got.PassiveBonus != 12 || (layout >= 48 && got.StatModifierCount != 2) {
			t.Errorf("passive layout %d: got %+v, %v", layout, got, err)
		}
	}
}

func TestTypeSizeFromTypelibBounds(t *testing.T) {
	data := make([]byte, 76)
	copy(data, "LTLD")
	binary.LittleEndian.PutUint32(data[8:], 1)
	binary.LittleEndian.PutUint32(data[36:], 10)
	binary.LittleEndian.PutUint32(data[52:], 72)
	if got, ok := TypeSizeFromTypelib(data, 10); !ok || got != 72 {
		t.Fatalf("got %d, %v", got, ok)
	}
	binary.LittleEndian.PutUint32(data[8:], ^uint32(0))
	if _, ok := TypeSizeFromTypelib(data, 10); ok {
		t.Fatal("accepted an out-of-range type count")
	}
}
