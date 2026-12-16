package unit

import (
	"cmp"
	"slices"

	"github.com/xypwn/filediver/stingray"
)

type DetailMesh struct {
	Name   stingray.ThinHash
	Groups []MeshGroup
}

func (m DetailMesh) indices() uint64 {
	var n uint64
	for _, group := range m.Groups {
		n += uint64(group.NumIndices)
	}
	return n
}

// RankDetail returns the mesh levels (by position) for entries in the unit’s LOD groups
// because another entry of the group holds more triangles (the
// richest entry is found by counting, never assumed from the entries' order).
// A mesh in the richest entry is always kept.
//
// A group's indices are positions in the unit's own mesh list. When the
// meshes came from a geometry group they are in that file's order instead, so
// each index is carried over by the mesh-name hash (check 2: generic_debris_*
// props dropped the wrong unnamed meshes without it).
func RankDetail(info *Info, meshes []DetailMesh) (levels map[int]int, disagree int) {
	levels = make(map[int]int)
	byName := map[stingray.ThinHash]int{}
	for i, m := range meshes {
		if _, dup := byName[m.Name]; dup {
			byName[m.Name] = -1 // ambiguous: keep the unit's own position
		} else {
			byName[m.Name] = i
		}
	}
	at := func(idx uint32) (int, bool) {
		if int(idx) < len(info.MeshInfos) {
			if j, ok := byName[info.MeshInfos[idx].Header.MeshName]; ok && j >= 0 {
				return j, true
			}
		}
		return int(idx), int(idx) < len(meshes)
	}
groups:
	for _, g := range info.LODGroups {
		if len(g.Entries) < 2 {
			continue
		}
		entries := make([][]int, len(g.Entries))
		counts := make([]uint64, len(g.Entries))
		for level, e := range g.Entries {
			for _, idx := range e.Indices {
				j, ok := at(idx)
				if !ok {
					continue groups
				}
				entries[level] = append(entries[level], j)
				counts[level] += meshes[j].indices()
			}
		}
		order := make([]int, len(entries))
		byDetail := 0
		for level := range entries {
			order[level] = level
			if g.Entries[level].Detail.Max > g.Entries[byDetail].Detail.Max {
				byDetail = level
			}
		}
		slices.SortStableFunc(order, func(a, b int) int {
			return cmp.Compare(counts[b], counts[a])
		})
		if order[0] != byDetail {
			disagree++
		}
		for rank, level := range order {
			for _, j := range entries[level] {
				if previous, ok := levels[j]; !ok || rank < previous {
					levels[j] = rank
				}
			}
		}
	}
	return levels, disagree
}
