package geometry

import (
	"testing"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

func TestSharedGeometryDetailKeepsHighestLevelAndUnlistedMesh(t *testing.T) {
	info := &unit.Info{
		GeometryGroup: stingray.Sum("shared"),
		LODGroups: []unit.LODGroup{{Entries: []unit.LODEntry{
			{Indices: []uint32{0, 1}},
			{Indices: []uint32{1, 2}},
		}}},
	}
	meshes := []MeshInfo{
		{Groups: []unit.MeshGroup{{NumIndices: 30}}},
		{Groups: []unit.MeshGroup{{NumIndices: 12}}},
		{Groups: []unit.MeshGroup{{NumIndices: 60}}},
		{Groups: []unit.MeshGroup{{NumIndices: 90}}},
	}
	names := []stingray.ThinHash{{Value: 1}, {Value: 2}, {Value: 3}, {Value: 4}}
	omitted := omittedDetailMeshes(info, meshes, names)
	if len(omitted) != 1 || !omitted[names[0]] {
		t.Fatalf("unexpected omitted meshes: %v", omitted)
	}
	info.LODGroups[0].Entries[0].Indices[0] = 4
	if omitted := omittedDetailMeshes(info, meshes, names); len(omitted) != 0 {
		t.Fatalf("omitted meshes with an unresolved index: %v", omitted)
	}
}
