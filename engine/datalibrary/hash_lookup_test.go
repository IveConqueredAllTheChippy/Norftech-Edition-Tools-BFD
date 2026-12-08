package datalib

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestFitsRemaining(t *testing.T) {
	input := bytes.NewReader(make([]byte, 16))
	if err := fitsRemaining(input, 2, 8); err != nil {
		t.Fatal(err)
	}
	if err := fitsRemaining(input, ^uint64(0), 8); err == nil {
		t.Fatal("accepted a count larger than the input")
	}
	if input.Len() != 16 {
		t.Fatal("length validation consumed input")
	}
}

func TestParseHashLookupBounds(t *testing.T) {
	// Empty lists through lookup tree 3, one entry in hash map 5, then the trailer.
	words := []uint32{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 9, 0, 42, 0, 0, 0xDEADBEE7}
	encode := func(words []uint32) *bytes.Reader {
		var input bytes.Buffer
		if err := binary.Write(&input, binary.LittleEndian, words); err != nil {
			t.Fatal(err)
		}
		return bytes.NewReader(input.Bytes())
	}
	got, err := parseHashLookup(encode(words))
	if err != nil || len(got) != 1 || got[9].Value != 42 {
		t.Fatalf("valid lookup = %v, %v", got, err)
	}
	for _, tc := range []struct {
		name  string
		field int
		tree  bool
	}{
		{"parent items", 0, false}, {"first hash list", 1, false}, {"first map", 2, false},
		{"second hash list", 3, false}, {"second map", 4, false}, {"first tree entries", 5, true},
		{"third map", 6, false}, {"second tree entries", 7, true}, {"fourth map", 8, false},
		{"third tree entries", 9, true}, {"fifth map", 10, false}, {"fourth tree entries", 15, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append([]uint32(nil), words[:tc.field]...)
			switch {
			case tc.tree:
				data = append(data, 1, 0, 0, 32) // One tree with an oversized entry count.
			case tc.field == 0:
				data = append(data, 1, 32) // One parent with an oversized item count.
			default:
				data = append(data, 32)
			}
			data = append(data, words[tc.field+1:]...)
			_, err := parseHashLookup(encode(data))
			if err == nil || !strings.Contains(err.Error(), "does not fit in remaining") {
				t.Fatalf("expected a size error, got %v", err)
			}
		})
	}
}
