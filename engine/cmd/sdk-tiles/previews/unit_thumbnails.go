// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence he chose
// for this reuse; see FORK.md.

package previews

// Model grid: renders small thumbnails of unit files so many models can be
// browsed at once. Each thumbnail is rendered once, off-screen, with the same
// renderer as the interactive unit preview, then kept as a texture.

import (
	"errors"
	"fmt"
	"github.com/xypwn/filediver/catalogue/probe"
	"image"
	"math"
	"runtime/debug"
	"slices"
	"time"

	"github.com/go-gl/gl/v4.3-core/gl"
	"github.com/go-gl/mathgl/mgl32"
	"github.com/xypwn/filediver/app/appconfig"
	"github.com/xypwn/filediver/cmd/sdk-tiles/previews/common"
	"github.com/xypwn/filediver/stingray"
)

type unitThumb struct {
	tex       uint32
	err       error
	wireframe bool   // materials drew nothing; the tile is a wireframe
	noView    string // fork: why there is no picture (a NoView* reason), once worked out (no_view.go)
	notUnit   bool   // made by TileImage / TileLoad (a kit or an assembly), not one unit
}

type UnitThumbnails struct {
	pv          *UnitPreviewState
	getResource common.GetResourceFunc
	lookupHash  func(stingray.Hash) string

	renderSize int32

	// LastLoad is how long the last render spent loading the unit, before it drew.
	LastLoad time.Duration
	// LastExpected and LastDrawn are the mesh labels the import shows and the ones the last render drew, sorted.
	LastExpected, LastDrawn []string
	// LastTriangles counts the triangles of the groups the last render drew (groups on a hidden material excluded).
	LastTriangles uint64
	fbo, rbo      uint32
	depthBuf      []float32 // depth read back to spot an empty picture

	cache map[stingray.Hash]*unitThumb
	order []stingray.Hash // render order, oldest first; used for eviction

	// Visible but not yet rendered, collected while drawing the grid.
	pending []stingray.Hash

	TileSize   float32 // on-screen tile size in pixels (before GUI scale)
	MaxCached  int     // max number of thumbnails kept in GPU memory
	PerFrame   int     // max thumbnails rendered per frame
	ShowLabels bool
	Yaw, Pitch float32 // camera angle in radians

	// Caption, if set, gives a unit's label and an extra tooltip line
	// ("" for both: the label is the last part of the unit's path).
	Caption func(stingray.Hash) (label, tooltip string)

	// BeforeRender, if set, is called just before a unit's thumbnail is
	// rendered (e.g. to pick the build its files are read from).
	BeforeRender func(stingray.Hash)

	// LabelColor, if set, gives a unit's label colour (ok false: default).

	// CanRender, if set, says whether a unit can be rendered now (e.g. its
	// build is open). Units it refuses stay "..." tiles and are tried again
	// in a later frame.
	CanRender func(stingray.Hash) bool

	// Prefetch lists units to render even while they are scrolled out of
	// view, after the visible ones (e.g. every unit of a build while that
	// build is open). Rendered ones are dropped from it.
	Prefetch []stingray.Hash

	// fork: tiles that are not single units (grid tabs, tile_sources.go).
	// TileImage, if set, makes a tile's picture (e.g. an armour kit); TileLoad,
	// if set and it returns a loader, puts the tile's scene together (e.g. a
	// vehicle with its mounted parts). Otherwise the tile is the unit id.
	TileImage func(id stingray.Hash) (*image.NRGBA, error)
	TileLoad  func(id stingray.Hash) func(pv *UnitPreviewState) error
	// TooltipTitle, if set, replaces the "path\nhash=" first lines of a tile's tooltip.
	TooltipTitle func(id stingray.Hash) string

	// fork: scroll-to and keyboard moves (grid_follow in the GUI).
	scrollTo    stingray.Hash
	scrollToSet bool
	flashID     stingray.Hash
	flashUntil  float64
}

func NewUnitThumbnails(
	getResource common.GetResourceFunc,
	getOverride func(stingray.FileID) stingray.FileID,
	armorParams common.ExtractorArmorParameters,
	lookupHash func(stingray.Hash) string,
	lookupThinHash func(stingray.ThinHash) string,
	cfg *appconfig.Config,
) (*UnitThumbnails, error) {
	pv, err := NewUnitPreview(getResource, getOverride, armorParams, lookupHash, lookupThinHash, cfg)
	if err != nil {
		return nil, err
	}
	t := &UnitThumbnails{
		pv:          pv,
		getResource: getResource,
		lookupHash:  lookupHash,
		renderSize:  192,
		cache:       make(map[stingray.Hash]*unitThumb),
		TileSize:    140,
		MaxCached:   2000,
		PerFrame:    1,
		ShowLabels:  true,
		Yaw:         0.7,
		Pitch:       -0.35,
	}
	if HarnessRenderSize > 0 { // fork: gridharness -size
		t.renderSize = HarnessRenderSize
	}
	gl.GenFramebuffers(1, &t.fbo)
	gl.GenRenderbuffers(1, &t.rbo)
	gl.BindRenderbuffer(gl.RENDERBUFFER, t.rbo)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH24_STENCIL8, t.renderSize, t.renderSize)
	gl.BindRenderbuffer(gl.RENDERBUFFER, 0)
	return t, nil
}

