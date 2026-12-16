package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/xypwn/filediver/catalogue/probe"
	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/extractor/geometry"
	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
	geometrygroup "github.com/xypwn/filediver/stingray/unit/geometry_group"
	"github.com/xypwn/filediver/stingray/unit/tris"
)

// unitsFormat is the list format version, written in the JSON file.
const unitsFormat = 8

// largeFrom is the grid's "Large from" extent in metres (rev3 15.1).
const largeFrom = 20

var unitsColumns = []string{"hash", "kind", "name", "size", "side2", "side3", "tris_total", "tris_visible", "detail",
	"meshes", "meshes_unknown_name", "lods", "folder", "tab", "flags", "reason", "archives", "first_seen", "changed",
	"header_extent", "no_view", "shown_meshes", "tris_shown", "group", "import_meshes", "look_archive"}

type unitRow struct {
	unitMetrics
	UnknownName, LODs int
	Archives          []string
	LookArchive       string
	HeaderSpan        float64
	ImportMeshes      []string // the meshes the import shows (tris.Labels); "terrain" for a terrain unit
	ByLODGroup        int
	OrderDisagree     int
	GibsGroups        int
	Probe             *probe.UnitProbe // the fork's probe of the unit (units only)
	HiddenStartMask   bool             // a visibility mask starts with parts hidden; the add-on hides them
	NameHidden        map[string][2]int
	MeshTypes         map[string]map[string]int // MeshType value -> name class -> meshes with a known name
}

type unitsSummary struct {
	Format   int            `json:"format"`
	BuildID  string         `json:"build_id"`
	Engine   string         `json:"engine"`
	SizeUnit string         `json:"size_unit"`
	Rows     int            `json:"rows"`
	Flags    map[string]int `json:"flags"`
	Stats    unitsStats     `json:"stats"`
}

// unitsStats are numbers only the census needs.
type unitsStats struct {
	UnitsWithUnknownNames    int                       `json:"units_with_unknown_name_meshes"`
	UnknownNameMeshes        int                       `json:"unknown_name_meshes"`
	MeshesDecidedByLODGroup  int                       `json:"unknown_name_meshes_decided_by_lod_group"`
	LODOrderDisagreeUnits    []string                  `json:"lod_groups_order_disagrees_units"`
	FlatSquareNonTerrain     []string                  `json:"flat_and_square_not_terrain"`
	UnitsWithName            int                       `json:"units_with_name"`
	GibsGroups               int                       `json:"material_groups_left_out_for_gibs"`
	GibsUnits                []string                  `json:"units_with_gibs_groups"`
	VisibilityMaskSource     string                    `json:"visibility_mask_source"`
	UnitsWithHiddenStartMask []string                  `json:"units_with_parts_hidden_at_start_by_visibility_mask"`
	MeshTypes                map[string]map[string]int `json:"mesh_type_by_name_class"`
	NameWordHidden           map[string]map[string]int `json:"mesh_name_words_hidden"`       // per table word: meshes hidden by the name alone, and also by material
	NameWordExamples         map[string][]string       `json:"mesh_name_word_example_units"` // per table word: up to 10 units where the name alone hides a mesh
	MeshTypeBits             map[string]map[string]int `json:"mesh_type_bit_by_name_class"`  // for each bit, the meshes whose MeshType has it set
	NameWordUnits            map[string]int            `json:"mesh_name_word_affected_units"`
	SizeMismatchUnits        []string                  `json:"header_box_more_than_double"`
}

