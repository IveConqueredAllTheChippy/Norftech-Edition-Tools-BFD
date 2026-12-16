package tris

import (
	"testing"

	"github.com/xypwn/filediver/extractor/geometry"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

func th(s string) stingray.ThinHash { return stingray.Sum(s).Thin() }

func mesh(name string, indices ...uint32) Mesh {
	m := Mesh{Name: th(name)}
	for _, n := range indices {
		m.Groups = append(m.Groups, unit.MeshGroup{NumIndices: n})
	}
	return m
}

func lookup(names ...string) NameOf {
	known := map[stingray.ThinHash]string{}
	for _, n := range names {
		known[th(n)] = n
	}
	return func(h stingray.ThinHash) string { return known[h] }
}

func TestHiddenMeshesAreNotVisible(t *testing.T) {
	names := []string{"body", "body_shadow", "cull_mesh", "c_collision_a", "rubble_1", "debris_x"}
	var meshes []Mesh
	for _, n := range names {
		meshes = append(meshes, mesh(n, 30))
	}
	r := Measure(&unit.Info{}, meshes, lookup(names...), lookup())
	if r.Total != 60 || r.Visible != 30 {
		t.Errorf("total %d visible %d, want 60 and 30 (the import shows rubble and debris_x meshes; shadow, cull and c_collision are hidden)", r.Total, r.Visible)
	}
}

func TestPartsThatDifferByANumberStaySeparate(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("body0", 3), mesh("body1", 6)}, lookup("body0", "body1"), lookup())
	if r.Visible != 3 {
		t.Errorf("visible %d, want 3 (1 + 2)", r.Visible)
	}
}

func TestLOD0IsKeptThenUnsuffixedThenLowest(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("a_LOD0", 30), mesh("a_LOD1", 15), mesh("a_LOD2", 6)}, lookup("a_LOD0", "a_LOD1", "a_LOD2"), lookup())
	if r.Visible != 10 || r.LODs != 3 {
		t.Errorf("visible %d lods %d, want 10 and 3", r.Visible, r.LODs)
	}
	r = Measure(&unit.Info{}, []Mesh{mesh("b", 30), mesh("b_LOD1", 15)}, lookup("b", "b_LOD1"), lookup())
	if r.Visible != 10 {
		t.Errorf("unsuffixed must win over LOD1: visible %d", r.Visible)
	}
	r = Measure(&unit.Info{}, []Mesh{mesh("c_LOD2", 6), mesh("c_LOD1", 15)}, lookup("c_LOD2", "c_LOD1"), lookup())
	if r.Visible != 5 {
		t.Errorf("lowest number must win: visible %d", r.Visible)
	}
}

func TestUnknownNamesAreCountedAndKeptUnlessALODGroupDropsThem(t *testing.T) {
	info := &unit.Info{LODGroups: []unit.LODGroup{{Entries: []unit.LODEntry{
		{Indices: []uint32{0}}, // 30 indices
		{Indices: []uint32{1}}, // 90 indices: the richest, listed second
	}}}}
	meshes := []Mesh{mesh("u0", 30), mesh("u1", 90), mesh("lonely", 12)}
	r := Measure(info, meshes, lookup(), lookup())
	if r.UnknownName != 3 {
		t.Errorf("unknown %d, want 3", r.UnknownName)
	}
	if r.Total != 44 || r.Visible != 34 {
		t.Errorf("total %d visible %d, want 44 and 34 (u0 dropped, never u1, lonely kept)", r.Total, r.Visible)
	}
	if r.ByLODGroup != 2 {
		t.Errorf("by lod group %d, want 2", r.ByLODGroup)
	}
}

func TestRichestEntryIsFoundByCountingNotByOrder(t *testing.T) {
	info := &unit.Info{LODGroups: []unit.LODGroup{{Entries: []unit.LODEntry{
		{Detail: struct{ Max, Min float32 }{Max: 100}, Indices: []uint32{0}},
		{Detail: struct{ Max, Min float32 }{Max: 10}, Indices: []uint32{1}},
	}}}}
	r := Measure(info, []Mesh{mesh("x", 3), mesh("y", 300)}, lookup(), lookup())
	if r.Visible != 100 {
		t.Errorf("visible %d, want the richest entry (100)", r.Visible)
	}
	if r.OrderDisagree != 1 {
		t.Errorf("order disagreements %d, want 1", r.OrderDisagree)
	}
}

