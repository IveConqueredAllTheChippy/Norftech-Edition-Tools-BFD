// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/widgets/previews/no_view.go). BSD-3-Clause is the licence
// he chose for this reuse; see FORK.md.

package probe

// Why a unit has no picture (the blue "no preview" tile). One set of reasons
// for every grid: the NoView* strings of unit_probe.go. [ProbeUnit] finds
// them before anything is rendered (the Model Grid's No view tab);
// (The fork also works them out for a tile that has already failed; that part is the grid's and is not ported.)

import (
	"strings"
)

// NoViewRenderFailed: the data looked drawable but the renderer gave no picture.
const NoViewRenderFailed = "failed to render"

// NoViewReasons lists every reason, in the order the No view tab offers them.
var NoViewReasons = []string{
	NoViewNoMeshes, NoViewOnlyHelpers, NoViewNoVertexData, NoViewDevGeometry, NoViewGeometry,
	NoViewNoMeshName, NoViewUnreadable, NoViewNoData, NoViewDecode, NoViewRenderFailed,
}

// NoViewShort is a reason's tile label: a few words that fit under a tile.
func NoViewShort(reason string) string {
	switch reason {
	case "":
		return ""
	case NoViewNoMeshes:
		return "no geometry"
	case NoViewOnlyHelpers:
		return "helper meshes only"
	case NoViewNoVertexData:
		return "no vertex data"
	case NoViewDevGeometry:
		return "not shipped"
	case NoViewGeometry:
		return "geometry group missing"
	case NoViewNoMeshName:
		return "no mesh to pick"
	case NoViewUnreadable:
		return "unreadable"
	case NoViewNoData:
		return "no data"
	case NoViewDecode:
		return "can't decode"
	}
	return "draw failed"
}

// noViewFromError sorts a render error by its text into a reason.
func noViewFromError(e string) string {
	switch {
	case strings.Contains(e, "game does not ship"):
		return NoViewDevGeometry
	case strings.Contains(e, ErrFewerNames):
		return NoViewGeometry
	case strings.Contains(e, "geometry_group does not exist"), strings.Contains(e, "geometry_group is missing"):
		return NoViewGeometry
	case e == "no meshes", strings.Contains(e, "unable to find mesh"):
		return NoViewNoMeshes
	case strings.HasPrefix(e, "no unit data"), strings.Contains(e, "unit has no main data"),
		strings.Contains(e, "reading DSAR"), strings.Contains(e, "missing from the store"):
		return NoViewNoData
	case e == "no visible meshes":
		return NoViewOnlyHelpers
	}
	return NoViewRenderFailed
}
