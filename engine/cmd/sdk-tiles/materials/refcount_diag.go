// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Written for the Norftech edition of Filediver (f29fef015716); not in upstream Filediver.
// BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

package materials

import (
	"github.com/go-gl/gl/v4.3-core/gl"
	"github.com/xypwn/filediver/stingray"
)

// TextureRefs reports the texture cache's reference count for a texture (tests and diagnostics).
func (ml *MaterialManager) TextureRefs(name stingray.Hash, target uint32) (uint32, bool) {
	return ml.textureCache.References(stingray.NewFileID(name, stingray.Sum("texture")), target)
}

// SweepNow deletes every unreferenced, unpinned texture at once (tests).
func (ml *MaterialManager) SweepNow() {
	ml.textureCache.SweepOlderThan(0)
}

// TextureWidth reports the width the GL texture behind a material's texture slot has (tests).
func TextureWidth(m Material, slot string) int32 {
	for _, t := range m.Textures() {
		if t.slot == slot {
			var w int32
			gl.GetTextureLevelParameteriv(t.id, 0, gl.TEXTURE_WIDTH, &w)
			return w
		}
	}
	return -1
}
