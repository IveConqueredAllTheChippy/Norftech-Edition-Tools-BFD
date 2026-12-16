// Package tris counts a unit's triangles and measures its size.
//
// Written from the sprint 8a spec, section 2, and the researcher's
// readings of how the importer picks meshes. No code from any third-party fork is
// used. Licence: BSD-3-Clause, like the rest of this engine folder.
//
// One selection of "what is drawn" serves the visible count, the size and the
// framing, so they cannot disagree with each other.
package tris

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"

	"github.com/xypwn/filediver/extractor/geometry"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// Box is a bounding box in a mesh's own space.
type Box struct {
	Min, Max [3]float32
	OK       bool // false: the reader could not measure it
}

// Mesh is one mesh of a unit as the reader found it.
type Mesh struct {
	// GroupBoxes, when present, has one entry per group: the box around the
	// vertices that group's indices use. It is exact; the header's box is only
	// a fallback, and is looser (it can include parts that are never drawn).
	GroupBoxes []Box
	Name       stingray.ThinHash
	Groups     []unit.MeshGroup
	Materials  []stingray.ThinHash
	// Header is the unit's own header for this mesh (bounding box, transform
	// bone). Nil when the unit has none for it.
	Header *unit.MeshHeader
}

// NameOf resolves a mesh or material name hash. It returns "" when unknown.
type NameOf func(stingray.ThinHash) string

// Result is what Measure finds out about one unit.
type Result struct {
	Total       uint64 // triangles of every mesh, every LOD, hidden or not
	Visible     uint64 // triangles of what is drawn
	Meshes      int    // meshes in the unit
	UnknownName int    // meshes whose name cannot be read; never dropped by name
	ByLODGroup  int    // unknown-name meshes whose fate the LOD groups decided
	LODs        int    // most detail levels of any one part
	Sides       [3]float64
	HeaderSpan  float64 // longest side of the transformed header boxes for selected meshes
	Terrain     bool    // the unit holds terrain; its box is in Sides
	TerrainRes  int     // heightmap resolution of the last terrain the importer can build, else 0
	GibsGroups  int     // drawn-mesh groups left out for a gibs material
	// Selected lists, by position, the meshes the import shows: after the hidden-word table, the LOD choice and
	// the material groups the importer leaves out, only those that still have a drawn group.
	Selected []int
	// NameHidden counts, per mesh-name word, the meshes the table hides: [0]
	// those no material row hides as well, [1] those it also hides.
	NameHidden    map[string][2]int
	OrderDisagree int // LOD groups where the most triangles are not the entry the detail value ranks first
	// Drawn is false when no visible mesh has a bounding box.
	Drawn bool
}

// The suffix is case-sensitive: the import shows meshes named _lod1, _lod2 as
// parts of their own (check-2: streetlight_malfunctioning, se_city_info_stand_med_01a).
var lodSuffix = regexp.MustCompile(`_LOD(\d+)$`)

// NameClass names the kind of a mesh name for the census tally of MeshType:
// the first word of the table that hides a mesh name, else collis, gibs,
// rubble or debris (in no unconditional mesh-name row, counted for the split), else an LOD
// suffix, else other. It decides nothing.
func NameClass(name string) string {
	if w := geometry.HiddenWord(name, geometry.OnMeshName); w != "" {
		return w
	}
	l := strings.ToLower(name)
	if w := geometry.BodyWord(name); w != "" {
		return w
	}
	for _, w := range []string{"collis", "gibs", "rubble", "debris"} {
		if strings.Contains(l, w) {
			return w
		}
	}
	if lodSuffix.MatchString(name) {
		return "lod_suffix"
	}
	return "other"
}

// hasDrawnGroup reports whether a mesh has a group no material row hides.
func hasDrawnGroup(m Mesh, materialName NameOf) bool {
	for _, g := range m.Groups {
		if int(g.MaterialIdx) >= len(m.Materials) || !geometry.HiddenMaterial(materialName(m.Materials[g.MaterialIdx])) {
			return true
		}
	}
	return false
}

