package materials

import "testing"

// The tile helper fixes the LUT shader's random seed so a tile is the same in every run.
func TestSeedIsFixed(t *testing.T) {
	if seed != 0 {
		t.Fatalf("seed is %d", seed)
	}
}