func TestMaterialsThatAreShadowOrCollisionAreNotCounted(t *testing.T) {
	m := mesh("body", 30, 30)
	m.Materials = []stingray.ThinHash{th("paint"), th("shadow_cast")}
	m.Groups[1].MaterialIdx = 1
	r := Measure(&unit.Info{}, []Mesh{m}, lookup("body"), lookup("paint", "shadow_cast"))
	if r.Visible != 10 || r.Total != 20 {
		t.Errorf("visible %d total %d, want 10 and 20", r.Visible, r.Total)
	}
}

func TestSizeIsTheLongestSideOfTheUnionAndSidesAreSorted(t *testing.T) {
	a := mesh("a", 3)
	a.Header = &unit.MeshHeader{AABB: unit.AABB{Min: [3]float32{0, 0, 0}, Max: [3]float32{1, 2, 3}}, TransformIdx: 0xFFFFFFFF}
	b := mesh("b", 3)
	b.Header = &unit.MeshHeader{AABB: unit.AABB{Min: [3]float32{0, 0, 0}, Max: [3]float32{5, 1, 1}}, TransformIdx: 0xFFFFFFFF}
	r := Measure(&unit.Info{}, []Mesh{a, b}, lookup("a", "b"), lookup())
	if !r.Drawn || r.Sides != [3]float64{5, 3, 2} {
		t.Errorf("sides %v, want [5 3 2]", r.Sides)
	}
}

func TestAMeshWithNoBoxGivesNoSize(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("a", 3)}, lookup("a"), lookup())
	if r.Drawn || r.Visible != 1 {
		t.Errorf("drawn %v visible %d", r.Drawn, r.Visible)
	}
}

func TestExactBoxesBeatTheHeaderAndAMeshWithoutHeaderStillMeasures(t *testing.T) {
	a := mesh("a", 3)
	a.Header = &unit.MeshHeader{AABB: unit.AABB{Min: [3]float32{0, 0, 0}, Max: [3]float32{100, 100, 100}}, TransformIdx: 0xFFFFFFFF}
	a.GroupBoxes = []Box{{Min: [3]float32{0, 0, 0}, Max: [3]float32{1, 2, 3}, OK: true}}
	b := mesh("b", 3) // no header at all
	b.GroupBoxes = []Box{{Min: [3]float32{0, 0, 0}, Max: [3]float32{1, 1, 5}, OK: true}}
	r := Measure(&unit.Info{}, []Mesh{a, b}, lookup("a", "b"), lookup())
	if r.Sides != [3]float64{5, 2, 1} {
		t.Errorf("sides %v, want [5 2 1]", r.Sides)
	}
}

// One test per row of the 3b table: the word in the named place hides, the
// same word in the other place does not.
func TestEveryTableRowHidesWhereItAppliesAndOnlyThere(t *testing.T) {
	for _, row := range geometry.HiddenTable {
		if row.OnlyWithBody {
			continue // tested in TestRubbleAndDebrisHideOnlyBesideABody
		}
		w := "x_" + row.Word + "_y"
		if row.Word == "c_collis" {
			w = "c_collision_stand"
		}
		for _, where := range []int{geometry.OnMeshName, geometry.OnMaterialName} {
			got := geometry.HiddenWord(w, where) == row.Word
			// a later row of the same word may apply at the other place
			other := false
			for _, r2 := range geometry.HiddenTable {
				if r2.Word == row.Word && r2.Where&where != 0 {
					other = true
				}
			}
			if row.Where&where != 0 && !got {
				t.Errorf("%q must hide at %d", w, where)
			}
			if row.Where&where == 0 && !other && got {
				t.Errorf("%q must not hide at %d", w, where)
			}
		}
		if row.Source == "" {
			t.Errorf("row %q has no source", row.Word)
		}
	}
}

func TestGibsMeshNameIsVisibleWithAPlainMaterial(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("forest_tree_04_gibs", 30)}, lookup("forest_tree_04_gibs"), lookup())
	if r.Visible != 10 {
		t.Errorf("a mesh named _gibs is shown by the import: visible %d, want 10", r.Visible)
	}
}

