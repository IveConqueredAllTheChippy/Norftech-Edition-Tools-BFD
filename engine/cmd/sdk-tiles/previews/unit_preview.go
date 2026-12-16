// SPDX-License-Identifier: BSD-3-Clause
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/widgets/previews), whose files derive from
// Filediver (BSD-3-Clause, Filediver contributors) with changes by IveConqueredAllTheChippy.
// BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

package previews

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/go-gl/gl/v4.3-core/gl"
	"github.com/go-gl/mathgl/mgl32"
	"github.com/x448/float16"
	"github.com/xypwn/filediver/app/appconfig"
	"github.com/xypwn/filediver/catalogue/probe"
	"github.com/xypwn/filediver/cmd/sdk-tiles/glview"
	preview_mats "github.com/xypwn/filediver/cmd/sdk-tiles/materials"
	"github.com/xypwn/filediver/cmd/sdk-tiles/meshread"
	"github.com/xypwn/filediver/cmd/sdk-tiles/previews/common"
	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/datalibrary/enum"
	"github.com/xypwn/filediver/dds"
	"github.com/xypwn/filediver/extractor/geometry"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/bones"
	"github.com/xypwn/filediver/stingray/entity"
	"github.com/xypwn/filediver/stingray/level"
	"github.com/xypwn/filediver/stingray/prefab"
	"github.com/xypwn/filediver/stingray/speedtree"
	"github.com/xypwn/filediver/stingray/unit"
	"github.com/xypwn/filediver/stingray/unit/material"
	"github.com/xypwn/filediver/stingray/unit/texture"
	"github.com/xypwn/filediver/stingray/unit/tris"
)

// stingray coords to OpenGL coords
var stingrayToGLCoords = mgl32.Mat4FromRows(
	mgl32.Vec4{1, 0, 0, 0},
	mgl32.Vec4{0, 0, 1, 0},
	mgl32.Vec4{0, -1, 0, 0},
	mgl32.Vec4{0, 0, 0, 1},
)

var UNIT = stingray.Sum("unit")
var SPEEDTREE = stingray.Sum("speedtree")
var PREFAB = stingray.Sum("prefab")
var LEVEL = stingray.Sum("level")
var MATERIAL = stingray.Sum("material")
var ANIMATION = stingray.Sum("animation")
var STATEMACHINE = stingray.Sum("state_machine")

type unitPreviewObject struct {
	vao       uint32   // vertex array object
	ibos      []uint32 // index buffer objects
	vbo       uint32   // vertex buffer object
	imbo      uint32   // instance matrices buffer object
	materials []preview_mats.Material
	wireframe preview_mats.Material
	normalVis preview_mats.Material
	matrix    mgl32.Mat4
	name      stingray.Hash
	skinMap   int // fork: the mesh's skeleton map (SkeletonMapIdx), -1 for none

	numVertices  int32
	numIndices   []int32
	numInstances int32
	uploaded     []float32 // fork: the instance matrices last sent to imbo
	indexType    []uint32

	// fork: per group, glass drawn by drawSeeThrough (viewport_transparency.go)
	seeThrough []seeThroughKind
}

// uploadInstances sends the instance matrices to the GPU when they changed. fork: they were
// sent only when the number of instances changed, so a node that moves every frame (a Kit
// Assembler part on its animated attach node, a seated diver) stayed where it was first drawn.
func (obj *unitPreviewObject) uploadInstances(list []float32, count int32) {
	if count > 0 && (count != obj.numInstances || !slices.Equal(list, obj.uploaded)) {
		gl.BindBuffer(gl.ARRAY_BUFFER, obj.imbo)
		gl.BufferData(gl.ARRAY_BUFFER, len(list)*4, gl.Ptr(list), gl.DYNAMIC_DRAW)
		obj.uploaded = append(obj.uploaded[:0], list...)
	}
	obj.numInstances = count
}

func (obj *unitPreviewObject) genObjects(numIbos int32) {
	gl.GenVertexArrays(1, &obj.vao)
	gl.GenBuffers(1, &obj.vbo)
	if numIbos > 0 {
		obj.ibos = make([]uint32, numIbos)
		obj.numIndices = make([]int32, numIbos)
		gl.GenBuffers(numIbos, &obj.ibos[0])
	}
	gl.GenBuffers(1, &obj.imbo)
	obj.numInstances = -1

	gl.BindVertexArray(obj.vao)
	defer gl.BindVertexArray(0)

	gl.BindBuffer(gl.ARRAY_BUFFER, obj.vbo)
	defer gl.BindBuffer(gl.ARRAY_BUFFER, 0)

	gl.BindBuffer(gl.ARRAY_BUFFER, obj.imbo)
	defer gl.BindBuffer(gl.ARRAY_BUFFER, 0)
}

func (obj unitPreviewObject) deleteObjects(ml *preview_mats.MaterialManager) {
	gl.DeleteVertexArrays(1, &obj.vao)
	gl.DeleteBuffers(1, &obj.vbo)
	gl.DeleteBuffers(1, &obj.imbo)
	if len(obj.ibos) > 0 {
		gl.DeleteBuffers(int32(len(obj.ibos)), &obj.ibos[0])
	}
	for _, material := range obj.materials {
		ml.DeleteMaterial(material)
	}
	ml.DeleteMaterial(obj.wireframe)
	ml.DeleteMaterial(obj.normalVis)
}

type unitPreviewNode struct {
	name     string
	shown    bool
	matrix   mgl32.Mat4
	children []stingray.FileID
	parent   stingray.Hash
}

var armorCamos = []enum.CamouflageType{
	enum.CamouflageType_Default,
	enum.CamouflageType_Arctic,
	enum.CamouflageType_Desert,
	enum.CamouflageType_Forest,
	enum.CamouflageType_Crimson,
}

type UnitPreviewState struct {
	// importExpected lists the meshes the import shows for what was loaded, by label (tris.Labels).
	importExpected  []string
	kitInfoOverride *datalib.UnitData // set only by the batch kit renderer
	kitMaxEdge      float32           // batch kit renderer: drop triangles with an edge longer than this (metres), 0 = keep all
	fb              *glview.GLViewState
	ml              *preview_mats.MaterialManager

	getResource common.GetResourceFunc

	nodes    map[stingray.Hash]unitPreviewNode
	root     unitPreviewNode
	rootHash stingray.FileID

	getOverride     func(stingray.FileID) stingray.FileID
	objectOverrides map[stingray.FileID]stingray.FileID

	objectDrawList       map[stingray.FileID]map[string][]float32
	objects              map[stingray.FileID]map[string]unitPreviewObject
	objectsShown         map[stingray.FileID]map[string]bool
	objectsShownDefault  map[stingray.FileID]map[string]bool
	objectsSelected      map[stingray.FileID]map[string]bool
	objectsStateMachines map[stingray.FileID]stingray.FileID

	treeViewShown bool
	treeViewDrawn bool

	boundingBoxMaterial preview_mats.Material

	skeletons     map[stingray.FileID]unitPreviewObject
	boundingBoxes map[stingray.FileID]map[string]unitPreviewObject

	vfov         float32
	modelPos     mgl32.Vec4
	model        mgl32.Mat4
	viewDistance float32
	viewRotation mgl32.Vec2 // {yaw, pitch}

	// Previous view distance and rotation (for view animation)
	animOrigViewDistance float32
	animOrigViewRotation mgl32.Vec2
	animOrigModelPos     mgl32.Vec4
	animTime             float32 // range [0;1], -1 when not animating

	// Axis-aligned bounding box. Don't forget
	// to multiply aabb's vertices with aabbMat first!
	aabb    map[stingray.FileID]map[string][2]mgl32.Vec3
	aabbMat map[stingray.FileID]map[string]mgl32.Mat4

	boneMap           map[stingray.ThinHash]uint8
	stateMachineShown bool
	stateMachineDrawn bool
	enableAnimation   bool

	// For fitting mesh to screen and debug info
	meshPositions map[stingray.FileID]map[string][][3]float32
	meshNormals   map[stingray.FileID]map[string][][3]float32

	fibonacciNormalLut [][4]float32

	skeletonPositions map[stingray.FileID][]mgl32.Vec3

	maxViewDistance float32

	// Kit Assembler: per-unit material swaps (slot -> material; slot 0 = every slot) and the
	// vehicle skin applied to every unit of the scene.
	materialSwaps    map[stingray.FileID]map[stingray.ThinHash]stingray.Hash
	skin             *datalib.UnitSkinOverride
	assemblyID       stingray.Hash
	assemblyNodeBase []mgl32.Mat4 // per part: its attach node matrix

	// For dragging selection
	hoveredUDimListItem int32

	activeMeshListItem  int32
	hoveredMeshListItem int32

	showWireframe             bool
	wireframeColor            mgl32.Vec4
	showAABB                  bool
	aabbColor                 mgl32.Vec4
	showSkeleton              bool
	skeletonColor             mgl32.Vec4
	visualizeNormals          bool
	visualizeTangentBitangent int32 // 1 or 0
	autoZoomEnabled           bool
	doAutoZoomNextFrame       bool

	// fork: viewport lighting preset state (viewport_lighting.go)
	lookVersion       int
	lookBlock         *preview_mats.UniformBlock
	background        preview_mats.ViewportBackground
	seeThroughVersion int
	sky               preview_mats.SkyBackground // fork: sky background (FORK.md 72)
	skyAllowed        bool                       // fork: the interactive viewport, not Model Grid tiles
	seeThroughDraws   int                        // fork: see-through draw calls in the last frame (they write no depth)
	// fork: meshes with see-through groups active (rebuilt by syncSeeThrough when stale)
	// and the per-frame sort buffer of drawSeeThrough
	seeThroughMeshes []seeThroughItem
	seeThroughStale  bool
	seeThroughItems  []seeThroughItem

	armorSets                map[stingray.Hash]datalib.ArmorSet
	selectedCamo             enum.CamouflageType
	selectedSet              int64
	getSelectedArchives      func() []stingray.Hash
	previousSelectedArchives []stingray.Hash
	// Archives of armor kits chosen in the Armor Set window: their LUTs apply to the shown
	// pieces as if the archives were selected in the Archive Filter.
	armorContextArchives []stingray.Hash
	lookupThinHash       func(stingray.ThinHash) string
	lookupHash           func(stingray.Hash) string
}

func NewUnitPreview(
	getResource func(id stingray.FileID, typ stingray.DataType) (data []byte, exists bool, err error),
	getOverride func(stingray.FileID) stingray.FileID,
	ArmorParams common.ExtractorArmorParameters,
	lookupHash func(stingray.Hash) string,
	lookupThinHash func(stingray.ThinHash) string,
	cfg *appconfig.Config,
) (*UnitPreviewState, error) {
	var err error

	pv := &UnitPreviewState{}

	pv.fb, err = glview.NewGLView()
	if err != nil {
		return nil, err
	}

	pv.ml = preview_mats.NewMaterialManager(getResource, getOverride, lookupThinHash, lookupHash)
	pv.ml.GenerateIBLLookup(512)

	pv.lookupHash = lookupHash
	pv.lookupThinHash = lookupThinHash
	pv.model = stingrayToGLCoords

	pv.armorSets = ArmorParams.ArmorSets
	pv.selectedCamo = enum.CamouflageType_None
	pv.getSelectedArchives = ArmorParams.SelectedArchives
	pv.getOverride = getOverride
	pv.getResource = getResource

	boundingBoxMaterial := preview_mats.NewDebugObjectMaterial("bounding box")
	err = boundingBoxMaterial.Generate()
	if err != nil {
		return nil, err
	}
	pv.ml.HandleGlobalBlocks(boundingBoxMaterial.BaseMaterial)
	pv.boundingBoxMaterial = boundingBoxMaterial

	pv.vfov = mgl32.DegToRad(60)
	pv.viewDistance = 25
	pv.modelPos = mgl32.Vec4{0.0, 0.0, 0.0, 1.0}
	pv.viewRotation = mgl32.Vec2{math.Pi, 0.0}

	pv.wireframeColor = [4]float32{1.0, 1.0, 1.0, 0.5}
	pv.skeletonColor = [4]float32{1.0, 0.5, 0.0, 0.5}
	pv.aabbColor = [4]float32{0.3, 0.3, 0.8, 0.2}

	pv.hoveredUDimListItem = -1

	pv.activeMeshListItem = -1
	pv.hoveredMeshListItem = -1

	return pv, nil
}

func (pv *UnitPreviewState) Delete() {
	pv.fb.Delete()
	pv.background.Delete()
	pv.sky.Delete()
	for hash := range pv.objects {
		for name := range pv.objects[hash] {
			pv.objects[hash][name].deleteObjects(pv.ml)
			pv.boundingBoxes[hash][name].deleteObjects(pv.ml)
		}
	}
	pv.ml.Delete()
}