// SetSize changes the size of the tiles drawn from now on.
// SetLookArchive names the archive whose armour look the next render uses (the zero hash: none).
func (t *UnitThumbnails) SetLookArchive(archive stingray.Hash) {
	t.pv.armorContextArchives = nil
	if archive.Value != 0 {
		t.pv.armorContextArchives = []stingray.Hash{archive}
	}
}

func (t *UnitThumbnails) SetSize(n int32) {
	if n == t.renderSize {
		return
	}
	t.renderSize = n
	t.depthBuf = nil
	gl.BindRenderbuffer(gl.RENDERBUFFER, t.rbo)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.DEPTH24_STENCIL8, n, n)
	gl.BindRenderbuffer(gl.RENDERBUFFER, 0)
}

// ReleaseTextureData drops the decoded texture data the material loader keeps after upload, and the GL textures no
// material uses (the loader keeps those for a minute). The helper calls it between units: without it the textures of
// every unit drawn in the last minute stay in memory.
func (t *UnitThumbnails) ReleaseTextureData() {
	t.pv.ml.Wait()
	t.pv.ml.ClearTextureData()
	t.pv.ml.SweepNow()
}

func (t *UnitThumbnails) Delete() {
	t.ClearCache()
	gl.DeleteFramebuffers(1, &t.fbo)
	gl.DeleteRenderbuffers(1, &t.rbo)
	t.pv.Delete()
}

// ClearCache drops all rendered thumbnails, e.g. after changing the camera angle.
func (t *UnitThumbnails) ClearCache() {
	for _, th := range t.cache {
		if th.tex != 0 {
			gl.DeleteTextures(1, &th.tex)
		}
	}
	clear(t.cache)
	t.order = nil
}

func (t *UnitThumbnails) NumCached() int { return len(t.cache) }

// State reports whether a unit's thumbnail was rendered, and if so whether
// it failed (a "no preview" tile).
func (t *UnitThumbnails) State(id stingray.Hash) (rendered, failed bool) {
	th, ok := t.cache[id]
	return ok, ok && th.err != nil
}

func (t *UnitThumbnails) evict() {
	for len(t.order) > t.MaxCached {
		id := t.order[0]
		t.order = t.order[1:]
		if th, ok := t.cache[id]; ok {
			if th.tex != 0 {
				gl.DeleteTextures(1, &th.tex)
			}
			delete(t.cache, id)
		}
	}
}

// render renders one unit into a new texture. GL state that the GUI relies on
// (framebuffer binding, viewport) is restored even if loading panics.
func (t *UnitThumbnails) render(id stingray.Hash) (th *unitThumb) {
	unitID := stingray.NewFileID(id, UNIT)
	return t.renderWith(id, func(pv *UnitPreviewState) error {
		mainData, ok, err := t.getResource(unitID, stingray.DataMain)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("unit has no main data")
		}
		gpuData, _, err := t.getResource(unitID, stingray.DataGPU)
		if err != nil {
			return err
		}
		return pv.LoadUnit(id, mainData, gpuData, nil)
	})
}