func TestGibsMaterialGroupIsLeftOutAndCounted(t *testing.T) {
	m := mesh("body", 30)
	m.Materials = []stingray.ThinHash{th("tree_gibs_mat")}
	m.Groups[0].MaterialIdx = 0
	r := Measure(&unit.Info{}, []Mesh{m}, lookup("body"), lookup("tree_gibs_mat"))
	if r.Visible != 0 || r.Total != 10 || r.GibsGroups != 1 {
		t.Errorf("visible %d total %d", r.Visible, r.Total)
	}
}

func TestDebrisHidesOnlyBesideABodyAndRubbleNever(t *testing.T) {
	m := mesh("body", 30)
	m.Materials = []stingray.ThinHash{th("debris_mat")}
	r := Measure(&unit.Info{}, []Mesh{m, mesh("wall_rubble", 60), mesh("debris_01", 30)}, lookup("body", "wall_rubble", "debris_01"), lookup("debris_mat"))
	if r.Visible != 30 {
		t.Errorf("visible %d, want 30 (body 10 and rubble 20): beside a body debris meshes are left out, rubble and a debris material are not", r.Visible)
	}
	r = Measure(&unit.Info{}, []Mesh{mesh("debris_02", 60), mesh("debris_01", 30)}, lookup("debris_02", "debris_01"), lookup())
	if r.Visible != 30 {
		t.Errorf("visible %d, want 30 (10 + 20): a prop made only of debris meshes is drawn", r.Visible)
	}
}

func TestLowerCaseLODMeshesAreSeparatePartsLikeTheImport(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("a_lod0", 30), mesh("a_lod1", 15)}, lookup("a_lod0", "a_lod1"), lookup())
	if r.Visible != 15 {
		t.Errorf("visible %d, want 15 (10 + 5): the import shows both", r.Visible)
	}
}

func TestAModelWhoseOnlyMeshIsNamedDebrisIsDrawn(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("generic_debris_small_010", 30)}, lookup("generic_debris_small_010"), lookup())
	if r.Visible != 10 {
		t.Errorf("the debris prop is drawn: visible %d, want 10", r.Visible)
	}
}

func TestCullAndCollisionMeshesAreDrawnWhenTheyAreAllThereIs(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("c_culling", 108)}, lookup("c_culling"), lookup())
	if r.Visible != 36 {
		t.Errorf("visible %d, want 36: a unit made only of a cull mesh is drawn", r.Visible)
	}
	r = Measure(&unit.Info{}, []Mesh{mesh("g_body", 30), mesh("c_culling", 108), mesh("c_collision_stand", 60)}, lookup("g_body", "c_culling", "c_collision_stand"), lookup())
	if r.Visible != 10 {
		t.Errorf("visible %d, want 10: beside a body they are left out", r.Visible)
	}
}

func TestDebrisRowMatchesNumberedDebrisMeshesOnly(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("g_body", 30), mesh("g_generic_debris_large_03", 60), mesh("g_ammocrate_open_01_debris_04", 30)},
		lookup("g_body", "g_generic_debris_large_03", "g_ammocrate_open_01_debris_04"), lookup())
	r2 := Measure(&unit.Info{}, []Mesh{mesh("g_game_mesh", 30), mesh("g_debris", 30)}, lookup("g_game_mesh", "g_debris"), lookup())
	if r2.Visible != 10 {
		t.Errorf("g_debris beside a body: visible %d, want 10", r2.Visible)
	}
	r3 := Measure(&unit.Info{}, []Mesh{mesh("g_chimney", 30), mesh("g_chimney_debris1", 30), mesh("g_chimney_debris2", 30)}, lookup("g_chimney", "g_chimney_debris1", "g_chimney_debris2"), lookup())
	if r3.Visible != 10 {
		t.Errorf("debris1 and debris2 beside a body: visible %d, want 10", r3.Visible)
	}
	if r.Visible != 30 || r.NameHidden["debris_NN"] != [2]int{1, 0} {
		t.Errorf("visible %d hidden %v, want 30 (body 10 + generic_debris 20) and one debris_NN mesh", r.Visible, r.NameHidden)
	}
}

