package main

import "strings"

// groupRules are the six groups of rev3 section 3 (a facet next to the tab, 15.6),
// as ordered path rules: the first match wins. A group never moves a unit
// between tabs.
var groupRules = []struct {
	group string
	words []string // substrings of the lower-case name
}{
	{"effects_technical", []string{"/core/", "markers", "effects", "cutscenes", "art_shared", "wwise", "fallback_resources", "test_assets", "content/levels/"}},
	{"objectives", []string{"content/objectives/", "/objectives/"}},
	{"weapons_equipment", []string{"/equipment/", "_weapons/"}},
	{"nature", []string{"rocks", "mountains", "speedtrees", "snowdunes", "content/planet_"}},
	{"characters_enemies", []string{"content/fac_"}},
	{"props", []string{"content/env_"}},
}

// unitGroup is the group of one name: "unnamed" without a name, "other" when no rule takes it.
func unitGroup(name string) string {
	if name == "" {
		return "unnamed"
	}
	n := "/" + strings.ToLower(name) // so that a rule can anchor a folder at the path start
	for _, r := range groupRules {
		for _, w := range r.words {
			if strings.Contains(n, w) {
				return r.group
			}
		}
	}
	return "other"
}
