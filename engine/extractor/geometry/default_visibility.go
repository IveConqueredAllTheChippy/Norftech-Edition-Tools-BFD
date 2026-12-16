package geometry

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/x448/float16"
	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// VisibilityMask resolves the export's unit-to-entity fallback.
func VisibilityMask(masks map[stingray.Hash]datalib.VisibilityMaskComponent, name, entity stingray.Hash) datalib.VisibilityMaskComponent {
	mask, ok := masks[entity]
	if !ok {
		mask = masks[datalib.UnitsToEntities(name)]
	}
	return mask
}

// triangleUDIM is the export's triangle assignment. The Bastion's tracks
// ignore negative V on the first vertex.
func triangleUDIM(uvs [3][2]float32, material string) uint32 {
	var ids [3]uint32
	for i, uv := range uvs {
		ids[i] = uint32(math.Max(float64(uv[0]), 0))
		if uv[1] < 0 && (i != 0 || material != "m_tracks_01") {
			ids[i] |= uint32(1-uv[1]) << 5
		}
	}
	return min(ids[0], ids[1], ids[2])
}

// DefaultVisibleTriangles returns the visible source triangle ordinals for each
// group of a selected mesh, dropping repeated and degenerate faces. A region
// marked default_hidden is skipped only when the export splits that mesh.
func DefaultVisibleTriangles(gpu []byte, layout unit.MeshLayout, groups []unit.MeshGroup, materials []stingray.ThinHash, name string, table MeshTable, mask datalib.VisibilityMaskComponent, lookup func(stingray.ThinHash) string, reverse bool) ([][]int, error) {
	kept := make([][]int, len(groups))
	if mask.Length() > 0 && table.Dropped(name) {
		return kept, nil
	}
	namedBase := slices.Index(table.lodNames(name), name) == 0
	split := mask.Length() > 0 && namedBase
	whole := table.fullIndices(name, namedBase, mask.Length() == 0, false)

	uvOffset, uvSize := 0, 0
	for _, item := range layout.Items[:min(int(layout.NumItems), len(layout.Items))] {
		size := item.Format.Size()
		if item.Type == unit.ItemUVCoords && item.Layer == 0 {
			uvSize = size
			break
		}
		uvOffset += size
	}
	split = split && (uvSize == 4 || uvSize == 8)
	if !split && !whole {
		return kept, nil
	}

	hidden := make(map[uint16]bool)
	for _, part := range mask.MaskInfos[:mask.Length()] {
		hidden[part.Index] = part.StartHidden != 0
	}
	regions := make(map[uint32]bool)
	tiles := make([][]uint32, len(groups))
	faces := make([][][3]uint32, len(groups))
	for i, group := range groups {
		var material string
		if int(group.MaterialIdx) < len(materials) {
			material = lookup(materials[group.MaterialIdx])
		}
		if SkipsGroupMaterial(material, false, false) {
			continue
		}
		if whole {
			regions[0] = true
		}
		tiles[i] = make([]uint32, group.NumIndices/3)
		faces[i] = make([][3]uint32, len(tiles[i]))
		for tri := range tiles[i] {
			indices, err := triangleIndices(gpu, layout, group, tri)
			if err != nil {
				return nil, err
			}
			if split {
				uvs, err := triangleUVs(gpu, layout, group, indices, uvOffset, uvSize)
				if err != nil {
					return nil, err
				}
				if reverse {
					uvs[0], uvs[2] = uvs[2], uvs[0]
				}
				id := triangleUDIM(uvs, material)
				tiles[i][tri] = id
				regions[id] = true
			}
			slices.Sort(indices[:])
			faces[i][tri] = indices
		}
	}
	for i, group := range tiles {
		// Blender's mesh validation keeps one face per vertex triple in each
		// region. Keep the same triangles even when the source repeats a face.
		seen := make(map[[4]uint32]bool)
		add := func(tri int, id uint32) {
			face := faces[i][tri]
			if (len(regions) > 1 && hidden[uint16(id)]) || face[0] == face[1] || face[1] == face[2] {
				return
			}
			key := [4]uint32{id, face[0], face[1], face[2]}
			if !seen[key] {
				kept[i] = append(kept[i], tri)
				seen[key] = true
			}
		}
		for tri, id := range group {
			if whole {
				add(tri, 0)
			}
			if split && !(whole && id == 0) {
				add(tri, id)
			}
		}
	}
	return kept, nil
}

func triangleIndices(gpu []byte, layout unit.MeshLayout, group unit.MeshGroup, tri int) ([3]uint32, error) {
	var indices [3]uint32
	if layout.NumIndices == 0 {
		return indices, fmt.Errorf("mesh has no indices")
	}
	width := int(layout.IndicesSize / layout.NumIndices)
	for corner := range indices {
		at := int(layout.IndexOffset) + (int(group.IndexOffset)+tri*3+corner)*width
		if (width != 2 && width != 4) || at < 0 || at+width > len(gpu) {
			return indices, fmt.Errorf("triangle exceeds its index buffer")
		}
		switch width {
		case 2:
			indices[corner] = uint32(binary.LittleEndian.Uint16(gpu[at:]))
		case 4:
			indices[corner] = binary.LittleEndian.Uint32(gpu[at:])
		}
	}
	return indices, nil
}

func triangleUVs(gpu []byte, layout unit.MeshLayout, group unit.MeshGroup, indices [3]uint32, uvOffset, uvSize int) ([3][2]float32, error) {
	var uvs [3][2]float32
	for corner, index := range indices {
		at := int(layout.VertexOffset) + (int(group.VertexOffset)+int(index))*int(layout.VertexStride) + uvOffset
		if at < 0 || at+uvSize > len(gpu) {
			return uvs, fmt.Errorf("triangle exceeds its UV buffer")
		}
		for axis := range uvs[corner] {
			if uvSize == 4 {
				uvs[corner][axis] = float16.Frombits(binary.LittleEndian.Uint16(gpu[at+axis*2:])).Float32()
			} else {
				uvs[corner][axis] = math.Float32frombits(binary.LittleEndian.Uint32(gpu[at+axis*4:]))
			}
		}
	}
	return uvs, nil
}
