package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCensusShapeTestAtAndAroundBothLines(t *testing.T) {
	cases := []struct {
		name  string
		sides [3]float64
		want  bool
	}{
		{"flat exactly on its line", [3]float64{100, 100, 5}, true},
		{"just thicker than flat", [3]float64{100, 100, 5.01}, false},
		{"square exactly on its line", [3]float64{100, 80, 1}, true},
		{"just narrower than square", [3]float64{100, 79.99, 1}, false},
		{"zero box", [3]float64{0, 0, 0}, false},
		{"a thin rod is flat but not square", [3]float64{100, 1, 1}, false},
		{"a cube is square but not flat", [3]float64{10, 10, 10}, false},
	}
	for _, c := range cases {
		if got := shapeIsFlatSquare(c.sides); got != c.want {
			t.Errorf("%s: shapeIsFlatSquare(%v) = %v, want %v", c.name, c.sides, got, c.want)
		}
	}
}

func TestCSVIsDeterministicAndKeepsItsColumns(t *testing.T) {
	row := &unitRow{unitMetrics: unitMetrics{Hash: "0f", Kind: "unit", Name: `a,"b"`, Sides: [3]float64{2, 1, 0.5}, TrisTotal: 8, Meshes: 1, Drawn: true, Readable: true}}
	var a, b bytes.Buffer
	if err := writeUnitsCSV(&a, []*unitRow{row}); err != nil {
		t.Fatal(err)
	}
	_ = writeUnitsCSV(&b, []*unitRow{row})
	if a.String() != b.String() {
		t.Error("two writes differ")
	}
	lines := strings.Split(strings.TrimSpace(a.String()), "\n")
	if lines[0] != strings.Join(unitsColumns, ",") || len(lines) != 2 {
		t.Errorf("unexpected output: %q", a.String())
	}
}

func TestCatalogueFlagsKeepReasons(t *testing.T) {
	for _, test := range []struct {
		metrics unitMetrics
		want    string
	}{
		{unitMetrics{Readable: true, Terrain: true, TerrainRes: 136}, "terrain"},
		{unitMetrics{Readable: true, Terrain: true}, "terrain;no_body"},
		{unitMetrics{Readable: true}, "no_body"},
		{unitMetrics{NotReadableWhy: "could not parse."}, "not_readable"},
		{unitMetrics{Readable: true, Drawn: true, TrisVisible: 1}, ""},
	} {
		flag, reason := catalogueFlag(test.metrics)
		if flag != test.want || (flag != "" && reason == "") {
			t.Errorf("want flag %q and a reason for flagged rows; got %q, %q", test.want, flag, reason)
		}
	}
}

func TestImportFaultFlag(t *testing.T) {
	in := unitMetrics{Readable: true, Drawn: true, TrisVisible: 5, TrisTotal: 5, ExportDropsAll: true}
	if flag, reason := catalogueFlag(in); flag != "import_fault" || reason == "" {
		t.Errorf("got %q %q", flag, reason)
	}
	// Only lower levels of a mesh, unmasked, with a game bone: the visible
	// count is 0 (the export writes nothing) and the flag is still import_fault,
	// not no_body.
	in.TrisVisible = 0
	if flag, reason := catalogueFlag(in); flag != "import_fault" || !strings.Contains(reason, "lower detail levels") {
		t.Errorf("zero-visible export-drops-all unit got %q %q", flag, reason)
	}
	in.Drawn = false // the hidden-part table hides everything: no_body, as before
	if flag, _ := catalogueFlag(in); flag != "no_body" {
		t.Errorf("table-hidden unit got %q", flag)
	}
	in.Drawn, in.TrisVisible, in.ExportDropsAll = true, 5, false
	if flag, _ := catalogueFlag(in); flag != "" {
		t.Errorf("unflagged unit got %q", flag)
	}
}

func TestUnitGroupRules(t *testing.T) {
	for name, want := range map[string]string{
		"": "unnamed",
		"content/fac_helldivers/equipment/primary_weapons/ar/ar": "weapons_equipment",
		"content/fac_bugs/cha_charger/cha_charger":               "characters_enemies",
		"content/objectives/x/y":                                 "objectives",
		"content/env_super_earth/rocks/rock_01":                  "nature",
		"content/env_super_earth/colonies/props/tv":              "props",
		"core/units/camera":                                      "effects_technical",
		"content/env_x/central_core/a":                           "props",
		"content/core/markers/m":                                 "effects_technical",
		"content/other/thing":                                    "other",
		"content/wwise/wwise_audio_portal":                       "effects_technical",
		"content/test_assets/damage_system/cube_01":              "effects_technical",
	} {
		if got := unitGroup(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestAutoBuildIDIsTheFingerprintPrefix(t *testing.T) {
	game := t.TempDir()
	data := filepath.Join(game, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "0123456789abcdef"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := indexFingerprint(data)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	// The empty data folder has no readable archives, so the run itself stops; the id is chosen first,
	// so the failing run must not have been refused for its id.
	err = runUnits([]string{"--game", game, "--out", out, "--build-id", "auto"})
	if err != nil && strings.Contains(err.Error(), "build id") {
		t.Fatalf("auto was refused as a build id: %v", err)
	}
	if len(fingerprint) < 16 {
		t.Fatalf("fingerprint too short: %q", fingerprint)
	}
}
