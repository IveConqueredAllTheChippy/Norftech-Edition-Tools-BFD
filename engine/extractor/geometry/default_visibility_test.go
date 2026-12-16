package geometry

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

func TestDefaultVisibleTrianglesUsesExportedRegions(t *testing.T) {
	layout := unit.MeshLayout{NumItems: 1, VertexStride: 8, NumIndices: 9, IndicesSize: 18, IndexOffset: 48}
	layout.Items[0] = unit.MeshLayoutItem{Type: unit.ItemUVCoords, Format: unit.FormatVec2F}
	gpu := make([]byte, 66)
	for vertex, u := range []float32{1, 1, 1, 0, 1, 1} {
		binary.LittleEndian.PutUint32(gpu[vertex*8:], math.Float32bits(u))
		binary.LittleEndian.PutUint16(gpu[48+vertex*2:], uint16(vertex))
	}
	for i, index := range []uint16{5, 4, 3} {
		binary.LittleEndian.PutUint16(gpu[60+i*2:], index)
	}
	table := MeshTable{GameBone: 0, Names: map[string][]string{"body": {"body", "body_LOD1"}}}
	mask := datalib.VisibilityMaskComponent{MaskInfos: [64]datalib.VisibilityMaskInfo{
		{Name: stingray.Sum("damaged").Thin(), Index: 1, StartHidden: 1},
	}}
	lookup := func(stingray.ThinHash) string { return "" }
	for _, tc := range []struct {
		name   string
		size   uint32
		want   []int
		masked bool
	}{
		{"body", 6, []int{1}, true},
		{"body", 9, []int{1}, true}, // Blender removes the duplicate with reversed winding.
		{"body", 3, []int{0}, true}, // a sole UDIM has no default_hidden extra
		{"body_LOD1", 6, nil, true},
		{"body", 9, []int{0, 1}, false},
		{"unlisted_culling_mesh", 9, nil, false},
		{"body_LOD1", 9, nil, false}, // only a lower entry, unmasked: the export writes nothing
		{"0x12345678", 9, []int{0, 1}, false},
	} {
		var modelsMask datalib.VisibilityMaskComponent
		if tc.masked {
			modelsMask = mask
		}
		kept, err := DefaultVisibleTriangles(gpu, layout, []unit.MeshGroup{{NumIndices: tc.size}}, nil, tc.name, table, modelsMask, lookup, false)
		if err != nil || !slices.Equal(kept[0], tc.want) {
			t.Errorf("%s with %d indices: got %v, %v; want %v", tc.name, tc.size, kept, err, tc.want)
		}
	}
}