func (pv *UnitPreviewState) UpdateAssetOverrides(entityInfo *entity.Entity) {
	pv.ml.SetEntity(entityInfo)
	pv.ml.ClearTextureData()
	for fileID := range pv.objects {
		if fileID.Type.Value == 0x0 {
			// not actually a file
			continue
		}
		overrideID := pv.getOverride(fileID)
		if overrideID != pv.objectOverrides[fileID] && pv.rootHash.Name != fileID.Name {
			switch fileID.Type {
			case UNIT:
				unitMainData, _, _ := pv.getResource(fileID, stingray.DataMain)
				unitGpuData, _, _ := pv.getResource(fileID, stingray.DataGPU)
				err := pv.loadUnit(fileID, unitMainData, unitGpuData)
				if err != nil {
					fmt.Printf("Failed to update override for %v.%v: %v\n", pv.lookupHash(fileID.Name), pv.lookupHash(fileID.Type), err)
					break
				}
				pv.objectOverrides[fileID] = overrideID
			case SPEEDTREE:
				speedtreeMainData, _, _ := pv.getResource(fileID, stingray.DataMain)
				speedtreeGpuData, _, _ := pv.getResource(fileID, stingray.DataGPU)
				err := pv.loadSpeedtree(fileID, speedtreeMainData, speedtreeGpuData)
				if err != nil {
					fmt.Printf("Failed to update override for %v.%v: %v\n", pv.lookupHash(fileID.Name), pv.lookupHash(fileID.Type), err)
					break
				}
				pv.objectOverrides[fileID] = overrideID
			case PREFAB:
				prefabMainData, _, _ := pv.getResource(fileID, stingray.DataMain)
				node, contains := pv.nodes[fileID.Name]
				if !contains {
					fmt.Printf("%v.%v is not present in the scene? Why are we updating overrides for it?\n", pv.lookupHash(fileID.Name), pv.lookupHash(fileID.Type))
					break
				}

				children, err := pv.loadPrefab(fileID, prefabMainData)
				if err != nil {
					fmt.Printf("Failed to update override for %v.%v: %v\n", pv.lookupHash(fileID.Name), pv.lookupHash(fileID.Type), err)
					break
				}
				node.children = children
				pv.nodes[fileID.Name] = node
				pv.objectOverrides[fileID] = overrideID
			}
			continue
		}

		armorInfo := pv.getArmorInfo(fileID.Name)
		for mesh := range pv.objects[fileID] {
			for group := range pv.objects[fileID][mesh].materials {
				var mat *material.Material
				materialID := pv.objects[fileID][mesh].materials[group].ID()
				materialOverrideID := pv.getOverride(materialID)
				if materialOverrideID != pv.objects[fileID][mesh].materials[group].GetOverride() {
					mat, _ = loadMaterialInfo(pv.getResource, materialID)
					overrideLUTMaterial(mat, armorInfo, pv.selectedCamo)
					name := pv.objects[fileID][mesh].materials[group].Name()
					shown := pv.objects[fileID][mesh].materials[group].Shown()

					material := pv.ml.LoadMaterial(materialID, name, shown, mat, pv.objects[fileID][mesh].materials[group], fileID)
					override := materialID
					if pv.getOverride != nil {
						override = pv.getOverride(materialID)
					}
					material.SetOverride(override)
					pv.objects[fileID][mesh].materials[group] = material
				} else {
					mat, _ = loadMaterialInfo(pv.getResource, materialOverrideID)
					pv.ml.ReloadTextures(pv.objects[fileID][mesh].materials[group], mat)
				}
			}
		}
	}

	pv.ml.UpdateAssetGradingLut()

	if err := pv.finalizeObjectMaterials(); err != nil {
		fmt.Printf("finalizing override materials: %v\n", err)
	}
}

var objectRegex = regexp.MustCompile(`^(g_)?(\w*?)_?(cull|shadow|rubble|rubble_shadow|debris|shadowmesh|c)?_?(\d*)?_?(LOD\d|lod\d|simple)?(_backpack|_partial)?$`)

// These hashes aren't actually known, so I'm shimming them so previews work
var vistaMeshes = map[stingray.ThinHash]string{
	{Value: 0xe199ef6a}: "g_slice_nne",
	{Value: 0xc3a99d14}: "g_slice_ne",
	{Value: 0x2673e969}: "g_slice_e",
	{Value: 0x3eb222e4}: "g_slice_se",
	{Value: 0x20996a53}: "g_slice_sse",
	{Value: 0x19885480}: "g_slice_ssw",
	{Value: 0x386d808c}: "g_slice_sw",
	{Value: 0xec717099}: "g_slice_w",
	{Value: 0x0157da28}: "g_slice_nw",
	{Value: 0x4101fd70}: "g_slice_nnw",
}

// importPicks chooses the meshes the add-on's import shows (the same selection the catalogue writes as
// `import_meshes`: stingray/unit/tris), not the fork's own pick. Each is named by tris.Labels.
func (pv *UnitPreviewState) importPicks(info *unit.Info, meshInfos []unit.MeshInfo) (picks map[string]int, shown map[string]bool, labels []string) {
	ms := make([]tris.Mesh, len(meshInfos))
	own := info.GeometryGroup.Value == 0 && len(info.GroupBones) == len(meshInfos)
	for i := range meshInfos {
		mi := &meshInfos[i]
		name := mi.Header.MeshName
		if own {
			name = info.GroupBones[i]
		}
		ms[i] = tris.Mesh{Name: name, Groups: mi.Groups, Materials: mi.Materials, Header: &mi.Header}
	}
	look := func(h stingray.ThinHash) string {
		if n := pv.lookupThinHash(h); n != h.String() {
			return n
		}
		return "" // the lookup answers with the hash itself when the name is unknown
	}
	res := tris.Measure(info, ms, look, look)
	labels = tris.Labels(ms, res.Selected, look)
	picks, shown = make(map[string]int, len(labels)), make(map[string]bool, len(labels))
	for k, i := range res.Selected {
		picks[labels[k]], shown[labels[k]] = i, true
	}
	return picks, shown, labels
}

func (pv *UnitPreviewState) loadMeshes(fileID stingray.FileID, info *unit.Info, meshInfos []unit.MeshInfo, meshLayouts []unit.MeshLayout, gpuData []byte) (map[string]unit.Mesh, map[string]bool, error) {
	minLods, shownDefault, labels := pv.importPicks(info, meshInfos)
	mask, err := pv.visibilityMaskOf(fileID.Name)
	if err != nil {
		return nil, nil, err
	}
	visible := make(map[string][][]int)
	table := geometry.NewMeshTable(info, pv.lookupThinHash)
	for _, label := range labels {
		idx := minLods[label]
		mesh := meshInfos[idx]
		name := mesh.Header.MeshName
		if info.GeometryGroup.Value == 0 && len(info.GroupBones) == len(meshInfos) {
			name = info.GroupBones[idx]
		}
		if mesh.Header.LayoutIdx < 0 || int(mesh.Header.LayoutIdx) >= len(meshLayouts) {
			return nil, nil, errors.New("selected mesh has an invalid layout")
		}
		keep, err := geometry.DefaultVisibleTriangles(gpuData, meshLayouts[mesh.Header.LayoutIdx], mesh.Groups, mesh.Materials,
			pv.lookupThinHash(name), table, mask, pv.lookupThinHash, geometry.MeshReversesWinding(info, name))
		if err != nil {
			return nil, nil, err
		}
		if !slices.ContainsFunc(keep, func(group []int) bool { return len(group) > 0 }) {
			delete(minLods, label)
			delete(shownDefault, label)
			continue
		}
		visible[label] = keep
	}
	for _, label := range labels {
		if shownDefault[label] {
			pv.importExpected = append(pv.importExpected, label)
		}
	}
	meshesToLoad := make([]uint32, 0, len(minLods))
	for _, idx := range minLods {
		meshesToLoad = append(meshesToLoad, uint32(idx))
	}

	meshes := make(map[string]unit.Mesh)
	{
		var err error
		meshMap, err := meshread.LoadMeshes(bytes.NewReader(gpuData), info, meshInfos, meshLayouts, pv.boneMap, meshesToLoad)
		if err != nil {
			return nil, nil, err
		}
		for object, idx := range minLods {
			mesh := meshMap[uint32(idx)]
			if keep, ok := visible[object]; ok {
				for group, ordinals := range keep {
					indices := mesh.Indices[group]
					shown := make([]uint32, 0, 3*len(ordinals))
					for _, tri := range ordinals {
						shown = append(shown, indices[tri*3:tri*3+3]...)
					}
					mesh.Indices[group] = shown
				}
			}
			meshes[object] = mesh
		}
	}
	return meshes, shownDefault, nil
}

func overrideLUTMaterial(mat *material.Material, armorInfo *datalib.UnitData, camo enum.CamouflageType) {
	if mat == nil || mat.Textures == nil || armorInfo == nil {
		return
	}
	material_lut := stingray.Sum("material_lut").Thin()
	pattern_lut := stingray.Sum("pattern_lut").Thin()
	cape_lut := stingray.Sum("cape_lut").Thin()
	cape_gradient := stingray.Sum("cape_gradient").Thin()
	cape_nac := stingray.Sum("cape_nac").Thin()
	id_masks_array := stingray.Sum("id_masks_array").Thin()
	decal_scalar_fields := stingray.Sum("decal_scalar_fields").Thin()
	base_data := stingray.Sum("base_data").Thin()
	decal_sheet := stingray.Sum("decal_sheet").Thin()
	if _, contains := mat.Textures[material_lut]; contains && armorInfo.MaterialLut.Value != 0 {
		mat.Textures[material_lut] = armorInfo.MaterialLut
		for _, camoflagePiece := range armorInfo.CamoflagePieces {
			if camo == enum.CamouflageType_None || camo == enum.CamouflageType_Default {
				break
			}
			if camo == camoflagePiece.CamoflageType {
				mat.Textures[material_lut] = camoflagePiece.MaterialLut
				break
			}
		}
	}
	if _, contains := mat.Textures[pattern_lut]; contains && armorInfo.PatternLut.Value != 0 {
		mat.Textures[pattern_lut] = armorInfo.PatternLut
	}
	if _, contains := mat.Textures[cape_lut]; contains && armorInfo.CapeLut.Value != 0 {
		mat.Textures[cape_lut] = armorInfo.CapeLut
	}
	if _, contains := mat.Textures[cape_gradient]; contains && armorInfo.CapeGradient.Value != 0 {
		mat.Textures[cape_gradient] = armorInfo.CapeGradient
	}
	if _, contains := mat.Textures[cape_nac]; contains && armorInfo.CapeNac.Value != 0 {
		mat.Textures[cape_nac] = armorInfo.CapeNac
	}
	if _, contains := mat.Textures[base_data]; contains && armorInfo.BaseData.Value != 0 {
		mat.Textures[base_data] = armorInfo.BaseData
	}
	if _, contains := mat.Textures[decal_sheet]; contains && armorInfo.DecalSheet.Value != 0 {
		mat.Textures[decal_sheet] = armorInfo.DecalSheet
	}

	// id masks and decal scalar fields are the same texture, just named differently for armors and capes
	if _, contains := mat.Textures[id_masks_array]; contains && armorInfo.DecalScalarFields.Value != 0 {
		mat.Textures[id_masks_array] = armorInfo.DecalScalarFields
	}
	if _, contains := mat.Textures[decal_scalar_fields]; contains && armorInfo.DecalScalarFields.Value != 0 {
		mat.Textures[decal_scalar_fields] = armorInfo.DecalScalarFields
	}
}

func (pv *UnitPreviewState) finalizeObjectMaterials() error {
	pv.ml.Wait()
	for objectHash := range pv.objects {
		for mesh := range pv.objects[objectHash] {
			for group := range pv.objects[objectHash][mesh].materials {
				material := pv.objects[objectHash][mesh].materials[group]
				if err := pv.ml.FinalizeMaterialTextures(material); err != nil {
					return err
				}
				pv.objects[objectHash][mesh].materials[group] = material
			}
		}
	}
	return nil
}

func loadMaterialInfo(getResource common.GetResourceFunc, materialID stingray.FileID) (*material.Material, error) {
	if materialID.Name.Value == 0x0 {
		return nil, fmt.Errorf("nil material")
	}
	matData, ok, err := getResource(materialID, stingray.DataMain)
	if err != nil {
		return nil, fmt.Errorf("load material %v.material: %w", materialID.Name, err)
	}
	if !ok {
		return nil, fmt.Errorf("load material %v.material does not exist", materialID.Name)
	}
	mat, err := material.LoadMain(bytes.NewReader(matData))
	if err == nil && mat != nil && mat.BaseMaterial.Value == 0 {
		// fork (FORK.md 70): a material with no base is a base shader itself
		// (cyborg_elite_body_bullet, uber_shield_base used directly). Name it as its
		// own base, so the preview picks the shader family by that name.
		mat.BaseMaterial = materialID.Name
	}
	return mat, err
}

func (pv *UnitPreviewState) getArmorInfo(name stingray.Hash) (armorInfo *datalib.UnitData) {
	if pv.kitInfoOverride != nil {
		// batch kit renderer: one kit at a time, its data applies to whatever unit is loaded (capes)
		return pv.kitInfoOverride
	}
	selected := pv.getSelectedArchives()
	for _, set := range pv.armorSets {
		if !slices.Contains(selected, set.Archive) && !slices.Contains(pv.armorContextArchives, set.Archive) {
			continue
		}
		value, contains := set.UnitMetadata[name]
		if !contains {
			continue
		}

		armorInfo = &value
	}
	return
}

func (pv *UnitPreviewState) removeRenderedObject(nodeId stingray.Hash) {
	node, contains := pv.nodes[nodeId]
	if !contains {
		return
	}
	delete(pv.nodes, nodeId)

	for _, hash := range node.children {
		if _, contains := pv.nodes[hash.Name]; contains {
			pv.removeRenderedObject(hash.Name)
		}
		// several rendered objects may map to the same unit resource, so check if its already been removed
		if _, contains := pv.objects[hash]; !contains {
			return
		}
		for name := range pv.objects[hash] {
			pv.objects[hash][name].deleteObjects(pv.ml)
			pv.boundingBoxes[hash][name].deleteObjects(pv.ml)
		}
		pv.skeletons[hash].deleteObjects(pv.ml)
		delete(pv.objects, hash)
		pv.seeThroughStale = true
		delete(pv.boundingBoxes, hash)
		delete(pv.skeletons, hash)
		delete(pv.objectsShown, hash)
		delete(pv.objectsSelected, hash)
		delete(pv.objectsShownDefault, hash)
		delete(pv.aabb, hash)
		delete(pv.aabbMat, hash)
		delete(pv.meshPositions, hash)
		delete(pv.meshNormals, hash)
		delete(pv.skeletonPositions, hash)
	}
}