func groupTriangles(groups []unit.MeshGroup, skip func(unit.MeshGroup) bool) uint64 {
	var n uint64
	for _, g := range groups {
		if skip != nil && skip(g) {
			continue
		}
		n += uint64(g.NumIndices) / 3
	}
	return n
}

// lodRank orders the entries of one named part: the part without a suffix
// first, then LOD0, then the lowest number. The plain mesh comes before LOD0
// as in the export's mesh table and the fork's renderer (ef04cb84d097a497:
// g_body has twice the triangles of g_body_LOD0). An earlier rule had LOD0 first.
func lodRank(name string) (base string, rank int, suffixed bool) {
	m := lodSuffix.FindStringSubmatch(name)
	if m == nil {
		return name, 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return strings.TrimSuffix(name, m[0]), 1 + n, true
}

func detailLevels(info *unit.Info, meshes []Mesh) (map[int]int, int) {
	entries := make([]unit.DetailMesh, len(meshes))
	for i, mesh := range meshes {
		entries[i] = unit.DetailMesh{Name: mesh.Name, Groups: mesh.Groups}
	}
	return unit.RankDetail(info, entries)
}

// Measure counts triangles and measures size. meshes are the unit's meshes in
// the order the LOD groups index them.
func Measure(info *unit.Info, meshes []Mesh, meshName, materialName NameOf) Result {
	r := Result{}
	r.Meshes = len(meshes)
	names := make([]string, len(meshes))
	for i, m := range meshes {
		names[i] = meshName(m.Name)
		r.Total += groupTriangles(m.Groups, nil)
		if names[i] == "" {
			r.UnknownName++
		}
	}
	levels, disagree := detailLevels(info, meshes)
	table := geometry.NewMeshTable(info, meshName)
	r.OrderDisagree = disagree
	for _, g := range info.LODGroups {
		r.LODs = max(r.LODs, len(g.Entries))
	}

	// A mesh name with a body-only word hides only if some other mesh is a body.
	bodyExists := false
	for i, name := range names {
		if name == "" && levels[i] == 0 && hasDrawnGroup(meshes[i], materialName) || (name != "" && !geometry.HiddenMesh(name) && geometry.BodyWord(name) == "") {
			bodyExists = true
			break
		}
	}
	hiddenName := func(name string) bool {
		return geometry.HiddenMesh(name) || (bodyExists && geometry.BodyWord(name) != "")
	}
	hiddenMaterial := func(m Mesh, g unit.MeshGroup) bool {
		return int(g.MaterialIdx) < len(m.Materials) && geometry.HiddenMaterial(materialName(m.Materials[g.MaterialIdx]))
	}

	// Named parts: one entry per base name, the best by rank.
	type pick struct{ idx, rank int }
	chosen := map[string]pick{}
	variants := map[string]int{}
	for i, name := range names {
		if name == "" || hiddenName(name) {
			continue
		}
		base, rank, _ := lodRank(name)
		variants[base]++
		if p, ok := chosen[base]; !ok || rank < p.rank {
			chosen[base] = pick{i, rank}
		}
	}
	for _, n := range variants {
		r.LODs = max(r.LODs, n)
	}

	var box [2]mgl32.Vec3
	haveBox := false
	grow := func(lo, hi mgl32.Vec3) {
		if !haveBox {
			box, haveBox = [2]mgl32.Vec3{lo, hi}, true
			return
		}
		for a := 0; a < 3; a++ {
			box[0][a] = min(box[0][a], lo[a])
			box[1][a] = max(box[1][a], hi[a])
		}
	}
	var headerLo, headerHi mgl32.Vec3
	haveHeader := false
	for i, m := range meshes {
		name := names[i]
		switch {
		case name == "":
			if _, grouped := levels[i]; grouped {
				r.ByLODGroup++
			}
			if levels[i] > 0 {
				continue
			}
		case hiddenName(name):
			w := geometry.HiddenWord(name, geometry.OnMeshName)
			if w == "" {
				w = geometry.BodyWord(name)
			}
			c := r.NameHidden[w]
			if hasDrawnGroup(m, materialName) {
				c[0]++
			} else {
				c[1]++
			}
			if r.NameHidden == nil {
				r.NameHidden = map[string][2]int{}
			}
			r.NameHidden[w] = c
			continue
		default:
			base, _, _ := lodRank(name)
			if level, grouped := levels[i]; table.GameBone == -1 && grouped {
				if level > 0 || table.Dropped(name) {
					continue
				}
			} else if chosen[base].idx != i {
				continue
			}
		}
		visible := groupTriangles(m.Groups, func(g unit.MeshGroup) bool {
			if hiddenMaterial(m, g) {
				if geometry.HiddenWord(materialName(m.Materials[g.MaterialIdx]), geometry.OnMaterialName) == "gibs" {
					r.GibsGroups++
				}
				return true
			}
			return false
		})
		r.Visible += visible
		if visible > 0 {
			r.Selected = append(r.Selected, i)
		}
		if visible > 0 && m.Header != nil {
			lo, hi := transformedBox(info, m, Box{Min: m.Header.Min, Max: m.Header.Max, OK: true})
			if !haveHeader {
				headerLo, headerHi, haveHeader = lo, hi, true
			} else {
				for axis := range lo {
					headerLo[axis] = min(headerLo[axis], lo[axis])
					headerHi[axis] = max(headerHi[axis], hi[axis])
				}
			}
		}
		for _, b := range drawnBoxes(m, func(g unit.MeshGroup) bool { return hiddenMaterial(m, g) }) {
			lo, hi := transformedBox(info, m, b)
			grow(lo, hi)
		}
	}
	// Terrain: the importer builds one sheet per terrain from its heightmap
	// (unit.LoadTerrain): res x res vertices, two triangles per cell.
	for _, t := range info.TerrainInfos {
		r.Terrain = true
		lo, hi, tri, res, ok := terrainGeometry(t)
		if !ok {
			continue
		}
		r.TerrainRes = res
		r.Total += tri
		r.Visible += tri
		grow(lo, hi)
	}
	if haveBox {
		r.Drawn = true
		s := [3]float64{float64(box[1][0] - box[0][0]), float64(box[1][1] - box[0][1]), float64(box[1][2] - box[0][2])}
		for i := range s {
			if math.IsNaN(s[i]) || s[i] < 0 {
				s[i] = 0
			}
		}
		// longest first
		if s[0] < s[1] {
			s[0], s[1] = s[1], s[0]
		}
		if s[1] < s[2] {
			s[1], s[2] = s[2], s[1]
		}
		if s[0] < s[1] {
			s[0], s[1] = s[1], s[0]
		}
		r.Sides = s
	}
	if haveHeader {
		for _, span := range headerHi.Sub(headerLo) {
			if value := float64(span); !math.IsInf(value, 0) && value > r.HeaderSpan {
				r.HeaderSpan = value
			}
		}
	}
	return r
}

// terrainGeometry reproduces the size and triangle count of the sheet the
// importer builds in unit.LoadTerrain, from the same fields and formulas.
func terrainGeometry(t unit.TerrainInfo) (lo, hi mgl32.Vec3, triangles uint64, res int, ok bool) {
	if len(t.Textures) == 0 || len(t.HeightmapData) < 2 {
		return
	}
	n := len(t.HeightmapData) / 2
	r := int(math.Sqrt(float64(n)))
	if uint32(r) != t.Textures[0].Resolution || r < 2 {
		return // the importer refuses it too: no mesh
	}
	lowest, highest := uint16(math.MaxUint16), uint16(0)
	for i := 0; i < n; i++ {
		v := uint16(t.HeightmapData[2*i]) | uint16(t.HeightmapData[2*i+1])<<8
		lowest, highest = min(lowest, v), max(highest, v)
	}
	h := func(v uint16) float32 { return (float32(v)/65535 - 0.5) * (t.Max[2] - t.Min[2]) }
	span := func(a, b float32) float32 { return (b - a) * float32(r-1) / float32(r) }
	lo = mgl32.Vec3{t.Min[0], -(t.Min[1] + span(t.Min[1], t.Max[1])), h(lowest)}
	hi = mgl32.Vec3{t.Min[0] + span(t.Min[0], t.Max[0]), -t.Min[1], h(highest)}
	return lo, hi, 2 * uint64(r-1) * uint64(r-1), r, true
}

// drawnBoxes lists the boxes of a visible mesh's drawn groups: the exact ones
// where the reader gave them, else the header's box once.
func drawnBoxes(m Mesh, hidden func(unit.MeshGroup) bool) []Box {
	var out []Box
	exact := len(m.GroupBoxes) == len(m.Groups) && len(m.Groups) > 0
	if exact {
		for i, g := range m.Groups {
			if hidden(g) {
				continue
			}
			if !m.GroupBoxes[i].OK {
				exact = false
				break
			}
			out = append(out, m.GroupBoxes[i])
		}
	}
	if exact {
		return out
	}
	if m.Header == nil {
		return nil
	}
	return []Box{{Min: m.Header.AABB.Min, Max: m.Header.AABB.Max, OK: true}}
}

// transformedBox moves a mesh's bounding box by the transform bone the
// importer uses and returns the box around the eight moved corners.
func transformedBox(info *unit.Info, m Mesh, b Box) (lo, hi mgl32.Vec3) {
	mat := meshMatrix(info, m)
	first := true
	for i := 0; i < 8; i++ {
		c := mgl32.Vec3{b.Min[0], b.Min[1], b.Min[2]}
		if i&1 != 0 {
			c[0] = b.Max[0]
		}
		if i&2 != 0 {
			c[1] = b.Max[1]
		}
		if i&4 != 0 {
			c[2] = b.Max[2]
		}
		p := mat.Mul4x1(c.Vec4(1)).Vec3()
		if first {
			lo, hi, first = p, p, false
			continue
		}
		for a := 0; a < 3; a++ {
			lo[a] = min(lo[a], p[a])
			hi[a] = max(hi[a], p[a])
		}
	}
	return
}

// meshMatrix picks the bone matrix that places a mesh, the same bones the
// importer uses: the bone with the mesh's name under "game_mesh", else the
// header's transform bone, else the bone that carries the mesh's name.
func meshMatrix(info *unit.Info, m Mesh) mgl32.Mat4 {
	game := stingray.Sum("game_mesh").Thin()
	parent, geo, named := -1, -1, -1
	for i, b := range info.Bones {
		if b.NameHash == game {
			parent = i
		}
		if parent >= 0 && b.ParentIndex == uint32(parent) && b.NameHash == m.Name {
			geo = i
		}
		if b.NameHash == m.Name && named < 0 {
			named = i
		}
	}
	mat := mgl32.Ident4()
	if geo >= 0 {
		mat = info.Bones[geo].Matrix
	}
	bone := -1
	if m.Header != nil {
		bone = int(m.Header.TransformIdx)
	}
	if mat.ApproxEqual(mgl32.Ident4()) && bone >= 0 && bone < len(info.Bones) {
		mat = info.Bones[bone].Matrix
	}
	if geo < 0 && named >= 0 && (bone < 0 || bone >= len(info.Bones)) {
		mat = info.Bones[named].Matrix
	}
	return mat
}

// OmittedByDetail reports, per mesh, whether the unit's LOD groups make it a
// lower detail level that is not drawn.
func OmittedByDetail(info *unit.Info, meshes []Mesh) map[int]bool {
	levels, _ := detailLevels(info, meshes)
	omitted := make(map[int]bool)
	for index, level := range levels {
		if level > 0 {
			omitted[index] = true
		}
	}
	return omitted
}

// Labels names the selected meshes: the mesh's name, or its hash in hex when the name is unknown. A label that
// would repeat gets "#<position>", so every selected mesh has its own. The catalogue writes these as
// `import_meshes` and the tile helper draws under the same names, so the two lists can be compared.
func Labels(meshes []Mesh, selected []int, name NameOf) []string {
	out := make([]string, len(selected))
	count := map[string]int{}
	for k, i := range selected {
		label := name(meshes[i].Name)
		if label == "" {
			label = fmt.Sprintf("%08x", meshes[i].Name.Value)
		}
		out[k] = label
		count[label]++
	}
	for k, i := range selected {
		if count[out[k]] > 1 {
			out[k] = fmt.Sprintf("%s#%d", out[k], i)
		}
	}
	return out
}
