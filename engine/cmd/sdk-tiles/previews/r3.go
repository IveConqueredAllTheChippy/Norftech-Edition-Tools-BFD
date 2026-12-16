// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, 8b piece 2): checks on counts that come from game data.

package previews

import (
	"encoding/binary"
	"fmt"

	"github.com/xypwn/filediver/cmd/sdk-tiles/limits"
	"github.com/xypwn/filediver/stingray/speedtree"
)

// speedtreeMeshes returns the mesh definitions of one level of detail. The
// range comes from game data, so it is checked here, and the caller uses only
// the slice returned (its length is the mesh count) for every size and index
// that follows.
func speedtreeMeshes(info *speedtree.SpeedTreeInfo, lod speedtree.IndexDefinition) ([]speedtree.MeshDefinition, error) {
	if err := limits.Range(lod.MeshOffset, lod.MeshCount, len(info.MeshDefinitions)); err != nil {
		return nil, err
	}
	if lod.MeshCount == 0 {
		return nil, fmt.Errorf("speedtree level has no meshes")
	}
	return info.MeshDefinitions[lod.MeshOffset : lod.MeshOffset+lod.MeshCount], nil
}

// normalLut turns the raw bytes of the normal lookup image into its table.
// The size comes from the image header, so it is checked against the bytes
// that are really there before the table is allocated.
func normalLut(width, height int, raw []byte) ([][4]float32, error) {
	if width < 0 || height < 0 {
		return nil, fmt.Errorf("normal lookup has a negative size")
	}
	n := uint64(width) * uint64(height)
	if err := limits.Fit(n, 16, uint64(len(raw))); err != nil {
		return nil, err
	}
	lut := make([][4]float32, n)
	if _, err := binary.Decode(raw, binary.LittleEndian, lut); err != nil {
		return nil, err
	}
	return lut, nil
}
