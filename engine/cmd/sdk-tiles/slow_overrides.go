package main

import (
	_ "embed"
	"strings"

	"github.com/xypwn/filediver/cmd/sdk-tiles/proto"
)

//go:embed slow_overrides.txt
var slowOverridesText string

// slowOverrides marks units as slow ahead of any measurement (rev3 section 2, spec 16 P-3).
var slowOverrides = parseSlowOverrides(slowOverridesText)

// parseSlowOverrides reads one hash per line, an optional note after it, and `#` comment lines. A line whose first
// word is not a valid hash is ignored, so a bad line can never become a file name.
func parseSlowOverrides(text string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if first, _, _ := strings.Cut(line, " "); proto.ValidHash(first) {
			out[first] = true
		}
	}
	return out
}
