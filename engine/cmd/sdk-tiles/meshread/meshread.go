// SPDX-License-Identifier: BSD-3-Clause
// Copyright (C) 2026 IveConqueredAllTheChippy
// Origin: stingray/unit/unit.go of the Norftech edition of Filediver, commit f29fef015716
// (https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition): loadMesh and LoadMeshes, with the
// changes of his repository (vertex counts from the index buffer, [4]float16 tangent items, bone indices remapped
// through the skeleton map). BSD-3-Clause is the licence he chose for this reuse in this engine; see FORK.md.

// Package meshread reads the vertices of a unit's meshes the way the tile renderer needs them. It is the helper's
// own copy, so the shared stingray/unit package (and with it the export and the import) does not change.
package meshread

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/x448/float16"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// maxLayers is the most UV, colour or bone index layers a layout may name.
const maxLayers = 16

// layerCounts gives how many UV, bone index and colour layers a layout names, at least one of each, and refuses
// more than maxLayers (the layer number comes from game data and sizes the arrays).
func layerCounts(layout unit.MeshLayout) (uv, bone, color uint32, err error) {
	uv, bone, color = 1, 1, 1
	for _, item := range layout.Items[:layout.NumItems] {
		switch item.Type {
		case unit.ItemBoneIdx:
			bone = max(bone, item.Layer+1)
		case unit.ItemUVCoords:
			uv = max(uv, item.Layer+1)
		case unit.ItemColor:
			color = max(color, item.Layer+1)
		}
	}
	if uv > maxLayers || bone > maxLayers || color > maxLayers {
		return 0, 0, 0, errors.New("mesh layout has too many layers")
	}
	return uv, bone, color, nil
}

// checkGroupVertices refuses a group whose vertices lie beyond the GPU data. The count comes from the index buffer
// (game data), and a crafted index would otherwise size every vertex array below at billions of entries. Each group
// is checked on its own range: groups of one mesh share a vertex buffer, so their ranges overlap and the sum of their
// counts may be larger than the data.
func checkGroupVertices(size uint64, layout unit.MeshLayout, group unit.MeshGroup, count uint32) error {
	stride := uint64(max(layout.VertexStride, 1))
	end := uint64(layout.VertexOffset) + (uint64(group.VertexOffset)+uint64(count))*stride
	if end > size {
		return fmt.Errorf("mesh group has %d vertices of %d bytes from vertex %d, past the %d bytes of GPU data", count, stride, group.VertexOffset, size)
	}
	return nil
}

// dataSize is the length of the GPU data.
func dataSize(gpuR io.ReadSeeker) (uint64, error) {
	size, err := gpuR.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if _, err := gpuR.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	return uint64(size), nil
}

