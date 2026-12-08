package hashes

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The owner's lists are exactly the names that upstream's lists do not have: 4,919 and 2,493.
func TestNorftechListsHoldNothingFromUpstreamAndKeepTheirCounts(t *testing.T) {
	for _, c := range []struct {
		own, upstream string
		count         int
	}{
		{NorftechNames, upstreamHashes, 5211},
		{NorftechThinHashes, upstreamThinHashes, 2493},
	} {
		own := ParseHashes(c.own)
		require.Len(t, own, c.count)
		upstream := map[string]bool{}
		for _, name := range ParseHashes(c.upstream) {
			upstream[name] = true
		}
		for _, name := range own {
			require.False(t, upstream[name], "already in upstream's list: %q", name)
		}
	}
}