func TestNameClassSplitsTheTally(t *testing.T) {
	for name, want := range map[string]string{"a_shadow": "shadow", "a_cull": "cull", "c_collision": "c_collis", "a_collision": "collis", "a_gibs": "gibs", "a_rubble": "rubble", "a_debris": "debris_NN", "generic_debris_large_03": "debris", "a_debris_02": "debris_NN", "a_LOD1": "lod_suffix", "a": "other"} {
		if got := NameClass(name); got != want {
			t.Errorf("NameClass(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTerrainTrianglesAndSizeFollowTheImportersFormula(t *testing.T) {
	const res = 4
	data := make([]byte, 2*res*res) // all zero: flat at the lowest height
	data[2] = 0xff
	data[3] = 0xff // one vertex at the top
	ti := unit.TerrainInfo{AABB: unit.AABB{Min: [3]float32{0, 0, 0}, Max: [3]float32{8, 8, 2}}, HeightmapData: data,
		Textures: []unit.TerrainTexture{{Resolution: res}}}
	r := Measure(&unit.Info{TerrainInfos: []unit.TerrainInfo{ti}}, nil, lookup(), lookup())
	if !r.Terrain || r.TerrainRes != res || r.Total != 2*(res-1)*(res-1) || r.Visible != r.Total {
		t.Errorf("terrain result %+v", r)
	}
	if r.Sides != [3]float64{6, 6, 2} {
		t.Errorf("sides %v, want [6 6 2] (8 * 3/4 across, the full height range 2)", r.Sides)
	}
	ti.Textures[0].Resolution = 5 // does not match the heightmap: the importer builds nothing
	r = Measure(&unit.Info{TerrainInfos: []unit.TerrainInfo{ti}}, nil, lookup(), lookup())
	if !r.Terrain || r.Total != 0 || r.TerrainRes != 0 {
		t.Errorf("unreadable terrain must be flagged and counted as 0: %+v", r)
	}
}

// A LOD group's indices are positions in the unit's own mesh list; meshes read
// through a geometry group come in another order and are matched by name hash.
func TestLODGroupIndicesFollowTheUnitsOwnMeshOrder(t *testing.T) {
	info := &unit.Info{
		MeshInfos: []unit.MeshInfo{{Header: unit.MeshHeader{MeshName: th("u_big")}}, {Header: unit.MeshHeader{MeshName: th("u_small")}}, {Header: unit.MeshHeader{MeshName: th("u_other")}}},
		LODGroups: []unit.LODGroup{{Entries: []unit.LODEntry{{Indices: []uint32{0}}, {Indices: []uint32{1}}}}},
	}
	// the geometry group lists them in another order: other, small, big
	meshes := []Mesh{mesh("u_other", 12), mesh("u_small", 30), mesh("u_big", 90)}
	r := Measure(info, meshes, lookup(), lookup())
	if r.Visible != 34 {
		t.Errorf("visible %d, want 34 (big 30 + other 4; small is the dropped LOD)", r.Visible)
	}
}

// ef04cb84d097a497: g_body has twice the triangles of g_body_LOD0. The export
// and the fork's renderer take the plain mesh when both exist.
func TestThePlainMeshComesBeforeLOD0(t *testing.T) {
	r := Measure(&unit.Info{}, []Mesh{mesh("body_LOD0", 150), mesh("body", 300)}, lookup("body_LOD0", "body"), lookup())
	if r.Visible != 100 {
		t.Errorf("visible %d, want the plain mesh's 100", r.Visible)
	}
}

func TestSelectedAreTheMeshesTheImportShowsAndLabelsAreUnique(t *testing.T) {
	info := &unit.Info{}
	meshes := []Mesh{mesh("wall", 30), mesh("wall_shadow", 30), mesh("rock_a", 12)}
	r := Measure(info, meshes, lookup("wall", "wall_shadow", "rock_a"), lookup())
	if len(r.Selected) != 2 || r.Selected[0] != 0 || r.Selected[1] != 2 {
		t.Fatalf("selected %v, want the wall and the rock (the shadow is hidden)", r.Selected)
	}
	twins := []Mesh{mesh("rock", 12), mesh("rock", 12), mesh("tree", 12)}
	labels := Labels(twins, []int{0, 1, 2}, lookup("rock", "tree"))
	if labels[0] == labels[1] || labels[2] != "tree" {
		t.Errorf("labels %v: a repeated name needs its own, a single one stays as it is", labels)
	}
	unknown := Labels([]Mesh{mesh("x", 3)}, []int{0}, lookup())
	if len(unknown[0]) != 8 {
		t.Errorf("an unknown name is its hash in hex: %q", unknown[0])
	}
}