// renderWith renders whatever load puts in the scene (a unit, or an assembly of units).
func (t *UnitThumbnails) renderWith(id stingray.Hash, load func(pv *UnitPreviewState) error) (th *unitThumb) {
	th = &unitThumb{}
	loadStart := time.Now()

	var oldViewport [4]int32
	gl.GetIntegerv(gl.VIEWPORT, &oldViewport[0])
	defer func() {
		gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
		gl.Viewport(oldViewport[0], oldViewport[1], oldViewport[2], oldViewport[3])
		if r := recover(); r != nil {
			fmt.Printf("[model grid] panic rendering %v: %v\n%s\n", t.lookupHash(id), r, debug.Stack())
			th.err = fmt.Errorf("crashed while loading: %v", r)
		}
		t.pv.Clear()
	}()

	pv := t.pv
	pv.Clear()
	pv.importExpected = nil
	t.LastExpected, t.LastDrawn, t.LastTriangles = nil, nil, 0
	pv.modelPos = mgl32.Vec4{0, 0, 0, 1}
	pv.viewRotation = mgl32.Vec2{math.Pi + t.Yaw, t.Pitch}
	pv.animTime = -1
	err := load(pv)
	t.LastLoad = time.Since(loadStart)
	if err != nil {
		th.err = err
		return
	}
	if len(pv.objects) == 0 {
		th.err = errors.New("no visible meshes")
		return
	}
	showHiddenMaterialsIfNothingElse(pv)
	t.LastExpected = slices.Sorted(slices.Values(pv.importExpected))
	for _, objects := range pv.objects {
		for name, object := range objects {
			t.LastDrawn = append(t.LastDrawn, name)
			for g, n := range object.numIndices {
				if g < len(object.materials) && object.materials[g] != nil && !object.materials[g].Shown() {
					continue // a material the viewer hides (gibs, transparent) is not in the picture
				}
				t.LastTriangles += uint64(n) / 3
			}
		}
	}
	slices.Sort(t.LastDrawn)

	gl.GenTextures(1, &th.tex)
	gl.BindTexture(gl.TEXTURE_2D, th.tex)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGB, t.renderSize, t.renderSize, 0, gl.RGB, gl.UNSIGNED_BYTE, nil)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.BindTexture(gl.TEXTURE_2D, 0)

	gl.BindFramebuffer(gl.FRAMEBUFFER, t.fbo)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, th.tex, 0)
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_STENCIL_ATTACHMENT, gl.RENDERBUFFER, t.rbo)
	if gl.CheckFramebufferStatus(gl.FRAMEBUFFER) != gl.FRAMEBUFFER_COMPLETE {
		gl.DeleteTextures(1, &th.tex)
		th.tex = 0
		th.err = errors.New("thumbnail framebuffer is incomplete")
		return
	}
	gl.Viewport(0, 0, t.renderSize, t.renderSize)

	size := NewVec2(float32(t.renderSize), float32(t.renderSize))
	if !t.frame() {
		gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
		gl.DeleteTextures(1, &th.tex)
		th.tex = 0
		th.err = errors.New("no visible meshes")
		return
	}
	pv.animTime = -1
	if harnessAfterFrame != nil {
		harnessAfterFrame(pv)
	}
	// Loading can leave a GL error flag set (e.g. a texture format the
	// driver refuses). Material.Use checks glGetError after binding each
	// texture, so a stale flag made the first material "fail" and its mesh
	// was skipped. The interactive preview hides this by drawing again the
	// next frame; a tile is drawn once, so it stayed empty.
	drainGLErrors()
	pv.renderScene(size)
	if harnessRedraw != nil {
		harnessTex = th.tex
		if harnessRedraw(pv) {
			// gridharness: a later frame of the same scene, as the interactive preview draws it
			gl.BindFramebuffer(gl.FRAMEBUFFER, t.fbo)
			gl.Viewport(0, 0, t.renderSize, t.renderSize)
			pv.renderScene(size)
			if harnessAfterRedraw != nil {
				harnessAfterRedraw(pv)
			}
		}
	}
	// fork (FORK.md 71): see-through groups (a shield-only unit) write no depth
	if !t.drewSomething() && pv.seeThroughDraws == 0 {
		// Some meshes still draw nothing with their material (e.g. the
		// shader discards every pixel). Fall back to a wireframe picture
		// rather than an empty tile.
		gl.BindFramebuffer(gl.FRAMEBUFFER, t.fbo)
		gl.Viewport(0, 0, t.renderSize, t.renderSize)
		wire := pv.showWireframe
		pv.showWireframe = true
		drainGLErrors()
		pv.renderScene(size)
		pv.showWireframe = wire
		th.wireframe = true
		if !t.drewSomething() {
			gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
			gl.DeleteTextures(1, &th.tex)
			th.tex = 0
			th.err = errors.New("nothing was drawn (meshes load, but neither their materials nor a wireframe draw any pixel)")
			return
		}
	}

	return
}

// frame centres the camera on the bounding box of all visible meshes and
// sets the distance so the whole box fits. Returns false if nothing is visible.
func (t *UnitThumbnails) frame() bool {
	pv := t.pv
	var box probe.BoxAcc
	// fork: every unit hanging directly on a node, placed by the node's whole
	// parent chain (an assembly's base node holds its unit and the child part
	// nodes; framing only nodes with a single child left the hull out).
	world := func(name stingray.Hash) mgl32.Mat4 {
		m := mgl32.Ident4()
		for i := 0; i < 32; i++ {
			n, ok := pv.nodes[name]
			if !ok {
				break
			}
			m = n.matrix.Mul4(m)
			if n.parent == (stingray.Hash{}) || n.parent == name {
				break
			}
			name = n.parent
		}
		return m
	}
	for nodeName, node := range pv.nodes {
		if !node.shown {
			continue
		}
		for _, hash := range node.children {
			if _, ok := pv.objects[hash]; !ok {
				continue
			}
			m := world(nodeName)
			for name := range pv.objects[hash] {
				if shown, ok := pv.objectsShown[hash][name]; ok && !shown {
					continue
				}
				for _, v := range pv.getAABBVertices(hash, name) {
					box.AddPoint(m.Mul4(pv.aabbMat[hash][name]).Mul4x1(v.Vec4(1)).Vec3())
				}
			}
		}
	}
	if !box.Any {
		return false
	}
	lo, hi := box.Lo, box.Hi
	center := lo.Add(hi).Mul(0.5)
	radius := hi.Sub(lo).Len() / 2
	if radius < 1e-4 {
		radius = 1e-4
	}
	pv.modelPos = center.Mul(-1).Vec4(1)
	// Distance at which a sphere of this radius fills the vertical field of view.
	pv.viewDistance = radius / float32(math.Sin(float64(pv.vfov/2))) * 1.02
	return true
}

