package geometry

import (
	"testing"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

func TestMeshTableDropsAMeshListedOnlyByItsShadow(t *testing.T) {
	names := map[stingray.ThinHash]string{{Value: 1}: "root", {Value: 2}: "g_skin_01_shadow"}
	info := &unit.Info{Bones: []unit.Bone{
		{NameHash: stingray.ThinHash{Value: 1}, Children: []uint32{1}},
		{NameHash: stingray.ThinHash{Value: 2}, Children: []uint32{}},
	}}
	// A bone with "shadow" in its name and no children adds nothing; give it one.
	info.Bones[1].Children = []uint32{2}
	info.Bones = append(info.Bones, unit.Bone{NameHash: stingray.ThinHash{Value: 3}})
	names[stingray.ThinHash{Value: 3}] = "g_skin_01_shadow"
	table := NewMeshTable(info, func(h stingray.ThinHash) string { return names[h] })
	if table.GameBone != -1 {
		t.Fatalf("game bone %d", table.GameBone)
	}
	if table.Dropped("g_skin_01") {
		t.Error("a mesh that is not in its list is kept")
	}
	if table.Dropped("other_mesh") {
		t.Error("an unlisted mesh is kept")
	}
	if table.Dropped("g_skin_01_shadow") {
		t.Error("the first listed name is kept")
	}
}

func TestSkipsGroupMaterial(t *testing.T) {
	for _, c := range []struct {
		name       string
		gibs, lods bool
		want       bool
	}{
		{"m_gibs_01", false, false, true},
		{"m_gibs_01", true, false, false},
		{"m_collision", false, false, true},
		{"m_shadow", false, false, true},
		{"m_shadow", false, true, false},
		{"m_body", false, false, false},
	} {
		if got := SkipsGroupMaterial(c.name, c.gibs, c.lods); got != c.want {
			t.Errorf("%q gibs=%v lods=%v: %v", c.name, c.gibs, c.lods, got)
		}
	}
}