func runUnits(args []string) error {
	flags := flag.NewFlagSet("catalogue", flag.ContinueOnError)
	game := flags.String("game", "", "game directory")
	out := flags.String("out", "", "folder for catalogue-<build-id>.csv and .json")
	buildID := flags.String("build-id", "", "build id for the file names (required; auto uses the first 16 characters of the build fingerprint)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || *out == "" || *buildID == "" || flags.NArg() != 0 {
		return errors.New("usage: sdk-engine catalogue --game <game folder> --out <folder> --build-id <id>")
	}
	gameDir, err := filepath.EvalSymlinks(*game)
	if err != nil {
		return err
	}
	if gameDir, err = filepath.Abs(gameDir); err != nil {
		return err
	}
	id := *buildID
	if id == "auto" {
		// The add-on does not know the build's id: use the same fingerprint the index uses.
		fingerprint, err := indexFingerprint(filepath.Join(gameDir, "data"))
		if err != nil {
			return err
		}
		id = fingerprint[:16]
	}
	if id == "" || id != filepath.Base(id) || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return errors.New("build id must be a plain name")
	}
	data, err := stingray.OpenDataDir(context.Background(), filepath.Join(gameDir, "data"), nil)
	if err != nil {
		return err
	}
	rows, stats := buildUnitRows(data)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	summary := unitsSummary{Format: unitsFormat, BuildID: id, Engine: indexRevision(),
		SizeUnit: "the add-on import's own unit (the longest side of the imported model, within 1 % on a seeded sample); whether one is a metre in the game is not checked",
		Rows:     len(rows), Flags: map[string]int{}, Stats: stats}
	for _, row := range rows {
		if flag, _ := catalogueFlag(row.unitMetrics); flag != "" {
			for _, name := range strings.Split(flag, ";") {
				summary.Flags[name]++
			}
		}
	}
	var csvBuf bytes.Buffer
	if err := writeUnitsCSV(&csvBuf, rows); err != nil {
		return err
	}
	js, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "catalogue-"+id+".csv"), csvBuf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*out, "catalogue-"+id+".json"), append(js, '\n'), 0o644)
}