func loadMesh(gpuR io.ReadSeeker, unitInfo *unit.Info, info unit.MeshInfo, layout unit.MeshLayout, boneMap map[stingray.ThinHash]uint8) (unit.Mesh, error) {
	var mesh unit.Mesh
	// The counts below come from game data and size allocations, so they are checked first (the helper's R3).
	if layout.NumItems > uint32(len(layout.Items)) {
		return unit.Mesh{}, errors.New("mesh layout lists more items than it holds")
	}
	if layout.NumIndices == 0 {
		return unit.Mesh{}, errors.New("mesh layout has no indices")
	}
	uvCoordLayers, boneIdxLayers, colorLayers, err := layerCounts(layout)
	if err != nil {
		return unit.Mesh{}, err
	}
	mesh.Info = info
	vertexOffsets := make([]uint32, 0)
	totalVertices := 0
	totalIndices := 0
	indexStride := layout.IndicesSize / layout.NumIndices
	actualGroupVertexCount := make([]uint32, len(info.Groups))
	for grp, group := range info.Groups {
		offset := layout.IndexOffset +
			group.IndexOffset*indexStride
		if _, err := gpuR.Seek(int64(offset), io.SeekStart); err != nil {
			return unit.Mesh{}, err
		}
		for i := uint32(0); i < group.NumIndices; i++ {
			var val uint32
			switch indexStride {
			case 4:
				if err := binary.Read(gpuR, binary.LittleEndian, &val); err != nil {
					return unit.Mesh{}, err
				}
			case 2:
				var tmp uint16
				if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
					return unit.Mesh{}, err
				}
				val = uint32(tmp)
			default:
				return unit.Mesh{}, fmt.Errorf("unknown index stride: %v", indexStride)
			}
			actualGroupVertexCount[grp] = max(actualGroupVertexCount[grp], val)
		}
	}
	for grp, group := range info.Groups {
		// Because stingray hates actually telling us how many vertices are in a group
		if actualGroupVertexCount[grp] < group.VertexOffset+group.NumVertices {
			totalVertices += int(group.NumVertices)
			actualGroupVertexCount[grp] = group.NumVertices
		} else {
			actualGroupVertexCount[grp] += 1
			totalVertices += int(actualGroupVertexCount[grp])
		}
		totalIndices += int(group.NumIndices)
	}
	size, err := dataSize(gpuR)
	if err != nil {
		return unit.Mesh{}, err
	}
	for grp, group := range info.Groups {
		if err := checkGroupVertices(size, layout, group, actualGroupVertexCount[grp]); err != nil {
			return unit.Mesh{}, err
		}
	}
	mesh.Positions = make([][3]float32, 0, totalVertices)
	mesh.UVCoords = make([][][2]float32, uvCoordLayers)
	for layer := 0; layer < int(uvCoordLayers); layer++ {
		mesh.UVCoords[layer] = make([][2]float32, 0, totalVertices)
	}
	mesh.Colors = make([][][4]uint8, colorLayers)
	for layer := 0; layer < int(colorLayers); layer++ {
		mesh.Colors[layer] = make([][4]uint8, 0, totalVertices)
	}
	mesh.Normals = make([][3]float32, 0, totalVertices)
	mesh.Tangents = make([][4]float32, 0, totalVertices)
	mesh.Bitangents = make([][3]float32, 0, totalVertices)
	mesh.BoneIndices = make([][][4]uint8, boneIdxLayers)
	for layer := 0; layer < int(boneIdxLayers); layer++ {
		mesh.BoneIndices[layer] = make([][4]uint8, 0, totalVertices)
	}
	mesh.BoneWeights = make([][4]float32, 0, totalVertices)
	for groupIdx, group := range info.Groups {
		vertexOffsets = append(vertexOffsets, uint32(len(mesh.Positions)))
		for i := range actualGroupVertexCount[groupIdx] {
			offset := layout.VertexOffset + (group.VertexOffset+i)*layout.VertexStride
			if _, err := gpuR.Seek(int64(offset), io.SeekStart); err != nil {
				return unit.Mesh{}, err
			}
			for _, item := range layout.Items[:layout.NumItems] {
				switch item.Type {
				case unit.ItemPosition:
					if item.Format != unit.FormatVec3F {
						return unit.Mesh{}, fmt.Errorf("expected position item to have format [3]float32, but got: %v", item.Format)
					}
					var v [3]float32
					if err := binary.Read(gpuR, binary.LittleEndian, &v); err != nil {
						return unit.Mesh{}, err
					}
					mesh.Positions = append(mesh.Positions, v)
				case unit.ItemNormal:
					var normal mgl32.Vec3
					var tangent mgl32.Vec4
					var bitangent mgl32.Vec3
					switch item.Format {
					case unit.FormatVec4R10G10B10A2_UNORM:
						var tmp uint32
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						normal, tangent, bitangent = unit.DecodePackedNormal(tmp)
					case unit.FormatVec4F16:
						var tmp [4]uint16
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						for i := range normal {
							normal[i] = float32(float16.Frombits(tmp[i]).Float32())
						}
					default:
						return unit.Mesh{}, fmt.Errorf("expected normal item to have format packed32u or [4]float16, but got: %v", item.Format)
					}
					mesh.Normals = append(mesh.Normals, normal)
					mesh.Tangents = append(mesh.Tangents, tangent)
					mesh.Bitangents = append(mesh.Bitangents, bitangent)
				case 2, 3:
					if item.Format != unit.FormatVec4F16 {
						return unit.Mesh{}, fmt.Errorf("expected type %d item to have format [4]float16, but got: %v", int(item.Type), item.Format)
					}
					// fork: type 2 is the tangent and type 3 the bitangent of a [4]float16
					// normal (capes). Not reading them left the next items (UVs, bone
					// weights) 8 bytes early, and the zero tangent frame left only ambient light.
					v, err := readVec4F16(gpuR)
					if err != nil {
						return unit.Mesh{}, err
					}
					setTangentItem(&mesh, item.Type, v)
				case unit.ItemUVCoords:
					var val [2]float32
					switch item.Format {
					case unit.FormatVec2F16:
						var tmp [2]uint16
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						for i := range tmp {
							val[i] = float16.Frombits(tmp[i]).Float32()
						}
					case unit.FormatVec2F:
						if err := binary.Read(gpuR, binary.LittleEndian, &val); err != nil {
							return unit.Mesh{}, err
						}
					default:
						return unit.Mesh{}, fmt.Errorf("expected UV coords item to have format [2]float16 or [2]float32, but got: %v", item.Format)
					}
					mesh.UVCoords[item.Layer] = append(mesh.UVCoords[item.Layer], val)
				case unit.ItemColor:
					if item.Format != unit.FormatRGBA8 {
						return unit.Mesh{}, fmt.Errorf("expected color to have format [4]uint8, but got: %v", item.Format)
					}
					var v [4]uint8
					if err := binary.Read(gpuR, binary.LittleEndian, &v); err != nil {
						return unit.Mesh{}, err
					}
					mesh.Colors[item.Layer] = append(mesh.Colors[item.Layer], v)
				case unit.ItemBoneWeight:
					var val [4]float32
					switch item.Format {
					case unit.FormatVec4F16:
						var tmp [4]uint16
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						for i := range tmp {
							val[i] = float16.Frombits(tmp[i]).Float32()
						}
					case unit.FormatVec4R10G10B10A2_TYPELESS:
						var tmp uint32
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						val[0] = float32(tmp&0x3ff) / 1023.0
						val[1] = float32((tmp>>10)&0x3ff) / 1023.0
						val[2] = float32((tmp>>20)&0x3ff) / 1023.0
						val[3] = 0.0 // float32((tmp>>30)&0x3) / 3.0 // This causes issues with incorrect bone weights
					case unit.FormatVec2F16:
						var tmp [2]uint16
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						for i := range tmp {
							val[i] = float16.Frombits(tmp[i]).Float32()
						}
						val[2] = 0
						val[3] = 0
					case unit.FormatF32:
						if err := binary.Read(gpuR, binary.LittleEndian, &val[0]); err != nil {
							return unit.Mesh{}, err
						}
					default:
						return unit.Mesh{}, fmt.Errorf("expected bone weight item to have format float32, [4]float16, [2]float16, or packed32, but got: %v", item.Format.String())
					}
					mesh.BoneWeights = append(mesh.BoneWeights, val)
				case unit.ItemBoneIdx:
					var val [4]uint8
					switch item.Format {
					case unit.FormatVec4S8:
						if err := binary.Read(gpuR, binary.LittleEndian, &val); err != nil {
							return unit.Mesh{}, err
						}
					case unit.FormatVec4U32:
						var tmp [4]uint32
						if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
							return unit.Mesh{}, err
						}
						for i := range tmp {
							if tmp[i] > 0xff {
								return unit.Mesh{}, fmt.Errorf("unexpected bone index value - %v exceeds max u8 value", tmp[i])
							}
							val[i] = uint8(tmp[i])
						}
					default:
						return unit.Mesh{}, fmt.Errorf("expected bone index item to have format [4]uint8 or [4]uint32, but got: %v", item.Format.String())
					}
					// Remap the bone indices
					for valIdx, value := range val {
						if int(info.Header.SkeletonMapIdx) >= len(unitInfo.SkeletonMaps) {
							break
						}
						skeletonMap := unitInfo.SkeletonMaps[info.Header.SkeletonMapIdx]
						if groupIdx >= len(skeletonMap.RemapList) {
							break
						}
						if int(value) >= len(skeletonMap.RemapList[groupIdx]) {
							continue
						}
						remapIdx := skeletonMap.RemapList[groupIdx][value]
						if int(remapIdx) >= len(skeletonMap.BoneIndices) {
							continue
						}
						val[valIdx] = uint8(skeletonMap.BoneIndices[remapIdx])
						if int(val[valIdx]) >= len(unitInfo.Bones) {
							continue
						}
						boneHash := unitInfo.Bones[val[valIdx]].NameHash
						if boneMap != nil {
							boneval, ok := boneMap[boneHash]
							if ok {
								val[valIdx] = boneval
							}
						}
					}
					mesh.BoneIndices[item.Layer] = append(mesh.BoneIndices[item.Layer], val)
				default:
					return unit.Mesh{}, fmt.Errorf("unknown mesh layout item type: %v", item.Type)
				}
			}
		}
	}
	mesh.Indices = make([][]uint32, len(info.Groups))
	for grp, group := range info.Groups {
		mesh.Indices[grp] = make([]uint32, 0, group.NumIndices)
		offset := layout.IndexOffset +
			group.IndexOffset*indexStride
		if _, err := gpuR.Seek(int64(offset), io.SeekStart); err != nil {
			return unit.Mesh{}, err
		}
		for i := uint32(0); i < group.NumIndices; i++ {
			var val uint32
			switch indexStride {
			case 4:
				if err := binary.Read(gpuR, binary.LittleEndian, &val); err != nil {
					return unit.Mesh{}, err
				}
			case 2:
				var tmp uint16
				if err := binary.Read(gpuR, binary.LittleEndian, &tmp); err != nil {
					return unit.Mesh{}, err
				}
				val = uint32(tmp)
			default:
				return unit.Mesh{}, fmt.Errorf("unknown index stride: %v", indexStride)
			}
			mesh.Indices[grp] = append(mesh.Indices[grp], val+vertexOffsets[grp])
		}
	}
	return mesh, nil
}