func (pv *UnitPreviewState) Clear() {
	pv.materialSwaps = nil
	pv.skin = nil
	for hash := range pv.nodes {
		pv.removeRenderedObject(hash)
	}
	pv.ml.DeleteAssetGradingLut()
	pv.boneMap = nil
}

// Calculate max zoom out distance
func (pv *UnitPreviewState) getMaxZoom(node unitPreviewNode, nodeId stingray.FileID, useSkeleton bool) (maxViewDistance float32) {
	// Get origin sphere around mesh
	var maxDistSqrFromOrigin float32
	var calcDistance func(unitPreviewNode, stingray.FileID, mgl32.Mat4, bool)
	calcDistance = func(curr unitPreviewNode, nodeId stingray.FileID, matrix mgl32.Mat4, useSkeleton bool) {
		for _, childHash := range curr.children {
			if child, contains := pv.nodes[childHash.Name]; contains && nodeId != childHash {
				calcDistance(child, childHash, matrix.Mul4(child.matrix), useSkeleton)
			}
			if _, contains := pv.objects[childHash]; contains {
				for name := range pv.objects[childHash] {
					for _, p := range pv.getAABBVertices(childHash, name) {
						maxDistSqrFromOrigin = max(maxDistSqrFromOrigin,
							matrix.Mul4(pv.aabbMat[childHash][name]).Mul4x1(p.Vec4(1.0)).Vec3().LenSqr())
					}
				}
				if skeletonVertices, contains := pv.skeletonPositions[childHash]; contains && useSkeleton {
					for _, sk := range skeletonVertices {
						maxDistSqrFromOrigin = max(maxDistSqrFromOrigin,
							matrix.Mul4x1(sk.Vec4(1.0)).Vec3().LenSqr())
					}
				}
			}
		}
	}
	calcDistance(node, nodeId, mgl32.Ident4(), useSkeleton)

	maxDistFromOrigin := float32(math.Sqrt(float64(maxDistSqrFromOrigin)))

	// Calculate camera distance to fit vertical frustum into disk orthogonal
	// to view direction with radius of the sphere. Ideally, we'd want
	// to fit the sphere into the frustum, but the disk should be close
	// enough.
	// tan(vfov/2) = maxDistFromOrigin/viewDistance
	maxViewDistance = float32(float64(maxDistFromOrigin) / math.Tan(float64(pv.vfov/2)))

	// We want to be able to zoom out a bit further.
	maxViewDistance = max(0.001, maxViewDistance*2)
	return
}

func (pv *UnitPreviewState) getNodeUnitFileID(nodeId stingray.Hash) (stingray.FileID, bool) {
	node, contains := pv.nodes[nodeId]
	if !contains {
		return stingray.FileID{}, contains
	}
	// this is not a node that just has one unit
	if len(node.children) != 1 {
		return stingray.FileID{}, false
	}
	hash := node.children[0]
	_, contains = pv.objects[hash]
	for !contains {
		node, contains = pv.nodes[hash.Name]
		if !contains {
			break
		}
		// this is not a node that just has one unit
		if len(node.children) != 1 {
			return stingray.FileID{}, false
		}
		hash = node.children[0]
		_, contains = pv.objects[hash]
	}
	return hash, contains
}

func (pv *UnitPreviewState) LoadLevel(fileID stingray.Hash, mainData []byte, entityInfo *entity.Entity) error {
	if pv.nodes == nil {
		pv.nodes = make(map[stingray.Hash]unitPreviewNode)
	}
	pv.ml.SetEntity(entityInfo)
	pv.enableAnimation = false

	pv.maxViewDistance = 0.001

	children := make([]stingray.FileID, 0)

	levelInfo, err := level.LoadLevel(bytes.NewReader(mainData), nil)
	if err != nil {
		return err
	}

	childrenRange := make(map[stingray.ThinHash][]stingray.FileID)
	for idx, unit := range levelInfo.Units {
		var collection *level.HashIndexRange
		for _, hashRange := range levelInfo.UnitHashIndexRange {
			if idx >= int(hashRange.End) || idx < int(hashRange.Start) || hashRange.Hash.Value == 0x0 {
				continue
			}
			collection = &hashRange
			if _, contains := childrenRange[collection.Hash]; !contains {
				childrenRange[collection.Hash] = make([]stingray.FileID, 0)
			}
		}
		childId := stingray.NewFileID(unit.UUID, stingray.Hash{})
		if collection == nil {
			children = append(children, childId)
		} else {
			childrenRange[collection.Hash] = append(childrenRange[collection.Hash], childId)
		}
		unitID := stingray.NewFileID(unit.Hash, UNIT)
		pv.nodes[unit.UUID] = unitPreviewNode{
			name:     pv.lookupHash(unit.Name),
			shown:    true,
			matrix:   unit.Matrix(),
			children: []stingray.FileID{unitID},
			parent:   fileID,
		}
		if _, contains := pv.objects[unitID]; contains {
			continue
		}
		unitMainData, exists, err := pv.getResource(unitID, stingray.DataMain)
		if err != nil {
			return fmt.Errorf("loading %v.unit data in %v.level: %v", pv.lookupHash(unit.Hash), pv.lookupHash(fileID), err)
		}
		if !exists {
			return fmt.Errorf("%v.unit in %v.level does not exist", pv.lookupHash(unit.Hash), pv.lookupHash(fileID))
		}

		// Some units won't have GPU data but will have terrain or geometry group info
		unitGpuData, _, _ := pv.getResource(unitID, stingray.DataGPU)

		err = pv.loadUnit(unitID, unitMainData, unitGpuData)
		if err != nil {
			return fmt.Errorf("loading %v.unit in %v.level for rendering: %v", pv.lookupHash(unit.Hash), pv.lookupHash(fileID), err)
		}
	}

	for _, speedtree := range levelInfo.Speedtrees {
		speedtreeID := stingray.NewFileID(speedtree.Hash, SPEEDTREE)
		if _, contains := pv.objects[speedtreeID]; !contains {
			speedtreeMainData, exists, err := pv.getResource(speedtreeID, stingray.DataMain)
			if err != nil {
				return fmt.Errorf("loading %v.speedtree data in %v.level: %v", pv.lookupHash(speedtree.Hash), pv.lookupHash(fileID), err)
			}
			if !exists {
				return fmt.Errorf("%v.speedtree in %v.level does not exist", pv.lookupHash(speedtree.Hash), pv.lookupHash(fileID))
			}

			// Some units won't have GPU data but will have terrain or geometry group info
			speedtreeGpuData, _, _ := pv.getResource(speedtreeID, stingray.DataGPU)

			err = pv.loadSpeedtree(speedtreeID, speedtreeMainData, speedtreeGpuData)
			if err != nil {
				return fmt.Errorf("loading %v.speedtree in %v.level for rendering: %v", pv.lookupHash(speedtree.Hash), pv.lookupHash(fileID), err)
			}
		}
		for idx, transform := range speedtree.Transforms {
			var collection *level.HashIndexRange
			for _, hashRange := range speedtree.Layers {
				if idx >= int(hashRange.End) || idx < int(hashRange.Start) || hashRange.Hash.Value == 0x0 {
					continue
				}
				collection = &hashRange
				if _, contains := childrenRange[collection.Hash]; !contains {
					childrenRange[collection.Hash] = make([]stingray.FileID, 0)
				}
			}
			nodeHash := stingray.Sum(pv.lookupHash(speedtree.Hash) + fmt.Sprintf(" instance %v", idx))
			childId := stingray.NewFileID(nodeHash, stingray.Hash{})
			if collection == nil {
				children = append(children, childId)
			} else {
				childrenRange[collection.Hash] = append(childrenRange[collection.Hash], childId)
			}
			quat := mgl32.QuatSlerp(transform.MinRotation.Quat(), transform.MaxRotation.Quat(), 0.5)
			speedtreeTransform := stingray.Transform{
				PositionVec: transform.Position.Vec3(),
				RotationVec: quat.V.Vec4(quat.W),
				ScaleVec:    mgl32.Vec3{1.0, 1.0, 1.0},
			}
			pv.nodes[childId.Name] = unitPreviewNode{
				name:     pv.lookupHash(speedtree.Hash) + fmt.Sprintf(" instance %v", idx),
				shown:    true,
				matrix:   speedtreeTransform.Matrix(),
				children: []stingray.FileID{speedtreeID},
				parent:   fileID,
			}
		}
	}

	for idx, prefab := range levelInfo.Prefabs {
		var collection *level.HashIndexRange
		for _, hashRange := range levelInfo.PrefabHashIndexRange {
			if idx >= int(hashRange.End) || idx < int(hashRange.Start) || hashRange.Hash.Value == 0x0 {
				continue
			}
			collection = &hashRange
			if _, contains := childrenRange[collection.Hash]; !contains {
				childrenRange[collection.Hash] = make([]stingray.FileID, 0)
			}
		}
		childId := stingray.NewFileID(prefab.Name, stingray.Hash{})
		if collection == nil {
			children = append(children, childId)
		} else {
			childrenRange[collection.Hash] = append(childrenRange[collection.Hash], childId)
		}
		if _, contains := pv.nodes[prefab.Name]; contains {
			continue
		}
		prefabMainData, exists, err := pv.getResource(stingray.NewFileID(prefab.Path, stingray.Sum("prefab")), stingray.DataMain)
		if err != nil {
			return fmt.Errorf("loading %v.prefab data in %v.level: %v", pv.lookupHash(prefab.Path), pv.lookupHash(fileID), err)
		}
		if !exists {
			return fmt.Errorf("%v.prefab in %v.level does not exist", pv.lookupHash(prefab.Path), pv.lookupHash(fileID))
		}

		prefabId := stingray.NewFileID(prefab.Path, PREFAB)
		nestedChildren, err := pv.loadPrefab(prefabId, prefabMainData)
		if err != nil {
			return fmt.Errorf("loading %v.prefab in %v.level for rendering: %v", pv.lookupHash(prefab.Path), pv.lookupHash(fileID), err)
		}
		pv.nodes[prefab.Name] = unitPreviewNode{
			name:     pv.lookupHash(prefab.Name),
			shown:    true,
			matrix:   prefab.Matrix(),
			children: nestedChildren,
			parent:   fileID,
		}
	}

	for idx, prefab := range levelInfo.EmbeddedPrefabs {
		var collection *level.HashIndexRange
		for _, hashRange := range levelInfo.PrefabHashIndexRange {
			if idx >= int(hashRange.End) || idx < int(hashRange.Start) || hashRange.Hash.Value == 0x0 {
				continue
			}
			collection = &hashRange
			if _, contains := childrenRange[collection.Hash]; !contains {
				childrenRange[collection.Hash] = make([]stingray.FileID, 0)
			}
		}
		childId := stingray.NewFileID(prefab.EmbeddedPrefabTransform.Hash, stingray.Hash{})
		if collection == nil {
			children = append(children, childId)
		} else {
			childrenRange[collection.Hash] = append(childrenRange[collection.Hash], childId)
		}
		if _, contains := pv.nodes[prefab.EmbeddedPrefabTransform.Hash]; contains {
			continue
		}
		prefabId := stingray.NewFileID(prefab.EmbeddedPrefabTransform.Hash, PREFAB)
		nestedChildren, err := pv.loadPrefabInfo(prefabId, &prefab.Prefab)
		if err != nil {
			return fmt.Errorf("loading embedded %v.prefab in %v.level for rendering: %v", pv.lookupHash(prefab.EmbeddedPrefabTransform.Hash), pv.lookupHash(fileID), err)
		}
		pv.nodes[prefab.EmbeddedPrefabTransform.Hash] = unitPreviewNode{
			name:     pv.lookupHash(prefab.EmbeddedPrefabTransform.Hash),
			shown:    true,
			matrix:   prefab.Matrix(),
			children: nestedChildren,
			parent:   fileID,
		}
	}

	for collectionHash, collectionChildren := range childrenRange {
		name := pv.lookupThinHash(collectionHash)
		collectionId := stingray.NewFileID(stingray.Sum(name), stingray.Sum("collection"))
		if strings.HasPrefix(name, "0x") {
			hash := stingray.Hash{
				Value: uint64(collectionHash.Value) << 32,
			}
			collectionId = stingray.NewFileID(hash, stingray.Sum("collection"))
		}
		pv.nodes[collectionId.Name] = unitPreviewNode{
			name:     name,
			shown:    true,
			matrix:   mgl32.Ident4(),
			children: collectionChildren,
			parent:   fileID,
		}
		children = append(children, collectionId)
	}

	pv.root = unitPreviewNode{
		name:     pv.lookupHash(fileID),
		shown:    true,
		matrix:   mgl32.Ident4(),
		children: children,
		parent:   stingray.Hash{},
	}
	pv.rootHash = stingray.NewFileID(fileID, LEVEL)
	pv.maxViewDistance = pv.getMaxZoom(pv.root, pv.rootHash, false)

	return pv.finalizeObjectMaterials()
}

func (pv *UnitPreviewState) LoadPrefab(fileID stingray.Hash, mainData []byte, entityInfo *entity.Entity) error {
	if pv.nodes == nil {
		pv.nodes = make(map[stingray.Hash]unitPreviewNode)
	}
	pv.ml.SetEntity(entityInfo)
	pv.enableAnimation = false

	pv.maxViewDistance = 0.001

	prefabID := stingray.NewFileID(fileID, PREFAB)

	children, err := pv.loadPrefab(prefabID, mainData)
	pv.root = unitPreviewNode{
		name:     pv.lookupHash(fileID),
		shown:    true,
		matrix:   mgl32.Ident4(),
		children: children,
		parent:   stingray.Hash{},
	}
	pv.rootHash = stingray.NewFileID(fileID, PREFAB)
	pv.maxViewDistance = pv.getMaxZoom(pv.root, pv.rootHash, false)

	if err != nil {
		return err
	}
	return pv.finalizeObjectMaterials()
}

