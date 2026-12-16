#version 430 core
// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

// Fullscreen triangle, no vertex buffer.
out vec2 screenUV;

void main() {
    vec2 pos = vec2(float((gl_VertexID << 1) & 2), float(gl_VertexID & 2));
    screenUV = pos;
    gl_Position = vec4(pos * 2.0 - 1.0, 1.0, 1.0);
}
