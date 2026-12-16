package geometry

import (
	"regexp"
	"strings"
)

// Where a hidden word applies.
const (
	OnMeshName     = 1 << iota // the mesh's own name
	OnMaterialName             // the name of the material a group uses
)

// HiddenRow is one row of the hidden-part table (sprint 8a spec 3b). The
// importer is the reference for "visible", so each row copies it or is backed
// by the check-2 sample.
type HiddenRow struct {
	Word   string
	Where  int
	Source string
	// OnlyWithBody: the word hides a mesh only when the unit also has a mesh
	// that no row hides. A unit whose every mesh carries the word is that
	// prop itself, and the import draws it.
	OnlyWithBody bool
	// Pattern, when set, replaces the plain word match (on the lower-case name).
	Pattern *regexp.Regexp
}

func (r HiddenRow) matches(lower string) bool {
	if r.Pattern != nil {
		return r.Pattern.MatchString(lower)
	}
	return strings.Contains(lower, r.Word)
}

// HiddenTable is the one hidden-part test. A word with no source is not here.
// rubble is on no row: the import shows rubble meshes (36x12 slice, laser
// tower in the check-2 sample). debris hides a mesh name only beside another
// body (spec 3b says no row; the sample shows the import leaves out the
// debris_NN meshes of models that have a body, and draws a prop made only of
// them). cull and c_collision meshes follow the same pattern (hellpod's only
// mesh is c_culling, and the import draws it).
var HiddenTable = []HiddenRow{
	{"gibs", OnMaterialName, "importer extractor/geometry/extractor.go:1127 (IncludeGibs off)", false, nil},
	{"collis", OnMaterialName, "importer extractor/geometry/extractor.go:1131 (IncludeLODS off)", false, nil},
	{"shadow", OnMaterialName, "importer extractor/geometry/extractor.go:1135 (IncludeLODS off)", false, nil},
	{"shadow", OnMeshName, "check-2 sample", false, nil},
	{"cull", OnMeshName, "sample only (check 2: avatar_helldiver: c_culling is not in the import beside a body; hellpod_delivery_system's only mesh, c_culling, is)", true, nil},
	{"c_collis", OnMeshName, "sample only (check 2: avatar_helldiver: the c_collision_* meshes are not in the import; g_bridgeshell_collision is)", true, regexp.MustCompile(`^c_.*collis`)},
	{"debris_NN", OnMeshName, "sample only (check 2): the import leaves out debris, debris_NN meshes of models with a body, and shows generic_debris_* ones", true, regexp.MustCompile(`(^|_)debris\d*(_\d+)?(_lod\d+)?$`)},
}

// HiddenWord returns the first unconditional table word that name carries at
// where, or "".
func HiddenWord(name string, where int) string {
	l := strings.ToLower(name)
	for _, r := range HiddenTable {
		if r.Where&where != 0 && !r.OnlyWithBody && r.matches(l) {
			return r.Word
		}
	}
	return ""
}

// BodyWord reports whether a mesh name carries a word that hides it only
// beside another body.
func BodyWord(name string) string {
	l := strings.ToLower(name)
	for _, r := range HiddenTable {
		if r.Where&OnMeshName != 0 && r.OnlyWithBody && r.matches(l) {
			return r.Word
		}
	}
	return ""
}

// HiddenMesh and HiddenMaterial apply the table to one kind of name.
func HiddenMesh(name string) bool     { return HiddenWord(name, OnMeshName) != "" }
func HiddenMaterial(name string) bool { return HiddenWord(name, OnMaterialName) != "" }