func (pv *UnitPreviewState) loadPrefab(fileID stingray.FileID, mainData []byte) ([]stingray.FileID, error) {
	info, err := prefab.Load(bytes.NewReader(mainData))
	if err != nil {
		return []stingray.FileID{}, err
	}
	return pv.loadPrefabInfo(fileID, info)
}

func (pv *UnitPreviewState) loadPrefabInfo(fileID stingray.FileID, info *prefab.Prefab) ([]stingray.FileID, error) {
	contents := make([]stingray.FileID, 0)
	for _, unit := range info.Units {
		var err error
		unitID := stingray.NewFileID(unit.Hash, UNIT)
		nodeID := stingray.NewFileID(unit.UUID, stingray.Hash{})
		if _, contains := pv.objects[unitID]; contains {
			contents = append(contents, nodeID)
			pv.nodes[unit.UUID] = unitPreviewNode{
				name:     pv.lookupHash(unit.Name),
				shown:    true,
				matrix:   unit.Matrix(),
				children: []stingray.FileID{unitID},
				parent:   fileID.Name,
			}
			continue
		}
		unitMainData, exists, err := pv.getResource(unitID, stingray.DataMain)
		if err != nil {
			return contents, fmt.Errorf("loading %v.unit data in %v.prefab: %v", pv.lookupHash(unit.Hash), pv.lookupHash(fileID.Name), err)
		}
		if !exists {
			return contents, fmt.Errorf("%v.unit in %v.prefab does not exist", pv.lookupHash(unit.Hash), pv.lookupHash(fileID.Name))
		}

		// Some units won't have GPU data but will have terrain or geometry group info
		unitGpuData, _, _ := pv.getResource(unitID, stingray.DataGPU)

		err = pv.loadUnit(unitID, unitMainData, unitGpuData)
		if err != nil {
			return contents, fmt.Errorf("loading %v.unit in %v.prefab for rendering: %v", pv.lookupHash(unit.Hash), pv.lookupHash(fileID.Name), err)
		}
		contents = append(contents, nodeID)
		pv.nodes[unit.UUID] = unitPreviewNode{
			name:     pv.lookupHash(unit.Name),
			shown:    true,
			matrix:   unit.Matrix(),
			children: []stingray.FileID{unitID},
			parent:   fileID.Name,
		}
	}

	for _, prefab := range info.NestedPrefabs {
		var err error
		var nestedChildren []stingray.FileID
		nodeID := stingray.NewFileID(prefab.Name, stingray.Hash{})
		prefabID := stingray.NewFileID(prefab.Path, PREFAB)
		if _, contains := pv.nodes[prefab.Name]; contains {
			contents = append(contents, nodeID)
			continue
		}
		prefabMainData, exists, err := pv.getResource(prefabID, stingray.DataMain)
		if err != nil {
			return contents, fmt.Errorf("loading %v.prefab data in %v.prefab: %v", pv.lookupHash(prefab.Path), pv.lookupHash(fileID.Name), err)
		}
		if !exists {
			return contents, fmt.Errorf("%v.prefab in %v.prefab does not exist", pv.lookupHash(prefab.Path), pv.lookupHash(fileID.Name))
		}

		nestedChildren, err = pv.loadPrefab(prefabID, prefabMainData)
		if err != nil {
			return contents, fmt.Errorf("loading %v.unit in %v.prefab for rendering: %v", pv.lookupHash(prefab.Path), pv.lookupHash(fileID.Name), err)
		}
		contents = append(contents, nodeID)
		pv.nodes[prefab.Name] = unitPreviewNode{
			name:     pv.lookupHash(prefab.Name),
			shown:    true,
			matrix:   prefab.Matrix(),
			children: nestedChildren,
			parent:   fileID.Name,
		}
	}

	return contents, nil
}

func (pv *UnitPreviewState) LoadUnit(fileID stingray.Hash, mainData, gpuData []byte, entityInfo *entity.Entity) error {
	if pv.nodes == nil {
		pv.nodes = make(map[stingray.Hash]unitPreviewNode)
	}
	pv.ml.SetEntity(entityInfo)
	pv.enableAnimation = true

	unitID := stingray.NewFileID(fileID, UNIT)
	pv.root = unitPreviewNode{
		name:     pv.lookupHash(fileID),
		shown:    true,
		matrix:   mgl32.Ident4(),
		children: []stingray.FileID{unitID},
		parent:   stingray.Hash{},
	}
	pv.rootHash = unitID
	pv.nodes[fileID] = pv.root

	if err := pv.loadUnit(unitID, mainData, gpuData); err != nil {
		return err
	}

	if err := pv.finalizeObjectMaterials(); err != nil {
		return err
	}

	pv.maxViewDistance = pv.getMaxZoom(pv.root, pv.rootHash, len(pv.aabb[unitID]) == 0)

	return nil
}

func (pv *UnitPreviewState) loadBones(fileID stingray.Hash) error {
	bonesMainData, exists, err := pv.getResource(stingray.NewFileID(fileID, stingray.Sum("bones")), stingray.DataMain)
	if err != nil {
		return fmt.Errorf("loading %v.bones data: %v", pv.lookupHash(fileID), err)
	}
	if !exists {
		return fmt.Errorf("%v.bones does not exist", pv.lookupHash(fileID))
	}

	info, err := bones.LoadBones(bytes.NewReader(bonesMainData))
	if err != nil {
		return fmt.Errorf("parsing %v.bones data: %v", pv.lookupHash(fileID), err)
	}

	boneMap := make(map[stingray.ThinHash]uint8)
	for idx, hash := range info.Hashes {
		boneMap[hash] = uint8(idx)
	}
	pv.boneMap = boneMap
	return nil
}

func materialShown(slot string) bool {
	return !strings.Contains(slot, "gibs") && slot != "transparent"
}

