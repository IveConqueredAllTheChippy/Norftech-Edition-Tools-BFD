#version 430 core
// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716. BSD-3-Clause is the licence he chose for this reuse; see FORK.md.

// Viewport background: vertical gradient with a soft vignette and a little dither against banding.
in vec2 screenUV;
out vec4 fragColor;

uniform vec3 topColor;
uniform vec3 bottomColor;
uniform float vignette;

void main() {
    float t = smoothstep(0.0, 1.0, screenUV.y);
    vec3 color = mix(bottomColor, topColor, t);
    vec2 d = screenUV - vec2(0.5, 0.55);
    color *= 1.0 - vignette * dot(d, d) * 1.6;
    float noise = fract(sin(dot(gl_FragCoord.xy, vec2(12.9898, 78.233))) * 43758.5453);
    color += (noise - 0.5) / 255.0;
    fragColor = vec4(color, 1.0);
}
