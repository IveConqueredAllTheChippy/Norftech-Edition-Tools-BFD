#version 430 core
// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

// Sky background (FORK.md 72): an equirectangular sky texture from the game data,
// looked up by the view direction of each pixel, so it turns with the camera.
in vec2 screenUV;
out vec4 fragColor;

uniform sampler2D skyMap;
uniform mat3 invViewRot;
uniform vec2 tanHalfFov; // x: horizontal, y: vertical
uniform float exposure;

const float PI = 3.14159265358979;

void main() {
    vec2 ndc = screenUV * 2.0 - 1.0;
    vec3 dir = normalize(invViewRot * vec3(ndc * tanHalfFov, -1.0));
    float u = atan(dir.x, -dir.z) / (2.0 * PI) + 0.5;
    float v = acos(clamp(dir.y, -1.0, 1.0)) / PI;
    vec3 hdr = textureLod(skyMap, vec2(u, v), 0.0).rgb * exposure;
    // Reinhard on the brightness only, so HDR skies keep their gradient and their colour.
    float lum = max(dot(hdr, vec3(0.2126, 0.7152, 0.0722)), 1e-5);
    vec3 color = hdr * ((lum / (1.0 + lum)) / lum) * 1.5;
    float noise = fract(sin(dot(gl_FragCoord.xy, vec2(12.9898, 78.233))) * 43758.5453);
    fragColor = vec4(color + (noise - 0.5) / 255.0, 1.0);
}