func (pv *UnitPreviewState) loadUnit(fileID stingray.FileID, mainData, gpuData []byte) error {
	info, err := unit.LoadInfo(bytes.NewReader(mainData))
	if err != nil {
		return err
	}

	// Animation, state machines and riders are not part of the tile helper (animation is out of 8b).

	setModelPos := len(pv.objects) == 0

	if pv.objects == nil {
		pv.objects = make(map[stingray.FileID]map[string]unitPreviewObject)
		pv.objectOverrides = make(map[stingray.FileID]stingray.FileID)
		pv.boundingBoxes = make(map[stingray.FileID]map[string]unitPreviewObject)
		pv.objectsShown = make(map[stingray.FileID]map[string]bool)
		pv.objectsSelected = make(map[stingray.FileID]map[string]bool)
		pv.objectsShownDefault = make(map[stingray.FileID]map[string]bool)
		pv.aabb = make(map[stingray.FileID]map[string][2]mgl32.Vec3)
		pv.aabbMat = make(map[stingray.FileID]map[string]mgl32.Mat4, 0)
		pv.meshPositions = make(map[stingray.FileID]map[string][][3]float32)
		pv.meshNormals = make(map[stingray.FileID]map[string][][3]float32)
		pv.skeletonPositions = make(map[stingray.FileID][]mgl32.Vec3)
	}

	var meshes map[string]unit.Mesh
	var defaultShown map[string]bool
	if len(info.MeshInfos) > 0 && info.GeometryGroup.Value == 0x0 {
		meshes, defaultShown, err = pv.loadMeshes(fileID, info, info.MeshInfos, info.MeshLayouts, gpuData)
		if err != nil {
			return err
		}
	} else if len(info.TerrainInfos) > 0 {
		mesh, err := unit.LoadTerrain(info.TerrainInfos[0])
		if err != nil {
			return err
		}
		terrainConversionMatrix := mgl32.Rotate3DX(math.Pi).Mat4().Mul4(stingray.ToGLTFMatrix)
		for i := range mesh.Positions {
			mesh.Positions[i] = terrainConversionMatrix.Mul4x1(mgl32.Vec3(mesh.Positions[i]).Vec4(1)).Vec3()
			mesh.Normals[i] = terrainConversionMatrix.Mul4x1(mgl32.Vec3(mesh.Normals[i]).Vec4(1)).Vec3()
			mesh.Tangents[i] = terrainConversionMatrix.Mul4x1(mgl32.Vec4(mesh.Tangents[i]))
			mesh.Bitangents[i] = terrainConversionMatrix.Mul4x1(mgl32.Vec3(mesh.Bitangents[i]).Vec4(1)).Vec3()
		}
		meshes = make(map[string]unit.Mesh)
		meshes["terrain"] = mesh
		pv.importExpected = append(pv.importExpected, "terrain")
		info.Materials[stingray.Sum("terrain").Thin()] = fileID.Name
		defaultShown = map[string]bool{"terrain": true}
	} else if info.GeometryGroup.Value != 0x0 && info.GeometryGroup.Value != probe.DevGeometryGroup {
		geoID := fileID
		meshInfos, layouts, geoGPU, err := probe.GeometryGroupMeshInfos(pv.getResource, info, geoID, true)
		if err != nil {
			return err
		}
		meshes, defaultShown, err = pv.loadMeshes(fileID, info, meshInfos, layouts, geoGPU)
		if err != nil {
			return err
		}
	}

	var contains bool
	if _, contains = pv.objects[fileID]; contains {
		for name := range pv.objects[fileID] {
			pv.objects[fileID][name].deleteObjects(pv.ml)
			pv.boundingBoxes[fileID][name].deleteObjects(pv.ml)
		}
		pv.skeletons[fileID].deleteObjects(pv.ml)
	}

	if !contains {
		pv.objectsShownDefault[fileID] = defaultShown
		pv.objectsShown[fileID] = maps.Clone(defaultShown)
		pv.objectsSelected[fileID] = maps.Clone(defaultShown)
		pv.objectOverrides[fileID] = fileID
	} else {
		// If a user has hidden a mesh, don't unhide it when we update the asset overrides
		// but also make sure the correct mesh names are being used
		for name := range pv.objectsShown[fileID] {
			if _, contains := defaultShown[name]; !contains {
				delete(pv.objectsShownDefault[fileID], name)
				delete(pv.objectsShown[fileID], name)
				delete(pv.objectsSelected[fileID], name)
				continue
			}
		}
		for name := range defaultShown {
			if _, contains := pv.objectsShown[fileID][name]; !contains {
				pv.objectsShownDefault[fileID][name] = defaultShown[name]
				pv.objectsShown[fileID][name] = defaultShown[name]
				pv.objectsSelected[fileID][name] = defaultShown[name]
			}
		}
	}
	pv.objects[fileID] = make(map[string]unitPreviewObject)
	pv.seeThroughStale = true
	pv.meshPositions[fileID] = make(map[string][][3]float32)
	pv.meshNormals[fileID] = make(map[string][][3]float32)
	pv.aabb[fileID] = make(map[string][2]mgl32.Vec3)
	pv.aabbMat[fileID] = make(map[string]mgl32.Mat4, 0)
	pv.boundingBoxes[fileID] = make(map[string]unitPreviewObject)
	for name, mesh := range meshes {
		pv.aabb[fileID][name] = [2]mgl32.Vec3{mesh.Info.Header.AABB.Min, mesh.Info.Header.AABB.Max}
		pv.aabbMat[fileID][name] = info.Bones[mesh.Info.Header.AABBTransformIndex].Matrix
		if hb := pv.aabb[fileID][name]; hb[0] == hb[1] && len(mesh.Positions) > 0 {
			// fork (FORK.md 69): a geometry-group mesh the unit does not list has no box
			// (it framed a point and the camera could not move); measure the vertices,
			// in the space of the bone that places the mesh.
			var acc probe.BoxAcc
			for _, p := range mesh.Positions {
				acc.AddPoint(p)
			}
			pv.aabb[fileID][name] = acc.Box()
			pv.aabbMat[fileID][name] = info.Bones[mesh.Info.Header.TransformIdx].Matrix
		} else if box, ok := probe.OversizedAABBFix(pv.aabb[fileID][name], mesh.Positions); ok {
			// The header box is far larger than the mesh (cyborg_fighter: about 500 m for a
			// 20 m aircraft), so framing on it shrank the model to a pixel in the Model Grid.
			// Use the vertices' own box, in the space the mesh is drawn in.
			pv.aabb[fileID][name] = box
			pv.aabbMat[fileID][name] = info.Bones[mesh.Info.Header.TransformIdx].Matrix
		}

		if len(mesh.Positions) == 0 {
			// gui logger warning probably
			fmt.Printf("mesh %v contains no positions\n", name)
			continue
		}
		if len(mesh.Normals) == 0 {
			// gui logger warning probably
			fmt.Printf("mesh %v contains no normals\n", name)
			continue
		}
		if len(mesh.UVCoords) == 0 || len(mesh.UVCoords[0]) == 0 {
			// fork: flat-coloured meshes (level markers, editor gizmos: the
			// weapon spawner markers, cache_loot_marker...) have no UVs. They
			// were skipped, so the unit had nothing to draw. Give them UV 0,0.
			mesh.UVCoords = [][][2]float32{make([][2]float32, len(mesh.Positions))}
		}

		object := unitPreviewObject{}
		object.matrix = info.Bones[mesh.Info.Header.TransformIdx].Matrix
		object.name = fileID.Name
		object.skinMap = int(mesh.Info.Header.SkeletonMapIdx)
		wireframe := preview_mats.NewWireframeMaterial()
		err = wireframe.Generate()
		if err != nil {
			return err
		}
		// Share the viewport's BoneMatricesBlock so the wireframe follows the playing clip;
		// this also frees the private block Generate made (it was never deleted).
		pv.ml.HandleGlobalBlocks(wireframe.BaseMaterial)
		object.wireframe = wireframe

		normalVis := preview_mats.NewNormalVisMaterial()
		err = normalVis.Generate()
		if err != nil {
			return err
		}
		object.normalVis = normalVis

		// Create index buffers
		{
			object.genObjects(0)
			object.ibos = make([]uint32, len(mesh.Indices))
			gl.GenBuffers(int32(len(object.ibos)), &object.ibos[0])

			for idx := range object.materials {
				// release textures and delete shaders from old materials
				pv.ml.DeleteMaterial(object.materials[idx])
			}
			armorInfo := pv.getArmorInfo(object.name)
			object.materials = make([]preview_mats.Material, 0, len(mesh.Indices))
			object.seeThrough = object.seeThrough[:0]
			for group := range mesh.Info.Groups {
				idx := mesh.Info.Groups[group].MaterialIdx
				matID := mesh.Info.Materials[idx]
				matFileName, ok := info.Materials[matID]
				name := pv.lookupThinHash(matID)
				if !ok {
					if unitMapsNoMaterial(info) {
						// fork: a unit that maps none of its mesh materials (cut content such as
						// drilling_charge, whose slots are lambert1 / m_hellpod) would draw nothing
						// but a wireframe. Draw it with the plain fallback material instead. Units
						// that map some materials keep skipping the rest: those are the helper
						// meshes (culling, shadow) the game never draws.
						missingID := stingray.NewFileID(stingray.Sum("filediver missing material "+name), MATERIAL)
						object.materials = append(object.materials, pv.ml.LoadMaterial(missingID, name, materialShown(name), nil, nil, fileID))
					}
					continue
				}
				materialID := stingray.NewFileID(pv.swappedMaterial(fileID, matID, matFileName), MATERIAL)

				mat, err := loadMaterialInfo(pv.getResource, materialID)
				if err != nil {
					fmt.Printf("[warning] loading material %v: %v\n", pv.lookupHash(materialID.Name), err)
				}
				// does not change any state if the material or armor info is nil
				//     or the material doesn't contain the correct textures
				overrideLUTMaterial(mat, armorInfo, pv.selectedCamo)

				material := pv.ml.LoadMaterial(materialID, name, materialShown(name), mat, nil, fileID)
				override := materialID
				if pv.getOverride != nil {
					override = pv.getOverride(materialID)
				}
				material.SetOverride(override)
				object.materials = append(object.materials, material)
				seeThrough := materialSeeThroughKind(name, materialID.Name, mat, pv.lookupHash)
				object.seeThrough = append(object.seeThrough, seeThrough)
				if seeThrough != seeThroughNone {
					material.SetShown(seeThrough.shownAtLoad(materialShown(name)))
				}
			}
		}

		if len(mesh.Positions) != len(mesh.UVCoords[0]) {
			return errors.New("expected positions and UVs to have the same length")
		}

		object.numVertices = int32(len(mesh.Positions))

		// Upload object data
		{
			gl.BindVertexArray(object.vao)

			positionsSize := len(mesh.Positions) * 3 * 4
			normalsSize := len(mesh.Normals) * 3 * 4
			uvsSize := len(mesh.UVCoords[0]) * 2 * 4
			tangentsSize := len(mesh.Tangents) * 4 * 4
			bitangentsSize := len(mesh.Bitangents) * 3 * 4
			boneIndicesSize := 0
			if len(mesh.BoneIndices) > 0 {
				boneIndicesSize = len(mesh.BoneIndices[0]) * 4
			}
			boneWeightsSize := len(mesh.BoneWeights) * 4 * 4

			gl.BindBuffer(gl.ARRAY_BUFFER, object.vbo)
			gl.BufferData(gl.ARRAY_BUFFER, positionsSize+normalsSize+uvsSize*min(len(mesh.UVCoords), 3)+tangentsSize+bitangentsSize+boneIndicesSize+boneWeightsSize, nil, gl.STATIC_DRAW)
			offset := 0
			//
			gl.BufferSubData(gl.ARRAY_BUFFER, offset, positionsSize, gl.Ptr(mesh.Positions))
			gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, 3*4, uintptr(offset))
			gl.EnableVertexAttribArray(0)
			offset += positionsSize
			//
			gl.BufferSubData(gl.ARRAY_BUFFER, offset, normalsSize, gl.Ptr(mesh.Normals))
			gl.VertexAttribPointerWithOffset(1, 3, gl.FLOAT, true, 3*4, uintptr(offset))
			gl.EnableVertexAttribArray(1)
			offset += normalsSize
			//
			gl.BufferSubData(gl.ARRAY_BUFFER, offset, tangentsSize, gl.Ptr(mesh.Tangents))
			gl.VertexAttribPointerWithOffset(2, 3, gl.FLOAT, true, 4*4, uintptr(offset))
			gl.EnableVertexAttribArray(2)
			offset += tangentsSize
			//
			gl.BufferSubData(gl.ARRAY_BUFFER, offset, bitangentsSize, gl.Ptr(mesh.Bitangents))
			gl.VertexAttribPointerWithOffset(3, 3, gl.FLOAT, true, 3*4, uintptr(offset))
			gl.EnableVertexAttribArray(3)
			offset += bitangentsSize
			//
			for layer, uvcoords := range mesh.UVCoords[:min(len(mesh.UVCoords), 3)] {
				index := uint32(4 + layer)
				uvsSize := len(uvcoords) * 2 * 4
				fmt.Printf("size %v offset %v index %v\n", uvsSize, offset, index)
				gl.BufferSubData(gl.ARRAY_BUFFER, offset, uvsSize, gl.Ptr(uvcoords))
				gl.VertexAttribPointerWithOffset(index, 2, gl.FLOAT, false, 2*4, uintptr(offset))
				gl.EnableVertexAttribArray(index)
				offset += uvsSize
			}

			if boneIndicesSize > 0 {
				gl.BufferSubData(gl.ARRAY_BUFFER, offset, boneIndicesSize, gl.Ptr(mesh.BoneIndices[0]))
				gl.VertexAttribIPointerWithOffset(14, 4, gl.UNSIGNED_BYTE, 4, uintptr(offset))
				gl.EnableVertexAttribArray(14)
				offset += boneIndicesSize

				gl.BufferSubData(gl.ARRAY_BUFFER, offset, boneWeightsSize, gl.Ptr(mesh.BoneWeights))
				gl.VertexAttribPointerWithOffset(15, 4, gl.FLOAT, false, 4*4, uintptr(offset))
				gl.EnableVertexAttribArray(15)
				offset += boneWeightsSize
			}

			// Setup instance model/normal matrix attributes
			gl.BindBuffer(gl.ARRAY_BUFFER, object.imbo)
			gl.EnableVertexAttribArray(7)
			gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
			gl.VertexAttribDivisor(7, 1)

			gl.EnableVertexAttribArray(8)
			gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
			gl.VertexAttribDivisor(8, 1)

			gl.EnableVertexAttribArray(9)
			gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
			gl.VertexAttribDivisor(9, 1)

			gl.EnableVertexAttribArray(10)
			gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
			gl.VertexAttribDivisor(10, 1)

			gl.EnableVertexAttribArray(11)
			gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
			gl.VertexAttribDivisor(11, 1)

			gl.EnableVertexAttribArray(12)
			gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
			gl.VertexAttribDivisor(12, 1)

			gl.EnableVertexAttribArray(13)
			gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
			gl.VertexAttribDivisor(13, 1)

			object.numIndices = make([]int32, len(mesh.Indices))
			object.indexType = make([]uint32, len(mesh.Indices))
			for group, indices := range mesh.Indices {
				if pv.kitMaxEdge > 0 {
					indices = dropStretchedTriangles(indices, mesh.Positions, object.matrix, pv.kitMaxEdge)
				}
				gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, object.ibos[group])
				if len(indices) == 0 {
					object.numIndices[group] = 0
					object.indexType[group] = gl.UNSIGNED_INT
					continue
				}
				gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(indices)*4, gl.Ptr(indices), gl.STATIC_DRAW)
				object.numIndices[group] = int32(len(indices))
				object.indexType[group] = gl.UNSIGNED_INT
			}

			gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, 0)
			gl.BindBuffer(gl.ARRAY_BUFFER, 0)
		}
		pv.meshPositions[fileID][name] = mesh.Positions
		pv.meshNormals[fileID][name] = mesh.Normals

		pv.objects[fileID][name] = object
		pv.seeThroughStale = true

		// Upload bounding box data
		{
			boundingBox := unitPreviewObject{}
			boundingBox.genObjects(1)
			gl.BindVertexArray(boundingBox.vao)

			verts := pv.getAABBVertices(fileID, name)
			gl.BindBuffer(gl.ARRAY_BUFFER, boundingBox.vbo)
			gl.BufferData(gl.ARRAY_BUFFER, len(verts)*3*4, gl.Ptr(verts[:]), gl.STATIC_DRAW)

			boundingBox.numIndices[0] = int32(len(aabbIndices))
			boundingBox.numVertices = int32(len(verts))
			gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, boundingBox.ibos[0])
			gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, int(boundingBox.numIndices[0]*4), gl.Ptr(aabbIndices[:]), gl.STATIC_DRAW)

			gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 3*4, nil)
			gl.EnableVertexAttribArray(0)

			// Setup instance model/normal matrix attributes
			gl.BindBuffer(gl.ARRAY_BUFFER, boundingBox.imbo)
			gl.EnableVertexAttribArray(7)
			gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
			gl.VertexAttribDivisor(7, 1)

			gl.EnableVertexAttribArray(8)
			gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
			gl.VertexAttribDivisor(8, 1)

			gl.EnableVertexAttribArray(9)
			gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
			gl.VertexAttribDivisor(9, 1)

			gl.EnableVertexAttribArray(10)
			gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
			gl.VertexAttribDivisor(10, 1)

			gl.EnableVertexAttribArray(11)
			gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
			gl.VertexAttribDivisor(11, 1)

			gl.EnableVertexAttribArray(12)
			gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
			gl.VertexAttribDivisor(12, 1)

			gl.EnableVertexAttribArray(13)
			gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
			gl.VertexAttribDivisor(13, 1)

			gl.BindBuffer(gl.ARRAY_BUFFER, 0)

			pv.boundingBoxes[fileID][name] = boundingBox
		}
	}

	pv.loadSkeleton(info, fileID)

	if pv.autoZoomEnabled {
		pv.doAutoZoomNextFrame = true
	}

	if setModelPos {
		for name := range pv.objects[fileID] {
			if shown, contains := pv.objectsShown[fileID][name]; contains && !shown {
				continue
			}
			pv.modelPos = pv.objects[fileID][name].matrix.Inv().Mul4x1(mgl32.Vec4{0, 0, 0, 1})
			break
		}
	}

	return nil
}

func (pv *UnitPreviewState) loadSkeleton(info *unit.Info, fileID stingray.FileID) {
	skeletonVertices := make([]mgl32.Vec3, 0)
	skeletonBoneWeights := make([]mgl32.Vec4, 0)
	skeletonBoneIndices := make([][4]uint8, 0)
	skeletonIndices := make([]uint32, 0)
	root := info.Bones[0]
	var recurseSkeleton func(unit.Bone) uint32
	recurseSkeleton = func(curr unit.Bone) uint32 {
		currentVertex := uint32(len(skeletonVertices))
		skeletonVertices = append(skeletonVertices, curr.Matrix.Mul4x1(mgl32.Vec4{0.0, 0.0, 0.0, 1.0}).Vec3())
		if boneIdx, contains := pv.boneMap[curr.NameHash]; contains {
			skeletonBoneWeights = append(skeletonBoneWeights, mgl32.Vec4{1.0, 0.0, 0.0, 0.0})
			skeletonBoneIndices = append(skeletonBoneIndices, [4]uint8{boneIdx})
		} else {
			skeletonBoneWeights = append(skeletonBoneWeights, mgl32.Vec4{1.0, 0.0, 0.0, 0.0})
			skeletonBoneIndices = append(skeletonBoneIndices, [4]uint8{0})
		}
		for _, idx := range curr.Children {
			childVertexIdx := recurseSkeleton(info.Bones[idx])
			skeletonIndices = append(skeletonIndices, currentVertex, childVertexIdx)
		}
		return currentVertex
	}
	recurseSkeleton(root)

	if len(skeletonIndices) > 0 {
		if pv.skeletons == nil {
			pv.skeletons = make(map[stingray.FileID]unitPreviewObject)
		}
		skeletonDataLength := len(skeletonVertices)*3*4 + len(skeletonBoneIndices)*4 + len(skeletonBoneWeights)*4*4
		offset := 0

		skeleton := unitPreviewObject{}
		skeleton.genObjects(1)
		gl.BindVertexArray(skeleton.vao)
		gl.BindBuffer(gl.ARRAY_BUFFER, skeleton.vbo)
		gl.BufferData(gl.ARRAY_BUFFER, skeletonDataLength, nil, gl.STATIC_DRAW)

		gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, skeleton.ibos[0])
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(skeletonIndices)*4, gl.Ptr(skeletonIndices), gl.STATIC_DRAW)

		gl.BufferSubData(gl.ARRAY_BUFFER, offset, len(skeletonVertices)*3*4, gl.Ptr(skeletonVertices))
		gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, 3*4, uintptr(offset))
		gl.EnableVertexAttribArray(0)
		offset += len(skeletonVertices) * 3 * 4

		if len(skeletonBoneIndices) > 0 {
			gl.BufferSubData(gl.ARRAY_BUFFER, offset, len(skeletonBoneIndices)*4, gl.Ptr(skeletonBoneIndices))
			gl.VertexAttribIPointerWithOffset(14, 4, gl.UNSIGNED_BYTE, 4, uintptr(offset))
			gl.EnableVertexAttribArray(14)
			offset += len(skeletonBoneIndices) * 4

			gl.BufferSubData(gl.ARRAY_BUFFER, offset, len(skeletonBoneWeights)*4*4, gl.Ptr(skeletonBoneWeights))
			gl.VertexAttribPointerWithOffset(15, 4, gl.FLOAT, false, 4*4, uintptr(offset))
			gl.EnableVertexAttribArray(15)
			offset += len(skeletonBoneWeights) * 4 * 4
		}

		// Setup instance model/normal matrix attributes
		gl.BindBuffer(gl.ARRAY_BUFFER, skeleton.imbo)
		gl.EnableVertexAttribArray(7)
		gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
		gl.VertexAttribDivisor(7, 1)

		gl.EnableVertexAttribArray(8)
		gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
		gl.VertexAttribDivisor(8, 1)

		gl.EnableVertexAttribArray(9)
		gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
		gl.VertexAttribDivisor(9, 1)

		gl.EnableVertexAttribArray(10)
		gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
		gl.VertexAttribDivisor(10, 1)

		gl.EnableVertexAttribArray(11)
		gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
		gl.VertexAttribDivisor(11, 1)

		gl.EnableVertexAttribArray(12)
		gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
		gl.VertexAttribDivisor(12, 1)

		gl.EnableVertexAttribArray(13)
		gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
		gl.VertexAttribDivisor(13, 1)
		skeleton.numVertices = int32(len(skeletonVertices))
		skeleton.numIndices[0] = int32(len(skeletonIndices))
		if _, contains := pv.skeletons[fileID]; contains {
			pv.skeletons[fileID].deleteObjects(pv.ml)
		}
		pv.skeletonPositions[fileID] = skeletonVertices
		pv.skeletons[fileID] = skeleton
	}

	gl.BindBuffer(gl.ARRAY_BUFFER, 0)
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, 0)
	gl.BindVertexArray(0)
}

