package d3d

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// A header that claims far more chunks than the data holds must give an error, not a huge allocation.
func TestParseDXBCRejectsAnImpossibleChunkCount(t *testing.T) {
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.LittleEndian, DXBCHeader{Magic: MAGIC, ChunkCount: 3 << 30}); err != nil {
		t.Fatal(err)
	}
	buf.Write(make([]byte, 16))
	if _, err := ParseDXBC(bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("expected an error for a chunk count that does not fit")
	}
}