func LoadMeshes(gpuR io.ReadSeeker, unitInfo *unit.Info, meshInfos []unit.MeshInfo, meshLayouts []unit.MeshLayout, boneMap map[stingray.ThinHash]uint8, idsToLoad []uint32) (map[uint32]unit.Mesh, error) {
	meshes := make(map[uint32]unit.Mesh)
	for _, id := range idsToLoad {
		if _, ok := meshes[id]; ok {
			continue
		}
		if int(id) >= len(meshInfos) {
			return nil, fmt.Errorf("mesh ID (%v) is out of bounds of meshes (len=%v)", id, len(meshInfos))
		}
		meshInfo := meshInfos[id]
		if meshInfo.Header.LayoutIdx < 0 {
			continue
		}
		if int(meshInfo.Header.LayoutIdx) >= len(meshLayouts) {
			return nil, fmt.Errorf("mesh layout (%v) is out of bounds of layouts (len=%v)", meshInfo.Header.LayoutIdx, len(meshLayouts))
		}
		layout := meshLayouts[meshInfo.Header.LayoutIdx]
		if len(meshInfo.Groups) > 0 && gpuR == nil {
			return nil, errors.New("mesh group exists, but GPU resource data is nil")
		}
		mesh, err := loadMesh(gpuR, unitInfo, meshInfo, layout, boneMap)
		if err != nil {
			return nil, err
		}
		meshes[id] = mesh
	}
	return meshes, nil
}

// fork: helpers for the [4]float16 tangent items.
func readVec4F16(r io.Reader) (v mgl32.Vec4, err error) {
	var p [4]uint16
	if err = binary.Read(r, binary.LittleEndian, &p); err != nil {
		return v, err
	}
	for i := range p {
		v[i] = float16.Frombits(p[i]).Float32()
	}
	return v, nil
}

func setTangentItem(mesh *unit.Mesh, typ unit.MeshLayoutItemType, v mgl32.Vec4) {
	switch {
	case typ == 2 && len(mesh.Tangents) > 0:
		mesh.Tangents[len(mesh.Tangents)-1] = v
	case typ == 3 && len(mesh.Bitangents) > 0:
		mesh.Bitangents[len(mesh.Bitangents)-1] = v.Vec3()
	}
}
