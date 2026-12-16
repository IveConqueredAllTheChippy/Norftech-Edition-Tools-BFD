package previews

import (
	"testing"

	"github.com/xypwn/filediver/stingray/speedtree"
)

func TestSpeedtreeMeshesChecksTheRange(t *testing.T) {
	info := &speedtree.SpeedTreeInfo{MeshDefinitions: make([]speedtree.MeshDefinition, 10)}
	for _, c := range []speedtree.IndexDefinition{
		{MeshOffset: 0, MeshCount: 3221225472},
		{MeshOffset: 4294967295, MeshCount: 2},
		{MeshOffset: 9, MeshCount: 2},
		{MeshOffset: 1, MeshCount: 0},
	} {
		if m, err := speedtreeMeshes(info, c); err == nil || m != nil {
			t.Fatalf("hostile range %+v passed", c)
		}
	}
	m, err := speedtreeMeshes(info, speedtree.IndexDefinition{MeshOffset: 2, MeshCount: 8})
	if err != nil || len(m) != 8 {
		t.Fatalf("good range refused: %v %d", err, len(m))
	}
}

func TestNormalLutChecksTheSize(t *testing.T) {
	raw := make([]byte, 16*4)
	if _, err := normalLut(1<<31, 1<<31, raw); err == nil {
		t.Fatal("a huge image size passed")
	}
	if _, err := normalLut(-1, 4, raw); err == nil {
		t.Fatal("a negative size passed")
	}
	if _, err := normalLut(-1, -1, raw); err == nil {
		t.Fatal("two negative sizes (a positive product) passed")
	}
	if _, err := normalLut(2, 4, raw); err == nil {
		t.Fatal("a size larger than the bytes passed")
	}
	lut, err := normalLut(2, 2, raw)
	if err != nil || len(lut) != 4 {
		t.Fatalf("good size refused: %v %d", err, len(lut))
	}
}