// Update renders up to PerFrame thumbnails that were visible in the last
// drawn grid. Call once per frame, after Draw.
func (t *UnitThumbnails) Update() {
	n := 0
	try := func(id stingray.Hash) {
		if _, done := t.cache[id]; done {
			return
		}
		if t.CanRender != nil && !t.CanRender(id) {
			return
		}
		if t.BeforeRender != nil {
			t.BeforeRender(id)
		}
		th := t.render(id)
		if th.err != nil {
			fmt.Printf("[model grid] %v: %v\n", t.lookupHash(id), th.err)
		}
		t.cache[id] = th
		t.order = append(t.order, id)
		n++
	}
	for _, id := range t.pending {
		if n >= t.PerFrame {
			break
		}
		try(id)
	}
	t.pending = t.pending[:0]
	// Then the prefetch list, dropping what is rendered.
	k := 0
	for _, id := range t.Prefetch {
		if n < t.PerFrame {
			try(id)
		}
		if _, done := t.cache[id]; !done {
			t.Prefetch[k] = id
			k++
		}
	}
	t.Prefetch = t.Prefetch[:k]
	t.evict()
}

// drainGLErrors clears every pending OpenGL error flag.
func drainGLErrors() {
	for i := 0; i < 32 && gl.GetError() != gl.NO_ERROR; i++ {
	}
}

// showHiddenMaterialsIfNothingElse: materials in "gibs" or "transparent"
// slots start hidden. A unit made only of those (a gib, a decal) then draws
// nothing at all, so for a tile they are shown when nothing else would be.
func showHiddenMaterialsIfNothingElse(pv *UnitPreviewState) {
	for fid, objs := range pv.objects {
		for name, obj := range objs {
			if shown, ok := pv.objectsShown[fid][name]; ok && !shown {
				continue
			}
			for _, m := range obj.materials {
				if m != nil && m.Shown() {
					return
				}
			}
		}
	}
	for fid, objs := range pv.objects {
		for name, obj := range objs {
			if shown, ok := pv.objectsShown[fid][name]; ok && !shown {
				continue
			}
			for _, m := range obj.materials {
				if m != nil {
					m.SetShown(true)
				}
			}
		}
	}
}

// HarnessRenderSize, when set before NewUnitThumbnails, overrides the tile
// render size (fork: gridharness -size). Zero keeps the Model Grid's size.
var HarnessRenderSize int32


// harnessAfterFrame, when set (gridharness only), runs once the camera is framed, before
// the tile is drawn (e.g. to pose the unit without moving the camera).
var harnessAfterFrame func(pv *UnitPreviewState)

// harnessRedraw, when set (gridharness only), runs after the tile is drawn; when it returns
// true the tile is drawn again (a second frame of the same scene).
var harnessRedraw func(pv *UnitPreviewState) bool

// harnessAfterRedraw runs after that second frame; harnessTex is the tile's texture.
var harnessAfterRedraw func(pv *UnitPreviewState)
var harnessTex uint32

// drewSomething reports whether a mesh drew into the thumbnail framebuffer: whether
// any depth value is nearer than the far plane. Fork: it looks at depth, not colour,
// because the viewport background can be a gradient (viewport_lighting.go), so
// "differs from the clear colour" no longer means "a mesh drew here"; the background
// never writes depth.
func (t *UnitThumbnails) drewSomething() bool {
	n := int(t.renderSize)
	if len(t.depthBuf) != n*n {
		t.depthBuf = make([]float32, n*n)
	}
	gl.BindFramebuffer(gl.FRAMEBUFFER, t.fbo)
	gl.PixelStorei(gl.PACK_ALIGNMENT, 4)
	gl.ReadPixels(0, 0, t.renderSize, t.renderSize, gl.DEPTH_COMPONENT, gl.FLOAT, gl.Ptr(t.depthBuf))
	for _, z := range t.depthBuf {
		if z < 1 {
			return true
		}
	}
	return false
}

// SetEntityData sets where the grid gets the entity data (visibility masks) of the build it
// reads a tile from when that is not the browsed one (fork).
