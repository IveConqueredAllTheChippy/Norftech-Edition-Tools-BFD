package unit

import (
	"testing"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
)

func TestWeightedTerrainChoices(t *testing.T) {
	subregions := []datalib.SubRegionSettings{
		{Zone: 1, Weight: 0}, {Zone: 2, Weight: 1}, {Zone: 3, Weight: 0},
		{Zone: 4, Weight: 3}, {Zone: 5, Weight: 0},
	}
	variants := []datalib.GenerationRegionVariantSettings{
		{Weight: 0, Id: stingray.ThinHash{Value: 1}}, {Weight: 1, Id: stingray.ThinHash{Value: 2}},
		{Weight: 0, Id: stingray.ThinHash{Value: 3}}, {Weight: 3, Id: stingray.ThinHash{Value: 4}},
		{Weight: 0, Id: stingray.ThinHash{Value: 5}},
	}
	for _, tc := range []struct {
		name   string
		random float32
		index  int
	}{
		{"start", 0, 1},
		{"just below boundary", 0.249, 1},
		{"boundary", 0.25, 3},
		{"near end", 0.999, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			random := func() float32 { return tc.random }
			if got := chooseRandomSubregion(subregions, random); got.Zone != subregions[tc.index].Zone {
				t.Errorf("subregion zone = %v, want %v", got.Zone, subregions[tc.index].Zone)
			}
			if got := chooseRandomRegionVariant(variants, random); got.Id != variants[tc.index].Id {
				t.Errorf("variant ID = %v, want %v", got.Id, variants[tc.index].Id)
			}
		})
	}
}
