// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716 (widgets/previews/assembly_preview.go: the
// mask-state and material-swap helpers the unit render uses). BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

package previews

import "github.com/xypwn/filediver/stingray"

// swappedMaterial returns the material to load for a unit's material slot.
func (pv *UnitPreviewState) swappedMaterial(unitID stingray.FileID, slot stingray.ThinHash, material stingray.Hash) stingray.Hash {
	sw := pv.materialSwaps[unitID]
	if m, ok := sw[slot]; ok && m.Value != 0 {
		return m
	}
	if m, ok := sw[stingray.ThinHash{}]; ok && m.Value != 0 {
		return m
	}
	return material
}
