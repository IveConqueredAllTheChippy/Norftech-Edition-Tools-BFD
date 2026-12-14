package geometry

import "testing"

func TestSkipsLowerLOD(t *testing.T) {
	// A unit without a game bone lists only the shadow child of its mesh: the mesh stays.
	if skipsLowerLOD([]string{"g_skin_01_shadow"}, "g_skin_01") {
		t.Error("a mesh that is not in its list was dropped")
	}
	list := []string{"g_body", "g_body_LOD1", "g_body_LOD2"}
	if skipsLowerLOD(list, "g_body") {
		t.Error("the first name of a list is kept")
	}
	if !skipsLowerLOD(list, "g_body_LOD1") {
		t.Error("a lower level of a listed mesh is dropped")
	}
}
