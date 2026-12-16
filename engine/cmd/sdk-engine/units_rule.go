package main

import (
	"fmt"
	"strings"
)

// unitMetrics are the measured inputs for the catalogue.
type unitMetrics struct {
	Hash, Kind, Name         string
	Sides                    [3]float64
	TrisTotal, TrisVisible   uint64
	Meshes                   int
	Drawn, Readable, Terrain bool
	TerrainRes               int
	NotReadableWhy           string
	// ExportDropsAll: the unit has measured geometry but the export's LOD
	// selection skips every mesh, so the import builds nothing.
	ExportDropsAll bool
}

// The shape test only feeds a census report; it decides nothing.
const (
	censusFlat   = 0.05
	censusSquare = 0.8
)

func shapeIsFlatSquare(s [3]float64) bool {
	return s[0] > 0 && s[2] <= censusFlat*s[0] && s[1] >= censusSquare*s[0]
}

func detailOf(in unitMetrics) float64 {
	if in.Sides[0] <= 0 {
		return 0
	}
	return float64(in.TrisTotal) / (in.Sides[0] * in.Sides[0])
}

func catalogueFlag(in unitMetrics) (flag, reason string) {
	switch {
	case !in.Readable:
		return "not_readable", "The engine could not read this unit: " + in.NotReadableWhy
	case in.Terrain:
		switch {
		case in.TerrainRes > 0:
			return "terrain", fmt.Sprintf("Terrain stamp (a heightmap the import builds as a %d x %d sheet).", in.TerrainRes, in.TerrainRes)
		case strings.Contains(strings.ToLower(in.Name), "54x54m") && in.Drawn:
			return "terrain", "Terrain stamp identified by 54x54m in its name."
		default:
			return "terrain;no_body", "Terrain stamp whose heightmap the import cannot build."
		}
	case in.Drawn && in.ExportDropsAll:
		return "import_fault", "The import builds no mesh: the data holds only lower detail levels of this unit's meshes (no plain or LOD0 mesh), and the export skips lower levels (step: mesh selection)."
	case !in.Drawn || in.TrisVisible == 0:
		switch {
		case in.Kind == "kit":
			return "no_body", "No piece of this kit is a unit with a drawable mesh in this build."
		case in.TrisTotal > 0:
			return "no_body", "No measured visible mesh remains after applying the hidden-part table."
		default:
			return "no_body", "The unit has no mesh with triangles."
		}
	default:
		return "", ""
	}
}
