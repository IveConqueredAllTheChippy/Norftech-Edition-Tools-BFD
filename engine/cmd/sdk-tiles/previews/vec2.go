// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence
// he chose for this reuse; see FORK.md. The fork's render path took sizes from its GUI library; here they are a plain value type.

package previews

// Vec2 is a size or position in pixels.
type Vec2 struct{ X, Y float32 }

// NewVec2 makes a Vec2.
func NewVec2(x, y float32) Vec2 { return Vec2{x, y} }
