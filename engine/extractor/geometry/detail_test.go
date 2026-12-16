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
	levels := detailMeshLevels(info, meshes, names)
	if len(levels) != 3 || levels[names[0]] != 1 || levels[names[1]] != 0 || levels[names[2]] != 0 {
		t.Fatalf("unexpected ranked meshes: %v", levels)
	}
	info.LODGroups[0].Entries[0].Indices[0] = 4
	if levels := detailMeshLevels(info, meshes, names); len(levels) != 0 {
		t.Fatalf("ranked meshes with an unresolved index: %v", levels)
	}
}

func TestImportDetailAppliesDataToNamedMeshesOnlyWithoutGameBone(t *testing.T) {
	for _, tc := range []struct {
		bone int
		all  bool
		want int
		skip bool
	}{
		{-1, false, 2, true},
		{-1, true, 2, false},
		{0, false, 0, false},
	} {
		table := MeshTable{GameBone: tc.bone}
		if level, skip := table.importDetail(false, -1, 2, tc.all); level != tc.want || skip != tc.skip {
			t.Errorf("game bone %d, all levels %t: level %d, skip %t", tc.bone, tc.all, level, skip)
		}
	}
}
