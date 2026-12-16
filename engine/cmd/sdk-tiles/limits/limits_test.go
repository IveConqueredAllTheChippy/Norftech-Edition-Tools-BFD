package limits

import "testing"

// R3: a count of 3,221,225,472 (the 0.3.1 material case) is an error, not an allocation.
func TestHugeCountsAreErrors(t *testing.T) {
	const huge = uint64(3221225472)
	if err := Fit(huge, 4, 1<<20); err == nil {
		t.Error("Fit accepted a huge count")
	}
	if err := Fit(1<<63, 16, ^uint64(0)); err == nil {
		t.Error("Fit accepted a count that overflows count*size")
	}
	if err := Fit(10, 4, 40); err != nil {
		t.Errorf("exact fit refused: %v", err)
	}
	if err := Range(0, uint32(huge), 100); err == nil {
		t.Error("Range accepted a huge count")
	}
	if err := Range(^uint32(0), 2, 100); err == nil {
		t.Error("Range accepted an offset+count overflow")
	}
	if err := Range(2, 3, 5); err != nil {
		t.Errorf("exact range refused: %v", err)
	}
}