func (pv *UnitPreviewState) LoadSpeedtree(fileID stingray.Hash, mainData, gpuData []byte, thinhashes map[stingray.ThinHash]string, entityInfo *entity.Entity) error {
	pv.lookupThinHash = func(hash stingray.ThinHash) string {
		if name, ok := thinhashes[hash]; ok {
			return name
		}
		return hash.String()
	}
	pv.ml.SetEntity(entityInfo)
	speedtreeID := stingray.NewFileID(fileID, SPEEDTREE)

	pv.loadSpeedtree(speedtreeID, mainData, gpuData)

	if pv.nodes == nil {
		pv.nodes = make(map[stingray.Hash]unitPreviewNode)
	}

	pv.nodes[fileID] = unitPreviewNode{
		name:     pv.lookupHash(fileID),
		shown:    true,
		matrix:   mgl32.Ident4(),
		children: []stingray.FileID{speedtreeID},
		parent:   stingray.Hash{},
	}

	pv.root = pv.nodes[fileID]
	pv.rootHash = speedtreeID

	if err := pv.finalizeObjectMaterials(); err != nil {
		return err
	}

	pv.maxViewDistance = pv.getMaxZoom(pv.root, pv.rootHash, len(pv.aabb[speedtreeID]) == 0)

	return nil
}

func (pv *UnitPreviewState) loadSpeedtree(speedtreeID stingray.FileID, mainData, gpuData []byte) error {
	info, err := speedtree.LoadSpeedTree(bytes.NewReader(mainData))
	if err != nil {
		return err
	}

	setModelPos := len(pv.objects) == 0

	if pv.objects == nil {
		pv.objects = make(map[stingray.FileID]map[string]unitPreviewObject)
		pv.objectOverrides = make(map[stingray.FileID]stingray.FileID)
		pv.boundingBoxes = make(map[stingray.FileID]map[string]unitPreviewObject)
		pv.objectsShown = make(map[stingray.FileID]map[string]bool)
		pv.objectsSelected = make(map[stingray.FileID]map[string]bool)
		pv.objectsShownDefault = make(map[stingray.FileID]map[string]bool)
		pv.aabb = make(map[stingray.FileID]map[string][2]mgl32.Vec3)
		pv.aabbMat = make(map[stingray.FileID]map[string]mgl32.Mat4, 0)
		pv.meshPositions = make(map[stingray.FileID]map[string][][3]float32)
		pv.meshNormals = make(map[stingray.FileID]map[string][][3]float32)
		pv.skeletonPositions = make(map[stingray.FileID][]mgl32.Vec3)
		pv.skeletons = make(map[stingray.FileID]unitPreviewObject)
		pv.fibonacciNormalLut = make([][4]float32, 0)
	}

	if len(pv.fibonacciNormalLut) == 0 {
		fileID := stingray.NewFileID(stingray.Sum("content/art_shared/textures/fibonacci_normal_lut"), stingray.Sum("texture"))
		texMain, _, _ := pv.getResource(fileID, stingray.DataMain)
		texGPU, _, _ := pv.getResource(fileID, stingray.DataGPU)

		dataR := io.MultiReader(bytes.NewReader(texMain), bytes.NewReader(texGPU))

		_, err := texture.DecodeInfo(dataR)
		if err != nil {
			fmt.Println(err)
		}
		ddsImg, err := dds.Decode(dataR, false)
		if err != nil {
			return err
		}
		if len(ddsImg.Images) == 0 || len(ddsImg.Images[0].MipMaps) == 0 {
			return fmt.Errorf("normal lookup has no image")
		}
		lut, err := normalLut(ddsImg.Bounds().Dx(), ddsImg.Bounds().Dy(), ddsImg.Images[0].MipMaps[0].Raw)
		if err != nil {
			return err
		}
		pv.fibonacciNormalLut = lut
	}

	name := "lod0"
	defaultShown := map[string]bool{name: true}

	var contains bool
	if _, contains = pv.objects[speedtreeID]; contains {
		for name := range pv.objects[speedtreeID] {
			pv.objects[speedtreeID][name].deleteObjects(pv.ml)
			pv.boundingBoxes[speedtreeID][name].deleteObjects(pv.ml)
		}
	}

	if !contains {
		pv.objectsShownDefault[speedtreeID] = defaultShown
		pv.objectsShown[speedtreeID] = maps.Clone(defaultShown)
		pv.objectsSelected[speedtreeID] = maps.Clone(defaultShown)
		pv.objectOverrides[speedtreeID] = speedtreeID
	} else {
		// If a user has hidden a mesh, don't unhide it when we update the asset overrides
		// but also make sure the correct mesh names are being used
		for name := range pv.objectsShown[speedtreeID] {
			if _, contains := defaultShown[name]; !contains {
				delete(pv.objectsShownDefault[speedtreeID], name)
				delete(pv.objectsShown[speedtreeID], name)
				delete(pv.objectsSelected[speedtreeID], name)
				continue
			}
		}
		for name := range defaultShown {
			if _, contains := pv.objectsShown[speedtreeID][name]; !contains {
				pv.objectsShownDefault[speedtreeID][name] = defaultShown[name]
				pv.objectsShown[speedtreeID][name] = defaultShown[name]
				pv.objectsSelected[speedtreeID][name] = defaultShown[name]
			}
		}
	}

	pv.aabb[speedtreeID] = make(map[string][2]mgl32.Vec3)
	pv.aabbMat[speedtreeID] = make(map[string]mgl32.Mat4)
	pv.aabb[speedtreeID][name] = [2]mgl32.Vec3{
		info.Extents[0],
		info.Extents[1],
	}
	pv.aabbMat[speedtreeID][name] = mgl32.Ident4()
	pv.objectsShown[speedtreeID] = maps.Clone(pv.objectsShownDefault[speedtreeID])
	pv.objectsSelected[speedtreeID] = maps.Clone(pv.objectsShownDefault[speedtreeID])
	pv.objects[speedtreeID] = make(map[string]unitPreviewObject)
	pv.boundingBoxes[speedtreeID] = make(map[string]unitPreviewObject)
	pv.meshPositions[speedtreeID] = make(map[string][][3]float32)
	pv.meshNormals[speedtreeID] = make(map[string][][3]float32)
	if len(info.IndexDefinitions) == 0 {
		return fmt.Errorf("speedtree has no index definitions")
	}
	lod0 := info.IndexDefinitions[0]
	meshes, err := speedtreeMeshes(info, lod0)
	if err != nil {
		return err
	}

	object := unitPreviewObject{}
	object.name = speedtreeID.Name
	object.matrix = mgl32.Ident4()
	object.skinMap = -1
	wireframe := preview_mats.NewSpeedtreeWireframeMaterial()
	err = wireframe.Generate()
	if err != nil {
		return err
	}
	object.wireframe = wireframe

	normalVis := preview_mats.NewSpeedtreeNormalVisMaterial()
	err = normalVis.Generate()
	if err != nil {
		return err
	}
	pv.ml.UpdateSpeedtreeNormalVisMaterial(normalVis)
	object.normalVis = normalVis

	// Create index buffers
	{
		object.genObjects(0)
		object.ibos = make([]uint32, len(meshes))
		gl.GenBuffers(int32(len(object.ibos)), &object.ibos[0])

		for idx := range object.materials {
			// release textures and delete shaders from old materials
			pv.ml.DeleteMaterial(object.materials[idx])
		}

		object.materials = make([]preview_mats.Material, 0, len(meshes))
		for group := range meshes {
			var treeMaterial speedtree.MaterialDefinition
			for _, matDef := range info.StingrayMaterials {
				if matDef.Index == uint64(meshes[group].Material) {
					treeMaterial = matDef
					break
				}
			}

			name := fmt.Sprintf("mat%v", treeMaterial.Index)
			materialID := stingray.NewFileID(treeMaterial.Path, MATERIAL)
			var override stingray.FileID
			if pv.getOverride != nil {
				override = pv.getOverride(materialID)
			} else {
				override = materialID
			}

			mat, err := loadMaterialInfo(pv.getResource, materialID)
			if err != nil {
				// gui logger warning
				fmt.Printf("failed to load speedtree material: %v", err)
				continue
			}
			material := pv.ml.LoadMaterial(materialID, name, true, mat, nil, speedtreeID)
			material.SetOverride(override)
			object.materials = append(object.materials, material)
		}
	}

	// Upload object data
	{
		gl.BindVertexArray(object.vao)

		vertexDef := info.VertexDefinitions[lod0.VertexDef]

		gl.BindBuffer(gl.ARRAY_BUFFER, object.vbo)
		gl.BufferData(gl.ARRAY_BUFFER, int(vertexDef.Count*vertexDef.Stride), gl.Ptr(&gpuData[vertexDef.Offset]), gl.STATIC_DRAW)

		offset := uintptr(0)
		for idx, attr := range info.VertexXML.Stream.Attribute {
			var gltype uint32
			var size uint32
			switch attr.Type {
			case "byte":
				gltype = gl.BYTE
				size = 1
			case "ubyte":
				gltype = gl.UNSIGNED_BYTE
				size = 1
			case "short":
				gltype = gl.SHORT
				size = 2
			case "ushort":
				gltype = gl.UNSIGNED_SHORT
				size = 2
			case "int":
				gltype = gl.INT
				size = 4
			case "uint":
				gltype = gl.UNSIGNED_INT
				size = 4
			case "half":
				gltype = gl.HALF_FLOAT
				size = 2
			case "float":
				gltype = gl.FLOAT
				size = 4
			case "double":
				gltype = gl.DOUBLE
				size = 8
			default:
				gltype = gl.FLOAT
				size = 4
			}

			if strings.HasPrefix(attr.Description, "position") {
				pv.meshPositions[speedtreeID] = make(map[string][][3]float32)
				positions := make([][3]float32, 0)
				for i := range vertexDef.Count {
					switch attr.Type {
					case "half":
						var pos []float16.Float16 = make([]float16.Float16, 3)
						binary.Decode(gpuData[offset+uintptr(i*vertexDef.Stride):], binary.LittleEndian, pos)
						positions = append(positions, mgl32.Vec3{pos[0].Float32(), pos[1].Float32(), pos[2].Float32()})
					case "float":
						var pos []float32 = make([]float32, 3)
						binary.Decode(gpuData[offset+uintptr(i*vertexDef.Stride):], binary.LittleEndian, pos)
						positions = append(positions, mgl32.Vec3{pos[0], pos[1], pos[2]})
					}
				}
				pv.meshPositions[speedtreeID][name] = positions

			}
			if strings.HasPrefix(attr.Description, "normal") {
				pv.meshNormals[speedtreeID] = make(map[string][][3]float32)
				normals := make([][3]float32, 0)
				for i := range vertexDef.Count {
					switch attr.Type {
					case "ubyte":
						packedCoords := gpuData[offset+uintptr(i*vertexDef.Stride)]
						x := packedCoords & 0xf
						y := packedCoords >> 4
						normals = append(normals, [3]float32(pv.fibonacciNormalLut[x+y*16][:3]))
					}
				}
				pv.meshNormals[speedtreeID][name] = normals
			}
			//fmt.Println(pv.meshPositions[speedtreeID][name])

			normalize := false
			if attr.Normalize != nil {
				normalize = *attr.Normalize
			}
			switch gltype {
			case gl.BYTE, gl.UNSIGNED_BYTE, gl.SHORT, gl.UNSIGNED_SHORT, gl.INT, gl.UNSIGNED_INT:
				if !normalize {
					gl.VertexAttribIPointerWithOffset(uint32(idx), int32(attr.Count), gltype, int32(vertexDef.Stride), offset)
				} else {
					gl.VertexAttribPointerWithOffset(uint32(idx), int32(attr.Count), gltype, normalize, int32(vertexDef.Stride), offset)
				}
			default:
				gl.VertexAttribPointerWithOffset(uint32(idx), int32(attr.Count), gltype, normalize, int32(vertexDef.Stride), offset)
			}
			gl.EnableVertexAttribArray(uint32(idx))
			offset += uintptr(size * uint32(attr.Count))
		}
		object.numVertices = int32(vertexDef.Count)

		// Setup instance model/normal matrix attributes
		gl.BindBuffer(gl.ARRAY_BUFFER, object.imbo)
		gl.EnableVertexAttribArray(7)
		gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
		gl.VertexAttribDivisor(7, 1)

		gl.EnableVertexAttribArray(8)
		gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
		gl.VertexAttribDivisor(8, 1)

		gl.EnableVertexAttribArray(9)
		gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
		gl.VertexAttribDivisor(9, 1)

		gl.EnableVertexAttribArray(10)
		gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
		gl.VertexAttribDivisor(10, 1)

		gl.EnableVertexAttribArray(11)
		gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
		gl.VertexAttribDivisor(11, 1)

		gl.EnableVertexAttribArray(12)
		gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
		gl.VertexAttribDivisor(12, 1)

		gl.EnableVertexAttribArray(13)
		gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
		gl.VertexAttribDivisor(13, 1)

		object.numIndices = make([]int32, len(meshes))
		object.indexType = make([]uint32, len(meshes))
		for group, meshDef := range meshes {
			gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, object.ibos[group])
			gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, int(meshDef.IndexCount*lod0.Stride), gl.Ptr(&gpuData[lod0.Offset+meshDef.IndexOffset*lod0.Stride]), gl.STATIC_DRAW)
			object.numIndices[group] = int32(meshDef.IndexCount)

			switch lod0.Stride {
			case 2:
				object.indexType[group] = gl.UNSIGNED_SHORT
			case 4:
				object.indexType[group] = gl.UNSIGNED_INT
			}
			gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, 0)
		}

		gl.BindBuffer(gl.ARRAY_BUFFER, 0)
		gl.BindVertexArray(0)
	}

	// Upload bounding box data
	{
		boundingBox := unitPreviewObject{}
		boundingBox.genObjects(1)
		gl.BindVertexArray(boundingBox.vao)

		verts := pv.getAABBVertices(speedtreeID, name)
		gl.BindBuffer(gl.ARRAY_BUFFER, boundingBox.vbo)
		defer gl.BindBuffer(gl.ARRAY_BUFFER, 0)
		gl.BufferData(gl.ARRAY_BUFFER, len(verts)*3*4, gl.Ptr(verts[:]), gl.STATIC_DRAW)

		boundingBox.numIndices[0] = int32(len(aabbIndices))
		boundingBox.numVertices = int32(len(verts))
		gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, boundingBox.ibos[0])
		defer gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, 0)
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, int(boundingBox.numIndices[0]*4), gl.Ptr(aabbIndices[:]), gl.STATIC_DRAW)

		gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 3*4, nil)
		gl.EnableVertexAttribArray(0)

		// Setup instance model/normal matrix attributes
		gl.BindBuffer(gl.ARRAY_BUFFER, boundingBox.imbo)
		gl.EnableVertexAttribArray(7)
		gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
		gl.VertexAttribDivisor(7, 1)

		gl.EnableVertexAttribArray(8)
		gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
		gl.VertexAttribDivisor(8, 1)

		gl.EnableVertexAttribArray(9)
		gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
		gl.VertexAttribDivisor(9, 1)

		gl.EnableVertexAttribArray(10)
		gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
		gl.VertexAttribDivisor(10, 1)

		gl.EnableVertexAttribArray(11)
		gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
		gl.VertexAttribDivisor(11, 1)

		gl.EnableVertexAttribArray(12)
		gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
		gl.VertexAttribDivisor(12, 1)

		gl.EnableVertexAttribArray(13)
		gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
		gl.VertexAttribDivisor(13, 1)

		pv.boundingBoxes[speedtreeID][name] = boundingBox
	}

	// Create dummy skeleton since speedtrees don't seem to have one
	{
		skeletonVertices := []mgl32.Vec3{{0.0, 0.0, 0.0}, {0.0, 1.0, 0.0}}
		skeletonIndices := []uint32{0, 1}
		skeleton := unitPreviewObject{}
		skeleton.genObjects(1)
		gl.BindVertexArray(skeleton.vao)
		gl.BindBuffer(gl.ARRAY_BUFFER, skeleton.vbo)
		gl.BufferData(gl.ARRAY_BUFFER, len(skeletonVertices)*3*4, gl.Ptr(skeletonVertices), gl.STATIC_DRAW)

		gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, skeleton.ibos[0])
		gl.BufferData(gl.ELEMENT_ARRAY_BUFFER, len(skeletonIndices)*4, gl.Ptr(skeletonIndices), gl.STATIC_DRAW)

		gl.VertexAttribPointer(0, 3, gl.FLOAT, false, 3*4, nil)
		gl.EnableVertexAttribArray(0)

		// Setup instance model/normal matrix attributes
		gl.BindBuffer(gl.ARRAY_BUFFER, skeleton.imbo)
		gl.EnableVertexAttribArray(7)
		gl.VertexAttribPointerWithOffset(7, 4, gl.FLOAT, false, 7*16, uintptr(0*16))
		gl.VertexAttribDivisor(7, 1)

		gl.EnableVertexAttribArray(8)
		gl.VertexAttribPointerWithOffset(8, 4, gl.FLOAT, false, 7*16, uintptr(1*16))
		gl.VertexAttribDivisor(8, 1)

		gl.EnableVertexAttribArray(9)
		gl.VertexAttribPointerWithOffset(9, 4, gl.FLOAT, false, 7*16, uintptr(2*16))
		gl.VertexAttribDivisor(9, 1)

		gl.EnableVertexAttribArray(10)
		gl.VertexAttribPointerWithOffset(10, 4, gl.FLOAT, false, 7*16, uintptr(3*16))
		gl.VertexAttribDivisor(10, 1)

		gl.EnableVertexAttribArray(11)
		gl.VertexAttribPointerWithOffset(11, 3, gl.FLOAT, false, 7*16, uintptr(4*16))
		gl.VertexAttribDivisor(11, 1)

		gl.EnableVertexAttribArray(12)
		gl.VertexAttribPointerWithOffset(12, 3, gl.FLOAT, false, 7*16, uintptr(5*16))
		gl.VertexAttribDivisor(12, 1)

		gl.EnableVertexAttribArray(13)
		gl.VertexAttribPointerWithOffset(13, 3, gl.FLOAT, false, 7*16, uintptr(6*16))
		gl.VertexAttribDivisor(13, 1)
		skeleton.numVertices = int32(len(skeletonVertices))
		skeleton.numIndices[0] = int32(len(skeletonIndices))
		if _, contains = pv.skeletons[speedtreeID]; contains {
			pv.skeletons[speedtreeID].deleteObjects(pv.ml)
		}
		pv.skeletonPositions[speedtreeID] = skeletonVertices
		pv.skeletons[speedtreeID] = skeleton
	}

	pv.objects[speedtreeID][name] = object

	if setModelPos {
		pv.modelPos = mgl32.Vec4{0.0, 0.0, 0.0, 1.0}
	}

	return nil
}

