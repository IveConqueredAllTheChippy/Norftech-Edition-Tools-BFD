// SPDX-License-Identifier: BSD-3-Clause
// Tests for this engine's port of the fork's probe (requirements R1, R2 of the 8b spec).

package probe

import (
	"errors"
	"strings"
	"testing"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
	geometrygroup "github.com/xypwn/filediver/stingray/unit/geometry_group"
)

// R1: a geometry group with more mesh headers than names is a no-view reason, not an index panic.
func TestMoreHeadersThanNamesIsAReasonNotAPanic(t *testing.T) {
	geo := geometrygroup.MeshInfo{
		MeshHeaders: make([]geometrygroup.MeshHeader, 2),
		MeshNames:   []stingray.ThinHash{{Value: 1}},
	}
	_, err := geoUnitMeshInfos(&unit.Info{}, geo)
	if err == nil || !strings.Contains(err.Error(), ErrFewerNames) {
		t.Fatalf("got %v", err)
	}
	if got := noViewFromError(err.Error()); got != NoViewGeometry {
		t.Errorf("reason %q", got)
	}
	geo.MeshNames = append(geo.MeshNames, stingray.ThinHash{Value: 2})
	if _, err := geoUnitMeshInfos(&unit.Info{}, geo); err != nil {
		t.Errorf("equal counts: %v", err)
	}
}

// R2: a panic in one unit's probe is that unit's error; the next unit is probed normally.
func TestAPanicInOneUnitDoesNotStopTheRun(t *testing.T) {
	calls := 0
	pr := &UnitProber{
		GetResource: func(id stingray.FileID, typ stingray.DataType) ([]byte, bool, error) {
			calls++
			if id.Name.Value == 1 {
				panic("boom")
			}
			return nil, false, errors.New("no such file")
		},
		LookupThinHash: func(stingray.ThinHash) string { return "" },
	}
	first := pr.Probe(stingray.Hash{Value: 1})
	if first.NoView != NoViewProbePanic || first.Detail == "" {
		t.Errorf("first: %+v", first)
	}
	second := pr.Probe(stingray.Hash{Value: 2})
	if second.NoView != NoViewNoData {
		t.Errorf("second: %+v", second)
	}
	if got := ProbeUnit(stingray.Hash{Value: 1}, pr.GetResource, pr.LookupThinHash); got.NoView != NoViewProbePanic {
		t.Errorf("ProbeUnit: %+v", got)
	}
}

func TestUnitTabRules(t *testing.T) {
	for _, c := range []struct {
		name string
		p    UnitProbe
		want Tab
	}{
		{"content/x/y/a", UnitProbe{NoView: NoViewNoMeshes}, TabNoView},
		{"content/x/y/a", UnitProbe{Terrain: true}, TabLevels},
		{"content/fac/capes/c", UnitProbe{}, TabCapes},
		{"content/fac_helldivers/armor/s/leg_l", UnitProbe{}, TabArmour},
		{"content/fac_cyborgs/vehicles/tank/tank", UnitProbe{}, TabVehicles},
		{"content/env/buildings/b", UnitProbe{}, TabBuildings},
		{"content/env/props/big", UnitProbe{Extent: 25}, TabBuildings},
		{"content/env/props/small", UnitProbe{Extent: 5}, TabUnits},
	} {
		if got := UnitTab(c.name, c.p, false, false, 20); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
