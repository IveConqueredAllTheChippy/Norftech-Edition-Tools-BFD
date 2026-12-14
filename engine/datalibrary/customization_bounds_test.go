package datalib

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/xypwn/filediver/stingray"
)

// emptyLookup returns a valid hash lookup with no entries: some empty counts, then the end marker. The
// parser has about a dozen counts; the test finds how many by trying (see lookupWithCounts).
var emptyLookupCounts = 12

func lookupWithCounts(n int) []byte {
	data := make([]byte, 4*n+4)
	binary.LittleEndian.PutUint32(data[4*n:], 0xDEADBEE7)
	return data
}

func emptyLookup(stingray.FileID, stingray.DataType) ([]byte, bool, error) {
	return lookupWithCounts(emptyLookupCounts), true, nil
}

func findEmptyLookup(t *testing.T) {
	t.Helper()
	for n := 4; n <= 40; n++ {
		emptyLookupCounts = n
		if _, err := ParseUnitCustomizationSettings(emptyLookup, nil); err == nil || !strings.Contains(err.Error(), "hash lookup:") && !strings.Contains(err.Error(), "parsing hash lookup") {
			return
		}
	}
	t.Fatal("could not build an empty hash lookup")
}

// mustNotPanic runs parse and fails the test if it panics. An error is fine; a panic or a huge
// allocation from an unchecked count is not.
func mustNotPanic(t *testing.T, what string, parse func() error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: panic: %v", what, r)
		}
	}()
	_ = parse()
}

func TestUnitCustomizationSurvivesBrokenTables(t *testing.T) {
	saved := unitCustomizationSettings
	defer func() { unitCustomizationSettings = saved }()
	findEmptyLookup(t)
	parse := func() error {
		_, err := ParseUnitCustomizationSettings(emptyLookup, nil)
		return err
	}
	// The stub must get the parser as far as the table, or the cases below prove nothing: with the real
	// table and a lookup that has no names, every skin is left out but the collections are read.
	if groups, err := ParseUnitCustomizationSettings(emptyLookup, nil); err != nil || len(groups) == 0 {
		t.Fatalf("the stub did not reach the table: %d groups, %v", len(groups), err)
	}
	// Cut the table at many lengths.
	for _, n := range []int{0, 3, 4, 8, 40, 100, len(saved) / 4, len(saved) / 2, len(saved) - 1} {
		unitCustomizationSettings = saved[:n]
		mustNotPanic(t, "cut", parse)
	}
	// Put a huge number in every 8-byte slot in turn, one at a time, over the first part of the table.
	for off := 0; off+8 <= len(saved); off += 8 {
		broken := bytes.Clone(saved)
		binary.LittleEndian.PutUint64(broken[off:], 1<<40)
		unitCustomizationSettings = broken
		mustNotPanic(t, "huge value", parse)
	}
}

func TestWeaponCustomizationSurvivesBrokenTables(t *testing.T) {
	saved := weaponCustomizationSettings
	savedParsed := parsedWeaponCustomizationSettings
	defer func() { weaponCustomizationSettings, parsedWeaponCustomizationSettings = saved, savedParsed }()
	findEmptyLookup(t)
	parse := func() error {
		parsedWeaponCustomizationSettings = nil
		_, err := ParseWeaponCustomizationSettings(emptyLookup, nil)
		return err
	}
	for _, n := range []int{0, 3, 4, 8, 40, 100, len(saved) / 4, len(saved) / 2, len(saved) - 1} {
		weaponCustomizationSettings = saved[:n]
		mustNotPanic(t, "cut", parse)
	}
	for off := 0; off+8 <= len(saved); off += 8 {
		broken := bytes.Clone(saved)
		binary.LittleEndian.PutUint64(broken[off:], 1<<40)
		weaponCustomizationSettings = broken
		mustNotPanic(t, "huge value", parse)
	}
}

func TestCheckTableRange(t *testing.T) {
	for _, c := range []struct {
		length        int
		base          int64
		offset, count uint64
		size          int
		ok            bool
	}{
		{100, 0, 0, 10, 10, true}, {100, 0, 0, 11, 10, false}, {100, 20, 80, 0, 1, true},
		{100, 20, 81, 0, 1, false}, {100, 101, 0, 0, 1, false}, {100, -1, 0, 0, 1, false},
		{100, 0, 1 << 63, 0, 1, false}, {100, 0, ^uint64(0), 0, 8, true}, {100, 0, ^uint64(0), 1, 8, false}, {100, 0, 0, 1 << 63, 8, false},
	} {
		if err := checkTableRange(c.length, c.base, c.offset, c.count, c.size); (err == nil) != c.ok {
			t.Errorf("%+v: err = %v", c, err)
		}
	}
}
