package meshread

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/xypwn/filediver/stingray/unit"
)

// crafted returns a one-group mesh whose single index is idx, with 8 bytes of GPU data.
func crafted(idx uint32) (unit.MeshInfo, unit.MeshLayout, []byte) {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint32(data, idx)
	info := unit.MeshInfo{Groups: []unit.MeshGroup{{NumVertices: 1, NumIndices: 1}}}
	layout := unit.MeshLayout{NumIndices: 1, IndicesSize: 4, VertexStride: 12}
	return info, layout, data
}

func load(info unit.MeshInfo, layout unit.MeshLayout, data []byte) error {
	_, err := loadMesh(bytes.NewReader(data), &unit.Info{}, info, layout, nil)
	return err
}

// R3: counts that come from game data are refused before they size an allocation.
func TestHostileCountsAreErrors(t *testing.T) {
	// the largest vertex the index buffer names is far beyond what 8 bytes of GPU data can hold
	info, layout, data := crafted(0xFFFFFFF0)
	if err := load(info, layout, data); err == nil {
		t.Error("a vertex index of 4 billion was accepted")
	}
	info, layout, data = crafted(0)
	layout.NumIndices = 0
	if err := load(info, layout, data); err == nil {
		t.Error("a layout with no indices was accepted")
	}
	info, layout, data = crafted(0)
	layout.NumItems = 1000
	if err := load(info, layout, data); err == nil {
		t.Error("a layout with 1000 items was accepted")
	}
	info, layout, data = crafted(0)
	layout.NumItems = 1
	layout.Items[0].Type = unit.ItemUVCoords
	layout.Items[0].Layer = 1 << 30
	if _, _, _, err := layerCounts(layout); err == nil {
		t.Error("a billion UV layers were accepted")
	}
	layout.Items[0].Layer = maxLayers - 1
	if uv, _, _, err := layerCounts(layout); err != nil || uv != maxLayers {
		t.Errorf("the highest allowed layer was refused: %d %v", uv, err)
	}
}

// Groups of one mesh share a vertex buffer, so the sum of their counts may be larger than the data; only a group
// that reaches past the data is refused.
func TestGroupsSharingVerticesAreAccepted(t *testing.T) {
	data := make([]byte, 1200)
	info := unit.MeshInfo{Groups: []unit.MeshGroup{
		{NumVertices: 90, NumIndices: 3},
		{NumVertices: 90, NumIndices: 3, IndexOffset: 3},
	}}
	layout := unit.MeshLayout{NumIndices: 6, IndicesSize: 24, VertexStride: 12}
	if err := load(info, layout, data); err != nil {
		t.Fatalf("two groups of 90 vertices over 1,200 bytes (they overlap): %v", err)
	}
	info.Groups[1].VertexOffset = 20 // now its range ends at vertex 110: 1,320 bytes
	if err := load(info, layout, data); err == nil {
		t.Fatal("a group that reaches past the data was accepted")
	}
}

func TestMeshIDPastTheEndIsAnError(t *testing.T) {
	info, layout, data := crafted(0)
	_, err := LoadMeshes(bytes.NewReader(data), &unit.Info{}, []unit.MeshInfo{info}, []unit.MeshLayout{layout}, nil, []uint32{1})
	if err == nil {
		t.Fatal("mesh ID 1 of 1 mesh was accepted")
	}
}

// A bone remap that names a bone the skeleton map or the unit does not hold is left alone, not a panic.
func TestBoneRemapOutOfRangeIsNotAPanic(t *testing.T) {
	data := make([]byte, 64)
	info := unit.MeshInfo{Groups: []unit.MeshGroup{{NumVertices: 1, NumIndices: 1}}}
	layout := unit.MeshLayout{NumItems: 1, NumIndices: 1, IndicesSize: 4, VertexStride: 4, IndexOffset: 16}
	layout.Items[0] = unit.MeshLayoutItem{Type: unit.ItemBoneIdx, Format: unit.FormatVec4S8}
	for name, sm := range map[string]unit.SkeletonMap{
		"remap names a missing bone index": {RemapList: [][]uint32{{5}}},
		"bone index names a missing bone":  {BoneIndices: []uint32{7}, RemapList: [][]uint32{{0}}},
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: panic: %v", name, r)
				}
			}()
			unitInfo := &unit.Info{SkeletonMaps: []unit.SkeletonMap{sm}}
			if _, err := loadMesh(bytes.NewReader(data), unitInfo, info, layout, nil); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}()
	}
}

func TestLayoutIndexPastTheEndIsAnError(t *testing.T) {
	info, layout, data := crafted(0)
	info.Header.LayoutIdx = 5
	_, err := LoadMeshes(bytes.NewReader(data), &unit.Info{}, []unit.MeshInfo{info}, []unit.MeshLayout{layout}, nil, []uint32{0})
	if err == nil {
		t.Fatal("layout index 5 of 1 layout was accepted")
	}
}