func writeUnitsCSV(w *bytes.Buffer, rows []*unitRow) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(unitsColumns); err != nil {
		return err
	}
	f := func(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }
	for _, r := range rows {
		folder := ""
		if strings.Contains(r.Name, "/") {
			folder = path.Dir(r.Name)
		}
		flag, reason := catalogueFlag(r.unitMetrics)
		tab, extent, noView, shown, trisShown, group := "", "", "", "", "", ""
		if r.Probe != nil {
			tab = probe.UnitTab(r.Name, *r.Probe, false, false, largeFrom).String()
			extent, noView = f(float64(r.Probe.Extent), 3), r.Probe.NoView
			shown, trisShown = strconv.Itoa(r.Probe.Shown), strconv.Itoa(r.Probe.Triangles)
			group = unitGroup(r.Name)
		}
		if err := cw.Write([]string{r.Hash, r.Kind, r.Name, f(r.Sides[0], 3), f(r.Sides[1], 3), f(r.Sides[2], 3),
			strconv.FormatUint(r.TrisTotal, 10), strconv.FormatUint(r.TrisVisible, 10), f(detailOf(r.unitMetrics), 4),
			strconv.Itoa(r.Meshes), strconv.Itoa(r.UnknownName), strconv.Itoa(r.LODs), folder, tab,
			flag, reason, strings.Join(r.Archives, ";"), "", "", extent, noView, shown, trisShown, group,
			strings.Join(r.ImportMeshes, ";"), r.LookArchive}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

type nameTables struct {
	full map[stingray.Hash]string
	thin map[stingray.ThinHash]string
}

func loadNameTables() nameTables {
	t := nameTables{full: map[stingray.Hash]string{}, thin: map[stingray.ThinHash]string{}}
	for _, n := range hashes.ParseHashes(hashes.Hashes) {
		t.full[stingray.Sum(n)] = n
	}
	for _, n := range hashes.ParseHashes(hashes.ThinHashes) {
		t.thin[stingray.Sum(n).Thin()] = n
	}
	return t
}

func hex16(h stingray.Hash) string { return fmt.Sprintf("%016x", h.Value) }

func buildUnitRows(data *stingray.DataDir) ([]*unitRow, unitsStats) {
	names := loadNameTables()
	unitType := stingray.Sum("unit")
	var ids []stingray.FileID
	for id := range data.Files {
		if id.Type == unitType {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, stingray.FileID.Cmp)
	groups := map[stingray.Hash]*geometrygroup.GeometryGroup{}
	byHash := map[string]*unitRow{}
	rows := make([]*unitRow, 0, len(ids))
	// Units that share a geometry group are measured together, so each group's
	// big vertex file is read once and then dropped.
	home := map[stingray.FileID]uint64{}
	for _, id := range ids {
		if raw, err := data.Read(id, stingray.DataMain); err == nil {
			func() {
				defer func() { _ = recover() }()
				if info, err := unit.LoadInfo(bytes.NewReader(raw)); err == nil {
					home[id] = info.GeometryGroup.Value
				}
			}()
		}
	}
	slices.SortStableFunc(ids, func(a, b stingray.FileID) int {
		return cmp.Or(cmp.Compare(home[a], home[b]), a.Cmp(b))
	})
	gpu := &gpuCache{}
	prober := &probe.UnitProber{
		GetResource: func(id stingray.FileID, typ stingray.DataType) ([]byte, bool, error) {
			b, err := data.Read(id, typ)
			if errors.Is(err, stingray.ErrFileNotExist) {
				return nil, false, nil
			}
			return b, err == nil, err
		},
		// The fork's lookup returns the hash text for a name it does not know, and
		// the probe's mesh picking tells unnamed meshes apart by it.
		LookupThinHash: func(h stingray.ThinHash) string {
			if n := names.thin[h]; n != "" {
				return n
			}
			return h.String()
		},
	}
	masks, _ := loadMasks()
	for _, id := range ids {
		mask := geometry.VisibilityMask(masks, id.Name, id.Name)
		row := measureUnit(data, id, names, groups, gpu, mask)
		for _, part := range mask.MaskInfos[:mask.Length()] {
			row.HiddenStartMask = row.HiddenStartMask || part.StartHidden != 0
		}
		row.Hash = hex16(id.Name)
		row.Kind = "unit"
		row.Name = names.full[id.Name]
		row.Terrain = row.Terrain || strings.Contains(strings.ToLower(row.Name), "54x54m")
		if archive, ok := stingray.FirstArchive(data.Files[id]); ok {
			row.LookArchive = hex16(archive)
		}
		for _, f := range data.Files[id] {
			row.Archives = append(row.Archives, hex16(f.ArchiveID))
		}
		slices.Sort(row.Archives)
		row.Archives = slices.Compact(row.Archives)
		pr := prober.Probe(id.Name)
		row.Probe = &pr
		rows = append(rows, row)
		byHash[row.Hash] = row
	}
	rows = append(rows, kitRows(data, byHash)...)
	stats := unitsStats{VisibilityMaskSource: "the engine's embedded data library, not the listed build", GibsUnits: []string{}, UnitsWithHiddenStartMask: []string{}, MeshTypes: map[string]map[string]int{}, MeshTypeBits: map[string]map[string]int{}, NameWordHidden: map[string]map[string]int{}, NameWordExamples: map[string][]string{}, LODOrderDisagreeUnits: []string{}, FlatSquareNonTerrain: []string{}, NameWordUnits: map[string]int{}, SizeMismatchUnits: []string{}}
	for _, r := range rows {
		if r.Name != "" {
			stats.UnitsWithName++
		}
		if r.Kind == "unit" {
			if r.UnknownName > 0 {
				stats.UnitsWithUnknownNames++
			}
			for k, byClass := range r.MeshTypes {
				v, _ := strconv.ParseUint(strings.TrimPrefix(k, "0x"), 16, 32)
				for class, n := range byClass {
					add(stats.MeshTypes, k, class, n)
					for bit := 0; bit < 32; bit++ {
						if v>>bit&1 == 1 {
							add(stats.MeshTypeBits, fmt.Sprintf("bit %#x", 1<<bit), class, n)
						}
					}
				}
			}
			if r.HiddenStartMask {
				stats.UnitsWithHiddenStartMask = append(stats.UnitsWithHiddenStartMask, r.Hash)
			}
			for w, c := range r.NameHidden {
				if c[0] > 0 {
					stats.NameWordUnits[w]++
				}
				add(stats.NameWordHidden, w, "name_alone", c[0])
				add(stats.NameWordHidden, w, "also_hidden_by_material", c[1])
				if c[0] > 0 && len(stats.NameWordExamples[w]) < 10 {
					stats.NameWordExamples[w] = append(stats.NameWordExamples[w], r.Hash)
				}
			}
			stats.GibsGroups += r.GibsGroups
			if r.GibsGroups > 0 {
				stats.GibsUnits = append(stats.GibsUnits, r.Hash)
			}
			stats.UnknownNameMeshes += r.UnknownName
			stats.MeshesDecidedByLODGroup += r.ByLODGroup
			if r.OrderDisagree > 0 {
				stats.LODOrderDisagreeUnits = append(stats.LODOrderDisagreeUnits, r.Hash)
			}
		}
	}
	for _, r := range rows {
		if r.Kind == "unit" && r.Readable && r.Drawn && !r.Terrain && shapeIsFlatSquare(r.Sides) {
			stats.FlatSquareNonTerrain = append(stats.FlatSquareNonTerrain, r.Hash)
		}
		if r.Kind == "unit" && r.Sides[0] > 0 && r.HeaderSpan > 2*r.Sides[0] {
			stats.SizeMismatchUnits = append(stats.SizeMismatchUnits, r.Hash)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Hash < rows[j].Hash })
	return rows, stats
}

// measureUnit reads one unit. Whatever goes wrong, the row says so: a unit is
// never dropped from the list.
func measureUnit(data *stingray.DataDir, id stingray.FileID, names nameTables, groups map[stingray.Hash]*geometrygroup.GeometryGroup, gpu *gpuCache, mask datalib.VisibilityMaskComponent) (row *unitRow) {
	row = &unitRow{}
	row.Readable = false
	defer func() {
		if p := recover(); p != nil {
			row.Readable, row.NotReadableWhy = false, "the reader failed on this unit."
		}
	}()
	// Reasons are fixed sentences: reader errors can carry file paths.
	fail := func(why string) *unitRow {
		row.Readable = false
		row.NotReadableWhy = why + "."
		return row
	}
	main, err := data.Read(id, stingray.DataMain)
	if err != nil {
		return fail("its unit file could not be read")
	}
	info, err := unit.LoadInfo(bytes.NewReader(main))
	if err != nil {
		return fail("its unit file could not be parsed")
	}
	headers := map[stingray.ThinHash]*unit.MeshHeader{}
	for i := range info.MeshInfos {
		h := &info.MeshInfos[i].Header
		if _, ok := headers[h.MeshName]; !ok {
			headers[h.MeshName] = h
		}
	}
	row.MeshTypes = map[string]map[string]int{}
	for i := range info.MeshInfos {
		h := &info.MeshInfos[i].Header
		if n := names.thin[h.MeshName]; n != "" {
			add(row.MeshTypes, fmt.Sprintf("%#x", uint32(h.MeshType)), tris.NameClass(n), 1)
		}
	}
	var meshes []tris.Mesh
	var layouts []unit.MeshLayout
	var layoutIndices []int
	var blob []byte
	if info.GeometryGroup.Value != 0 {
		gg, ok := groups[info.GeometryGroup]
		if !ok {
			raw, rerr := data.Read(stingray.NewFileID(info.GeometryGroup, stingray.Sum("geometry_group")), stingray.DataMain)
			if rerr == nil {
				gg, rerr = geometrygroup.LoadGeometryGroup(bytes.NewReader(raw))
			}
			if rerr != nil && !errors.Is(rerr, stingray.ErrFileNotExist) {
				return fail("its geometry group could not be read")
			}
			groups[info.GeometryGroup] = gg // nil when the file is absent
		}
		if gg == nil {
			return fail("its geometry group file is not in this build, so its meshes cannot be read")
		}
		{
			mi, found := gg.MeshInfos[id.Name]
			if !found {
				return fail("the geometry group does not hold this unit")
			}
			blob = gpu.get(data, stingray.NewFileID(info.GeometryGroup, stingray.Sum("geometry_group")))
			layouts = gg.MeshLayouts
			for i, h := range mi.MeshHeaders {
				if i >= len(mi.MeshNames) {
					break
				}
				var boxes []tris.Box
				if int(h.MeshLayoutIndex) < len(gg.MeshLayouts) {
					boxes = groupBoxes(blob, gg.MeshLayouts[h.MeshLayoutIndex], h.Groups)
				}
				layoutIndices = append(layoutIndices, int(h.MeshLayoutIndex))
				meshes = append(meshes, tris.Mesh{Name: mi.MeshNames[i], Groups: h.Groups, Materials: h.Materials, Header: headers[mi.MeshNames[i]], GroupBoxes: boxes})
			}
		}
	}
	if meshes == nil {
		layouts = info.MeshLayouts
		if len(info.MeshInfos) > 0 {
			blob = gpu.get(data, id)
		}
		for i := range info.MeshInfos {
			mi := &info.MeshInfos[i]
			name := mi.Header.MeshName
			if len(info.GroupBones) == len(info.MeshInfos) {
				name = info.GroupBones[i]
			}
			var boxes []tris.Box
			if mi.Header.LayoutIdx >= 0 && int(mi.Header.LayoutIdx) < len(info.MeshLayouts) {
				boxes = groupBoxes(blob, info.MeshLayouts[mi.Header.LayoutIdx], mi.Groups)
			}
			layoutIndices = append(layoutIndices, int(mi.Header.LayoutIdx))
			meshes = append(meshes, tris.Mesh{Name: name, Groups: mi.Groups, Materials: mi.Materials, Header: &mi.Header, GroupBoxes: boxes})
		}
	}
	look := func(h stingray.ThinHash) string { return names.thin[h] }
	res := tris.Measure(info, meshes, look, look)
	row.Readable = true
	row.Sides, row.HeaderSpan = res.Sides, res.HeaderSpan
	row.TrisTotal, row.TrisVisible = res.Total, res.Visible
	row.Meshes, row.UnknownName, row.LODs = res.Meshes, res.UnknownName, res.LODs
	row.ByLODGroup, row.OrderDisagree = res.ByLODGroup, res.OrderDisagree
	row.Drawn, row.Terrain, row.TerrainRes = res.Drawn, res.Terrain, res.TerrainRes
	row.GibsGroups = res.GibsGroups
	labels := tris.Labels(meshes, res.Selected, look)
	if len(res.Selected) > 0 && !res.Terrain {
		table := geometry.NewMeshTable(info, look)
		row.TrisVisible = 0
		for i, selected := range res.Selected {
			mesh := meshes[selected]
			layout := layoutIndices[selected]
			if layout < 0 || layout >= len(layouts) {
				return fail("its selected mesh layout could not be read")
			}
			name := look(mesh.Name)
			if name == "" {
				name = mesh.Name.String()
			}
			keep, err := geometry.DefaultVisibleTriangles(blob, layouts[layout], mesh.Groups, mesh.Materials, name, table, mask, look, geometry.MeshReversesWinding(info, mesh.Name))
			if err != nil {
				return fail("its visible triangles could not be read")
			}
			var count uint64
			for _, group := range keep {
				count += uint64(len(group))
			}
			if count > 0 {
				row.ImportMeshes = append(row.ImportMeshes, labels[i])
				row.TrisVisible += count
			}
		}
		row.Drawn = row.Drawn && row.TrisVisible > 0
	} else {
		row.ImportMeshes = labels
	}
	if res.Terrain && res.TerrainRes > 0 {
		row.ImportMeshes = append(row.ImportMeshes, "terrain")
	}
	row.NameHidden = res.NameHidden
	if len(meshes) > 0 && res.Visible > 0 {
		table := geometry.NewMeshTable(info, look)
		omit := tris.OmittedByDetail(info, meshes)
		kept := 0
		for i, m := range meshes {
			name := look(m.Name)
			// The export omits an unnamed mesh that is a lower detail level.
			if name == "" && omit[i] {
				continue
			}
			if !table.Dropped(name) && !strings.Contains(name, "shadow") && exportDrawsAGroup(m, look) {
				kept++
			}
		}
		row.ExportDropsAll = kept == 0
		// A unit the hidden-part table leaves drawn, whose meshes the export
		// all skips, stays "drawn" for the flag: the import fault is the
		// reason it has no triangles, not the table.
		if row.ExportDropsAll && res.Drawn {
			row.Drawn = true
		}
	}
	return row
}

// kitRows makes one row per armour kit. A kit's triangles are those of the
// heaviest body-and-weight combination of its pieces (a kit holds the same
// piece for several bodies, and only one is worn); its size is the largest
// piece's.
func kitRows(data *stingray.DataDir, units map[string]*unitRow) []*unitRow {
	doc := &indexDocument{}
	doc.addGroups(data)
	var rows []*unitRow
	for _, g := range doc.Groups {
		group, ok := g.(indexArmorGroup)
		if !ok {
			continue
		}
		for _, kit := range group.Kits {
			r := &unitRow{}
			r.Hash = fmt.Sprintf("kit-%08x", kit.ID)
			r.Kind, r.Name, r.Readable = "kit", kit.Name, true
			total := map[string]uint64{}
			visible := map[string]uint64{}
			for _, p := range kit.Pieces {
				u, ok := units[p.Unit]
				if !ok || !u.Readable {
					continue
				}
				key := fmt.Sprint(p.Body, "/", p.Weight)
				total[key] += u.TrisTotal
				visible[key] += u.TrisVisible
				r.Sides[0] = max(r.Sides[0], u.Sides[0])
				r.Sides[1] = max(r.Sides[1], u.Sides[1])
				r.Sides[2] = max(r.Sides[2], u.Sides[2])
				r.Meshes += u.Meshes
				r.UnknownName += u.UnknownName
				r.LODs = max(r.LODs, u.LODs)
			}
			for k, v := range total {
				if v > r.TrisTotal || (v == r.TrisTotal && visible[k] > r.TrisVisible) {
					r.TrisTotal, r.TrisVisible = v, visible[k]
				}
			}
			r.Drawn = r.Sides[0] > 0 && r.TrisTotal > 0

			rows = append(rows, r)
		}
	}
	return rows
}

// gpuCache holds the vertex file of the file measured last. Units are
// measured grouped by geometry group, so one entry is enough.
type gpuCache struct {
	id   stingray.FileID
	data []byte
	ok   bool
}

func (c *gpuCache) get(data *stingray.DataDir, id stingray.FileID) []byte {
	if c.ok && c.id == id {
		return c.data
	}
	c.id, c.data, c.ok = id, nil, true
	if b, err := data.Read(id, stingray.DataGPU); err == nil {
		c.data = b
	}
	return c.data
}

// groupBoxes measures, for each group, the box around the vertices its
// indices use. A group it cannot measure gets OK=false and the header's box
// stands in. Indices count from the group's first vertex.
func groupBoxes(gpu []byte, layout unit.MeshLayout, groups []unit.MeshGroup) []tris.Box {
	boxes := make([]tris.Box, len(groups))
	if gpu == nil || layout.NumIndices == 0 || layout.VertexStride == 0 {
		return boxes
	}
	posOffset, found := 0, false
	for _, item := range layout.Items[:min(int(layout.NumItems), len(layout.Items))] {
		if item.Type == unit.ItemPosition {
			found = item.Format == unit.FormatVec3F
			break
		}
		size := item.Format.Size()
		if size < 0 {
			return boxes
		}
		posOffset += size
	}
	width := int(layout.IndicesSize / layout.NumIndices)
	if !found || (width != 2 && width != 4) {
		return boxes
	}
	for gi, g := range groups {
		lo := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
		hi := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
		ok := g.NumIndices > 0
		for k := uint32(0); k < g.NumIndices && ok; k++ {
			at := int(layout.IndexOffset) + (int(g.IndexOffset)+int(k))*width
			if at < 0 || at+width > len(gpu) {
				ok = false
				break
			}
			var index uint32
			if width == 2 {
				index = uint32(binary.LittleEndian.Uint16(gpu[at:]))
			} else {
				index = binary.LittleEndian.Uint32(gpu[at:])
			}
			v := int(layout.VertexOffset) + (int(g.VertexOffset)+int(index))*int(layout.VertexStride) + posOffset
			if v < 0 || v+12 > len(gpu) {
				ok = false
				break
			}
			for a := 0; a < 3; a++ {
				f := math.Float32frombits(binary.LittleEndian.Uint32(gpu[v+4*a:]))
				if f != f { // NaN
					ok = false
					break
				}
				lo[a], hi[a] = min(lo[a], f), max(hi[a], f)
			}
		}
		if ok {
			boxes[gi] = tris.Box{Min: lo, Max: hi, OK: true}
		}
	}
	return boxes
}

// add counts one more in a two-level tally.
func add(m map[string]map[string]int, k1, k2 string, n int) {
	if m[k1] == nil {
		m[k1] = map[string]int{}
	}
	m[k1][k2] += n
}

// loadMasks reads the visibility masks from the engine's embedded data
// library (not from the game folder), so the list says so. A failure
// there must not stop the list.
func loadMasks() (m map[stingray.Hash]datalib.VisibilityMaskComponent, err error) {
	defer func() {
		if p := recover(); p != nil {
			m, err = nil, fmt.Errorf("visibility masks unreadable")
		}
	}()
	return datalib.ParseVisibilityMasks()
}

// exportDrawsAGroup reports whether the export writes at least one group of
// the mesh: it skips groups by material name through the export's own function.
func exportDrawsAGroup(m tris.Mesh, look func(stingray.ThinHash) string) bool {
	for _, g := range m.Groups {
		if int(g.MaterialIdx) >= len(m.Materials) {
			return true // the export keeps a group whose material it cannot name
		}
		name := look(m.Materials[g.MaterialIdx])
		if name == "" {
			name = m.Materials[g.MaterialIdx].String()
		}
		if !geometry.SkipsGroupMaterial(name, false, false) {
			return true
		}
	}
	return false
}