func (pv *UnitPreviewState) computeMVP(aspectRatio float32, animate bool) (
	modelPos mgl32.Vec4,
	viewPosition mgl32.Vec3,
	view mgl32.Mat4,
	projection mgl32.Mat4,
) {
	var viewDistance float32
	var viewRotation mgl32.Vec2

	if animate && pv.animTime >= 0 && pv.animTime <= 1 {
		// Animate -> lerp original to current by animTime
		viewDistance = pv.animOrigViewDistance*(1-pv.animTime) + pv.viewDistance*pv.animTime
		viewRotation = pv.animOrigViewRotation.Mul(1 - pv.animTime).Add(pv.viewRotation.Mul(pv.animTime))
		modelPos = pv.animOrigModelPos.Mul(1 - pv.animTime).Add(pv.modelPos.Mul(pv.animTime))
	} else {
		viewDistance = pv.viewDistance
		viewRotation = pv.viewRotation
		modelPos = pv.modelPos
	}

	{
		mat := mgl32.Ident3()
		mat = mat.Mul3(mgl32.Rotate3DY(viewRotation[0]))
		mat = mat.Mul3(mgl32.Rotate3DX(viewRotation[1]))
		viewPosition = mat.Mul3x1(mgl32.Vec3{0, 0, viewDistance})
	}
	view = mgl32.LookAt(
		viewPosition[0], viewPosition[1], viewPosition[2],
		0, 0, 0,
		0, 1, 0,
	)
	projection = mgl32.Perspective(
		pv.vfov,
		aspectRatio,
		max(0.001, 0.001*viewDistance),
		32768,
	)
	return
}

var aabbIndices = [12 * 3]uint32{
	1, 2, 0,
	1, 3, 2,
	0, 6, 4,
	0, 2, 6,
	4, 7, 5,
	4, 6, 7,
	5, 3, 1,
	5, 7, 3,
	2, 3, 7,
	2, 7, 6,
	0, 4, 5,
	0, 5, 1,
}

func (pv *UnitPreviewState) getAABBVertices(fileId stingray.FileID, name string) [8]mgl32.Vec3 {
	return [8]mgl32.Vec3{
		{pv.aabb[fileId][name][0][0], pv.aabb[fileId][name][0][1], pv.aabb[fileId][name][0][2]},
		{pv.aabb[fileId][name][0][0], pv.aabb[fileId][name][0][1], pv.aabb[fileId][name][1][2]},
		{pv.aabb[fileId][name][0][0], pv.aabb[fileId][name][1][1], pv.aabb[fileId][name][0][2]},
		{pv.aabb[fileId][name][0][0], pv.aabb[fileId][name][1][1], pv.aabb[fileId][name][1][2]},
		{pv.aabb[fileId][name][1][0], pv.aabb[fileId][name][0][1], pv.aabb[fileId][name][0][2]},
		{pv.aabb[fileId][name][1][0], pv.aabb[fileId][name][0][1], pv.aabb[fileId][name][1][2]},
		{pv.aabb[fileId][name][1][0], pv.aabb[fileId][name][1][1], pv.aabb[fileId][name][0][2]},
		{pv.aabb[fileId][name][1][0], pv.aabb[fileId][name][1][1], pv.aabb[fileId][name][1][2]},
	}
}

func sum(s []int32) (result int32) {
	result = 0
	for _, val := range s {
		result += val
	}
	return
}

func (pv *UnitPreviewState) initDrawList(hash stingray.FileID, name string) {
	if pv.objectDrawList == nil {
		pv.objectDrawList = make(map[stingray.FileID]map[string][]float32)
	}
	if _, contains := pv.objectDrawList[hash]; !contains {
		pv.objectDrawList[hash] = make(map[string][]float32)
	}
	if _, contains := pv.objectDrawList[hash][name]; !contains {
		pv.objectDrawList[hash][name] = make([]float32, 0)
	}
}

func (pv *UnitPreviewState) drawLists(_ Vec2, model, view, projection mgl32.Mat4, viewPosition mgl32.Vec3) {
	gl.Enable(gl.DEPTH_TEST)
	sortedFileIds := slices.SortedFunc(maps.Keys(pv.objects), func(a, b stingray.FileID) int {
		return stingray.Hash.Cmp(a.Name, b.Name)
	})
	for _, fileId := range sortedFileIds {
		sortedMeshes := slices.Sorted(maps.Keys(pv.objects[fileId]))
		for _, mesh := range sortedMeshes {
			pv.updateBones(fileId, pv.objects[fileId][mesh].matrix, pv.objects[fileId][mesh].skinMap)
			list := pv.objectDrawList[fileId][mesh]
			instanceCount := int32(len(list)) / (7 * 4)
			object := pv.objects[fileId][mesh]

			gl.BindVertexArray(object.vao)
			object.uploadInstances(list, instanceCount)
			pv.objects[fileId][mesh] = object
			if object.numInstances == 0 {
				continue
			}

			if pv.showWireframe {
				if !object.wireframe.Use() {
					continue
				}
				if err := setMaterialUniforms(object.wireframe, model, view, projection, viewPosition); err != nil {
					panic(err)
				}
				if err := object.wireframe.SetUniform("color", 1, pv.wireframeColor); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
					panic(err)
				}
			}
			for group, ibo := range object.ibos {
				if !pv.showWireframe && object.isSeeThroughGroup(group) {
					continue // fork: drawn blended by drawSeeThrough
				}
				if !pv.showWireframe {
					if group >= len(object.materials) {
						continue
					}
					if !object.materials[group].Use() {
						continue
					}
					if err := setMaterialUniforms(object.materials[group], model, view, projection, viewPosition); err != nil {
						panic(err)
					}
				}
				gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, ibo)
				gl.DrawElementsInstanced(gl.TRIANGLES, object.numIndices[group], object.indexType[group], nil, instanceCount)
			}
		}
	}
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.BindTexture(gl.TEXTURE_2D_ARRAY, 0)
	gl.BindTexture(gl.TEXTURE_BUFFER, 0)
	gl.BindVertexArray(0)
	gl.UseProgram(0)
	gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

