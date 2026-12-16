// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Ported from the Norftech edition of Filediver at f29fef015716 (cmd/filediver-gui/grid_tabs.go (gridUnitTab)). BSD-3-Clause is the licence
// he chose for this reuse; see FORK.md.
// Ported from cmd/filediver-gui/grid_tabs.go (gridTab, gridUnitTab) of the fork at f29fef0.

package probe

import "strings"

// Tab is one of the Model Grid's tabs.
type Tab int

const (
	TabUnits Tab = iota
	TabLevels
	TabBuildings
	TabArmour
	TabCapes
	TabVehicles
	TabNoView
)

// String is the tab's name as the catalogue writes it.
func (t Tab) String() string {
	return [...]string{"units", "levels", "buildings", "armour", "capes", "vehicles", "no_view"}[t]
}

// UnitTab is the tab of one unit, from its path and probe. armourPiece and
// vehiclePart are true for units that belong to an armour kit or a vehicle
// (known to the fork from its kit and vehicle lists; the catalogue passes false
// until 8c and the path rules decide). largeMin is the "Large from" extent in
// metres (0 = off).
func UnitTab(name string, p UnitProbe, armourPiece, vehiclePart bool, largeMin float32) Tab {
	n := strings.ToLower(name)
	switch {
	case p.NoView != "":
		return TabNoView
	case p.Terrain:
		return TabLevels
	case strings.Contains(n, "/capes/"):
		return TabCapes
	case armourPiece || strings.Contains(n, "fac_helldivers/armor/") || strings.Contains(n, "/helmets/"):
		return TabArmour
	case vehiclePart || strings.Contains(n, "/vehicles/"):
		return TabVehicles
	case strings.Contains(n, "/buildings/") || (largeMin > 0 && p.Extent >= largeMin):
		return TabBuildings
	}
	return TabUnits
}
