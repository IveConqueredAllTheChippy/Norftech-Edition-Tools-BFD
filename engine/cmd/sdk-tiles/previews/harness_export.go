// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence he chose
// for this reuse; see FORK.md.

package previews

import (
	"bytes"
	"fmt"
	"github.com/xypwn/filediver/catalogue/probe"

	"github.com/go-gl/gl/v4.3-core/gl"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// HarnessRender renders one Model Grid tile and returns its RGBA pixels
// (top row first). Used by sdk-tiles and the offline checks.
func (t *UnitThumbnails) HarnessRender(id stingray.Hash) (pix []byte, size int, err error) {
	return t.harnessPixels(t.render(id))
}

func (t *UnitThumbnails) harnessPixels(th *unitThumb) (pix []byte, size int, err error) {
	if th.err != nil {
		return nil, 0, th.err
	}
	defer gl.DeleteTextures(1, &th.tex)
	pix, size = t.readTex(th.tex)
	return pix, size, nil
}

// readTex reads a tile texture's RGBA pixels (top row first) and keeps the texture.
func (t *UnitThumbnails) readTex(tex uint32) (pix []byte, size int) {
	size = int(t.renderSize)
	pix = make([]byte, size*size*4)
	gl.BindTexture(gl.TEXTURE_2D, tex)
	gl.PixelStorei(gl.PACK_ALIGNMENT, 1)
	gl.GetTexImage(gl.TEXTURE_2D, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pix))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	row := size * 4
	tmp := make([]byte, row)
	for y := 0; y < size/2; y++ {
		a, b := pix[y*row:(y+1)*row], pix[(size-1-y)*row:(size-y)*row]
		copy(tmp, a)
		copy(a, b)
		copy(b, tmp)
	}
	return pix, size
}

// HarnessDescribe prints what the last load put in the scene (debug aid).
func (t *UnitThumbnails) HarnessDescribe(id stingray.Hash) string {
	pv := t.pv
	s := ""
	mainData, _, _ := t.getResource(stingray.NewFileID(id, UNIT), stingray.DataMain)
	gpuData, _, _ := t.getResource(stingray.NewFileID(id, UNIT), stingray.DataGPU)
	pv.Clear()
	if err := pv.LoadUnit(id, mainData, gpuData, nil); err != nil {
		return err.Error()
	}
	ok := t.frame()
	s += fmt.Sprintf("frame=%v modelPos=%v dist=%v nodes=%d\n", ok, pv.modelPos, pv.viewDistance, len(pv.nodes))
	for fid, objs := range pv.objects {
		for name, o := range objs {
			s += fmt.Sprintf("  %v %q shown=%v aabb=%v nIdx=%v\n", fid.Name, name, pv.objectsShown[fid][name], pv.aabb[fid][name], o.numIndices)
			if ps := pv.meshPositions[fid][name]; len(ps) > 0 {
				lo, hi := ps[0], ps[0]
				for _, p := range ps {
					for k := 0; k < 3; k++ {
						lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
					}
				}
				s += fmt.Sprintf("     vertex box %v %v, aabbMat=%v, objMat=%v\n", lo, hi, pv.aabbMat[fid][name], o.matrix)
			}
			for gi, m := range o.materials {
				s += fmt.Sprintf("     mat %d use=%v %T\n", gi, m.Use(), m)
			}
		}
	}
	pv.Clear()
	return s
}

// HarnessMaterials lists every material of the last loaded unit with its textures (debug aid).
func (t *UnitThumbnails) HarnessMaterials(id stingray.Hash) string {
	pv := t.pv
	s := ""
	mainData, _, _ := t.getResource(stingray.NewFileID(id, UNIT), stingray.DataMain)
	gpuData, _, _ := t.getResource(stingray.NewFileID(id, UNIT), stingray.DataGPU)
	pv.Clear()
	if err := pv.LoadUnit(id, mainData, gpuData, nil); err != nil {
		return err.Error()
	}
	for fid, objs := range pv.objects {
		for name, o := range objs {
			s += fmt.Sprintf("  obj %v %q shown=%v\n", t.lookupHash(fid.Name), name, pv.objectsShown[fid][name])
			for gi, m := range o.materials {
				s += fmt.Sprintf("     mat %d %T %q id=%v shown=%v\n", gi, m, m.Name(), t.lookupHash(m.ID().Name), m.Shown())
				if info, err := loadMaterialInfo(t.getResource, m.ID()); err == nil {
					s += fmt.Sprintf("       base=%v\n", t.lookupHash(info.BaseMaterial))
					for k, v := range info.Textures {
						s += fmt.Sprintf("       slot %-36s = %v\n", pv.lookupThinHash(k), t.lookupHash(v))
					}
					for k, v := range info.Settings {
						s += fmt.Sprintf("       set  %-36s = %v\n", pv.lookupThinHash(k), v)
					}
				}
				for _, tx := range m.Textures() {
					slot, tname, tid, target := tx.Info()
					var w, h, dd int32
					if tid != 0 {
						gl.BindTexture(target, tid)
						gl.GetTexLevelParameteriv(target, 0, gl.TEXTURE_WIDTH, &w)
						gl.GetTexLevelParameteriv(target, 0, gl.TEXTURE_HEIGHT, &h)
						gl.GetTexLevelParameteriv(target, 0, gl.TEXTURE_DEPTH, &dd)
						gl.BindTexture(target, 0)
					}
					s += fmt.Sprintf("        %-40s %v gl=%d %dx%dx%d\n", slot, t.lookupHash(tname), tid, w, h, dd)
				}
			}
		}
	}
	pv.Clear()
	return s
}

// HarnessMeshList lists every mesh of a unit: name, type, triangles (debug aid).
func (t *UnitThumbnails) HarnessMeshList(id stingray.Hash) string {
	mainData, _, _ := t.getResource(stingray.NewFileID(id, UNIT), stingray.DataMain)
	info, err := unit.LoadInfo(bytes.NewReader(mainData))
	if err != nil {
		return err.Error() + "\n"
	}
	s := fmt.Sprintf("  geometry group %v, %d meshes\n", info.GeometryGroup, len(info.MeshInfos))
	for i, mi := range info.MeshInfos {
		s += fmt.Sprintf("  mesh %d %q type=%v tris=%d\n", i, t.pv.lookupThinHash(mi.Header.MeshName), mi.Header.MeshType, probe.MeshTriangles(mi))
	}
	return s
}
