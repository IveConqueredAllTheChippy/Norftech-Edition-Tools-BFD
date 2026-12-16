// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/several small helpers (see the file)). BSD-3-Clause is the licence
// he chose for this reuse; see FORK.md.
// Ported into this engine's catalogue/probe package (the fork's common package keeps these types).

package probe

import (
	"regexp"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// GetResourceFunc reads one game resource: its bytes, whether it exists, and an error.
type GetResourceFunc func(id stingray.FileID, typ stingray.DataType) (data []byte, exists bool, err error)

// These hashes aren't actually known; the fork shims them so previews work.
// Copied from widgets/previews/unit_preview.go (vistaMeshes).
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

// Copied from widgets/previews/unit_preview.go (objectRegex).
var objectRegex = regexp.MustCompile(`^(g_)?(\w*?)_?(cull|shadow|rubble|rubble_shadow|debris|shadowmesh|c)?_?(\d*)?_?(LOD\d|lod\d|simple)?(_backpack|_partial)?$`)

// UNIT is the unit data type (widgets/previews/unit_preview.go).
var UNIT = stingray.Sum("unit")

// groupMaterialMapped reports whether mesh group g of m has a material slot that
// the unit maps to a material file (widgets/previews/unit_materials.go).
func groupMaterialMapped(info *unit.Info, m unit.MeshInfo, g unit.MeshGroup) bool {
	if int(g.MaterialIdx) >= len(m.Materials) {
		return false
	}
	_, ok := info.Materials[m.Materials[g.MaterialIdx]]
	return ok
}