func (pv *UnitPreviewState) drawListsNormalVis(_ Vec2, model, view, projection mgl32.Mat4) {
	gl.Enable(gl.DEPTH_TEST)
	sortedFileIds := slices.SortedFunc(maps.Keys(pv.objects), func(a, b stingray.FileID) int {
		return stingray.Hash.Cmp(a.Name, b.Name)
	})
	for _, fileId := range sortedFileIds {
		sortedMeshes := slices.Sorted(maps.Keys(pv.objects[fileId]))
		for _, mesh := range sortedMeshes {
			list := pv.objectDrawList[fileId][mesh]
			instanceCount := int32(len(list)) / (7 * 4)
			object := pv.objects[fileId][mesh]

			gl.BindVertexArray(object.vao)
			object.uploadInstances(list, instanceCount)
			pv.objects[fileId][mesh] = object
			if object.numInstances == 0 {
				continue
			}

			if !object.normalVis.Use() {
				continue
			}
			if err := object.normalVis.SetUniform("model", 1, model); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
				// these should work, programmer error if they don't
				panic(err)
			}
			if err := object.normalVis.SetUniform("view", 1, view); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
				panic(err)
			}
			if err := object.normalVis.SetUniform("projection", 1, projection); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
				panic(err)
			}
			normalLength := pv.viewDistance * 0.02
			if err := object.normalVis.SetUniform("len", 1, &normalLength); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
				panic(err)
			}
			if err := object.normalVis.SetUniform("showTangentBitangent", 1, &pv.visualizeTangentBitangent); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
				panic(err)
			}
			for group, ibo := range object.ibos {
				gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, ibo)
				gl.DrawElementsInstanced(gl.POINTS, object.numIndices[group], object.indexType[group], nil, instanceCount)
			}
		}
	}
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	gl.BindTexture(gl.TEXTURE_2D_ARRAY, 0)
	gl.BindTexture(gl.TEXTURE_BUFFER, 0)
	gl.BindVertexArray(0)
	gl.UseProgram(0)
	gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

func (pv *UnitPreviewState) drawListsBoundingBoxes(_ Vec2, model, view, projection mgl32.Mat4) {
	if !pv.boundingBoxMaterial.Use() {
		return
	}
	gl.Disable(gl.DEPTH_TEST)
	if err := pv.boundingBoxMaterial.SetUniform("color", 1, pv.aabbColor); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		// these should work, programmer error if they don't
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("model", 1, model); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("view", 1, view); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("projection", 1, projection); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	sortedFileIds := slices.SortedFunc(maps.Keys(pv.objects), func(a, b stingray.FileID) int {
		return stingray.Hash.Cmp(a.Name, b.Name)
	})
	for _, fileId := range sortedFileIds {
		sortedMeshes := slices.Sorted(maps.Keys(pv.objects[fileId]))
		for _, mesh := range sortedMeshes {
			list := pv.objectDrawList[fileId][mesh]
			instanceCount := int32(len(list)) / (7 * 4)
			object := pv.boundingBoxes[fileId][mesh]

			gl.BindVertexArray(object.vao)
			object.uploadInstances(list, instanceCount)
			pv.boundingBoxes[fileId][mesh] = object
			if object.numInstances == 0 {
				continue
			}

			gl.BindVertexArray(object.vao)
			gl.DrawElementsInstanced(gl.TRIANGLES, object.numIndices[0], gl.UNSIGNED_INT, nil, object.numInstances)
		}
	}
	gl.BindVertexArray(0)
	gl.UseProgram(0)
	gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

const filediverSkeleton = "filediver_skeleton"

func (pv *UnitPreviewState) drawListsSkeletons(_ Vec2, model, view, projection mgl32.Mat4) {
	if !pv.boundingBoxMaterial.Use() {
		return
	}
	gl.Disable(gl.DEPTH_TEST)
	if err := pv.boundingBoxMaterial.SetUniform("color", 1, pv.skeletonColor); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		// these should work, programmer error if they don't
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("model", 1, model); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("view", 1, view); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	if err := pv.boundingBoxMaterial.SetUniform("projection", 1, projection); err != nil && err != preview_mats.UNIFORM_NOT_FOUND {
		panic(err)
	}
	sortedFileIds := slices.SortedFunc(maps.Keys(pv.objects), func(a, b stingray.FileID) int {
		return stingray.Hash.Cmp(a.Name, b.Name)
	})
	for _, fileId := range sortedFileIds {
		list := pv.objectDrawList[fileId][filediverSkeleton]
		instanceCount := int32(len(list)) / (7 * 4)
		object := pv.skeletons[fileId]

		gl.BindVertexArray(object.vao)
		object.uploadInstances(list, instanceCount)
		pv.skeletons[fileId] = object
		if object.numInstances == 0 {
			continue
		}

		gl.BindVertexArray(object.vao)
		gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, object.ibos[0])
		gl.DrawElementsInstanced(gl.LINES, object.numIndices[0], gl.UNSIGNED_INT, nil, object.numInstances)
	}
	gl.BindVertexArray(0)
	gl.UseProgram(0)
	gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

func (pv *UnitPreviewState) drawObject(hash stingray.FileID, matrix, sceneModel mgl32.Mat4) {
	for name := range pv.objects[hash] {
		if shown, contains := pv.objectsShown[hash][name]; contains && !shown {
			continue
		}
		pv.initDrawList(hash, name)
		model := matrix.Mul4(pv.objects[hash][name].matrix)
		normal := sceneModel.Mul4(model).Inv().Transpose()
		pv.objectDrawList[hash][name] = append(pv.objectDrawList[hash][name], model[:]...)
		pv.objectDrawList[hash][name] = append(pv.objectDrawList[hash][name], normal[:12]...)
	}
}

func (pv *UnitPreviewState) drawBoundingBox(hash stingray.FileID, matrix, _ mgl32.Mat4) {
	for name := range pv.boundingBoxes[hash] {
		if shown, contains := pv.objectsShown[hash][name]; contains && !shown {
			continue
		}
		pv.initDrawList(hash, name)
		model := matrix.Mul4(pv.aabbMat[hash][name])
		pv.objectDrawList[hash][name] = append(pv.objectDrawList[hash][name], model[:]...)
		pv.objectDrawList[hash][name] = append(pv.objectDrawList[hash][name], make([]float32, 12)...)
	}
}

func (pv *UnitPreviewState) drawSkeleton(hash stingray.FileID, matrix, _ mgl32.Mat4) {
	pv.initDrawList(hash, filediverSkeleton)
	pv.objectDrawList[hash][filediverSkeleton] = append(pv.objectDrawList[hash][filediverSkeleton], matrix[:]...)
	pv.objectDrawList[hash][filediverSkeleton] = append(pv.objectDrawList[hash][filediverSkeleton], make([]float32, 12)...)
}

func (pv *UnitPreviewState) getDrawNodeRecursiveFunc(drawCallback func(stingray.FileID, mgl32.Mat4, mgl32.Mat4), sceneModel mgl32.Mat4) (drawNode func(unitPreviewNode, stingray.FileID)) {
	drawNode = func(curr unitPreviewNode, nodeId stingray.FileID) {
		if !curr.shown {
			return
		}
		for _, childHash := range curr.children {
			if child, contains := pv.nodes[childHash.Name]; contains && nodeId != childHash {
				child.matrix = curr.matrix.Mul4(child.matrix)
				drawNode(child, childHash)
			} else {
				// add to the draw list
				drawCallback(childHash, curr.matrix, sceneModel)
			}
		}
	}
	return
}

// renderScene draws the loaded scene into the currently bound framebuffer.
// Shared by the interactive preview and the model grid thumbnails.
func (pv *UnitPreviewState) renderScene(size Vec2) {
	pv.applyViewportLook() // fork: clears with the preset background

	modelPos, viewPosition, view, projection := pv.computeMVP(size.X/size.Y, true)
	pv.ml.SetStudioLightView(view) // fork: studio light rig follows the camera
	translation := mgl32.Translate3D(modelPos.Vec3().Elem())
	sceneModel := pv.model.Mul4(translation)
	if pv.skyAllowed && viewportSkyIdx > 0 {
		pv.sky.Draw(pv.ml, preview_mats.SkyChoices[viewportSkyIdx], view, pv.vfov, size.X/size.Y)
	}

	drawNode := pv.getDrawNodeRecursiveFunc(pv.drawObject, sceneModel)
	drawNodeBoundingBox := pv.getDrawNodeRecursiveFunc(pv.drawBoundingBox, mgl32.Mat4{})
	drawNodeSkeletons := pv.getDrawNodeRecursiveFunc(pv.drawSkeleton, mgl32.Mat4{})
	pv.syncSeeThrough() // fork: see-through glass
	drawNode(pv.root, pv.rootHash)
	pv.drawLists(size, sceneModel, view, projection, viewPosition)
	if !pv.showWireframe {
		pv.drawSeeThrough(sceneModel, view, projection, viewPosition)
	}
	if pv.visualizeNormals {
		pv.drawListsNormalVis(size, sceneModel, view, projection)
	}
	pv.objectDrawList = nil
	if pv.showAABB {
		drawNodeBoundingBox(pv.root, pv.rootHash)
		pv.drawListsBoundingBoxes(size, sceneModel, view, projection)
		pv.objectDrawList = nil
	}
	if pv.showSkeleton {
		drawNodeSkeletons(pv.root, pv.rootHash)
		pv.drawListsSkeletons(size, sceneModel, view, projection)
		pv.objectDrawList = nil
	}

	gl.BindVertexArray(0)
	gl.UseProgram(0)

	if pv.doAutoZoomNextFrame {
		pv.viewDistance = pv.maxViewDistance

		_, viewPosition, view, projection := pv.computeMVP(size.X/size.Y, false)

		fitVertexCamDistDelta := func(vertex mgl32.Vec3) float32 {
			v := vertex.Vec4(1.0)
			v = pv.model.Mul4x1(v)

			// NOTE(xypwn): I think the projections are still off, but
			// this whole code seems to at least do what I wanted it
			// to now.
			projV := projection.Mul4x1(view.Mul4x1(v))
			projV = projV.Mul(1 / projV.W())

			// Component with maximum distance from screen center
			maxDist := max(mgl32.Abs(projV.X()), mgl32.Abs(projV.Y()))

			// Calculate orthogonal distance from camera to selected vertex
			var od float32
			{
				viewDir := mgl32.Vec3{}.Sub(viewPosition).Normalize()
				vert := v
				vert = vert.Mul(1 / vert.W())
				camToVert := vert.Vec3().Sub(viewPosition)
				od = viewDir.Dot(camToVert)
			}

			// Fit model to screen
			return od * (maxDist - 1)
		}

		maxCamDistDelta := float32(-math.MaxFloat32)
		for nodeName, node := range pv.nodes {
			hash, contains := pv.getNodeUnitFileID(nodeName)
			if !contains {
				continue
			}
			for name := range pv.objects[hash] {
				positions := pv.getAABBVertices(hash, name)
				for _, vert := range positions {
					maxCamDistDelta = max(maxCamDistDelta,
						fitVertexCamDistDelta(node.matrix.Mul4(pv.aabbMat[hash][name]).Mul4x1(vert.Vec4(1.0)).Vec3()))
				}
			}
		}
		pv.viewDistance += maxCamDistDelta
		pv.viewDistance *= 1.02

		pv.doAutoZoomNextFrame = false

		pv.animTime = 0
	}
}

// reapplyArmorMaterials reloads every shown material with the LUT override that the current
// archive selection / armor context gives.
func (pv *UnitPreviewState) reapplyArmorMaterials() {
	for hash := range pv.objects {
		for name := range pv.objects[hash] {
			armorInfo := pv.getArmorInfo(pv.objects[hash][name].name)
			for group := range pv.objects[hash][name].materials {
				material := pv.objects[hash][name].materials[group]
				mat, _ := loadMaterialInfo(pv.getResource, material.ID())
				overrideLUTMaterial(mat, armorInfo, pv.selectedCamo)
				material = pv.ml.LoadMaterial(material.ID(), material.Name(), material.Shown(), mat, material, hash)
				pv.objects[hash][name].materials[group] = material
			}
		}
	}
	pv.finalizeObjectMaterials()
}

func cmpHashStringsGenerator(lookupHash func(stingray.Hash) string, nodes map[stingray.Hash]unitPreviewNode) func(a, b stingray.FileID) int {
	return func(a, b stingray.FileID) int {
		aString := lookupHash(a.Name)
		bString := lookupHash(b.Name)
		if nodes != nil {
			aString = nodes[a.Name].name
			bString = nodes[b.Name].name
		}
		return strings.Compare(aString, bString)
	}
}

// dropStretchedTriangles removes triangles with an edge longer than maxEdge (in world units). Cloth
// parts (coats, tabards) are stored unposed and draw as huge shards across the picture otherwise.
func dropStretchedTriangles(indices []uint32, positions [][3]float32, matrix mgl32.Mat4, maxEdge float32) []uint32 {
	scale := max(matrix.Col(0).Vec3().Len(), matrix.Col(1).Vec3().Len(), matrix.Col(2).Vec3().Len())
	if scale == 0 || len(indices) < 3 {
		return indices
	}
	limit := (maxEdge / scale) * (maxEdge / scale)
	out := make([]uint32, 0, len(indices))
	n := uint32(len(positions))
	for i := 0; i+2 < len(indices); i += 3 {
		a, b, c := indices[i], indices[i+1], indices[i+2]
		if a >= n || b >= n || c >= n {
			continue
		}
		pa, pb, pc := mgl32.Vec3(positions[a]), mgl32.Vec3(positions[b]), mgl32.Vec3(positions[c])
		if pa.Sub(pb).LenSqr() > limit || pb.Sub(pc).LenSqr() > limit || pc.Sub(pa).LenSqr() > limit {
			continue
		}
		out = append(out, a, b, c)
	}
	return out
}

var currentAnimation = stingray.Hash{}

// updateBones: tiles draw units in their bind pose until the skin bind is ported (8b slice D).
func (pv *UnitPreviewState) updateBones(fileID stingray.FileID, matrix mgl32.Mat4, skinMap int) {
	boneMatrices, err := pv.ml.GetGlobalBlock("BoneMatricesBlock")
	if err != nil {
		return
	}
	animate := uint32(0)
	boneMatrices.Set("animate", &animate)
}

// visibilityMaskOf reads the same embedded component the export uses.
func (pv *UnitPreviewState) visibilityMaskOf(unitHash stingray.Hash) (datalib.VisibilityMaskComponent, error) {
	masks, err := datalib.ParseVisibilityMasks()
	return geometry.VisibilityMask(masks, unitHash, unitHash), err
}
