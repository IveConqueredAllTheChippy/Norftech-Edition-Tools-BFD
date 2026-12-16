package material

import (
	"bytes"
	"testing"
)

// A reader past its end has nothing left: the remaining length must not wrap round.
func TestFitsCountPastTheEnd(t *testing.T) {
	r := bytes.NewReader(make([]byte, 16))
	r.Seek(1000, 0)
	if err := fitsCount(r, 1<<40, 4); err == nil {
		t.Error("fitsCount accepted 2^40 records past the end")
	}
	if err := fitsCount(r, 0, 4); err != nil {
		t.Errorf("fitsCount refused zero records: %v", err)
	}
}
