package geometry

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/unit"
)

// MeshTable is the export's list of LOD meshes, built from the descendants of
// the unit's game, shadow and rubble bones. The export keeps a listed mesh
// only if it is the first name of its list.
type MeshTable struct {
	// GameBone is the index of the bone that names the game mesh, or -1.
	GameBone int
	// Names maps a mesh name to its sorted bone names.
	Names map[string][]string
}

// NewMeshTable reads the table from a unit's bones.
func NewMeshTable(unitInfo *unit.Info, look func(stingray.ThinHash) string) MeshTable {
	boneList := make([]int, 0)
	gameMeshIdx := -1
	for idx, bone := range unitInfo.Bones {
		if len(bone.Children) == 0 {
			continue
		}
		name := look(bone.NameHash)
		if strings.Contains(name, "game") ||
			strings.Contains(name, "cha_seaf_soldier_male") {
			gameMeshIdx = idx
		}
		if strings.Contains(name, "game") ||
			strings.Contains(name, "cha_seaf_soldier_male") ||
			strings.Contains(name, "shadow") ||
			strings.Contains(name, "rubble") {
			boneList = append(boneList, idx)
		}
	}

	children := make([]uint32, 0)
	for {
		if len(boneList) == 0 {
			break
		}
		boneIdx := boneList[0]
		boneList = boneList[1:]
		if boneIdx != -1 {
			children = append(children, unitInfo.Bones[boneIdx].Children...)
			for _, child := range unitInfo.Bones[boneIdx].Children {
				boneList = append(boneList, int(child))
			}
		}
	}

	gameMeshes := make(map[string][]string)
	for _, child := range children {
		boneName := look(unitInfo.Bones[child].NameHash)
		if strings.Contains(boneName, "0x") {
			continue
		}
		meshName := boneName
		if strings.Contains(boneName, "_LOD") {
			meshName = boneName[:len(boneName)-5]
		}
		meshName = strings.TrimSuffix(meshName, "_shadow")
		if _, ok := gameMeshes[meshName]; !ok {
			gameMeshes[meshName] = make([]string, 0)
		}
		gameMeshes[meshName] = append(gameMeshes[meshName], boneName)
	}
	for key := range gameMeshes {
		slices.Sort(gameMeshes[key])
	}

	return MeshTable{GameBone: gameMeshIdx, Names: gameMeshes}
}

// Dropped reports whether the export skips the mesh with this group name as
// a lower LOD of a listed mesh (when LODs are not requested). A mesh that is not in
// its list at all is kept, for example a main mesh whose list holds only its shadow bone.
func (t MeshTable) Dropped(groupName string) bool {
	return skipsLowerLOD(t.lodNames(groupName), groupName)
}

func (t MeshTable) lodNames(groupName string) []string {
	meshName := strings.TrimSuffix(groupName, "_LOD0")
	for i := range 8 {
		meshName = strings.TrimSuffix(meshName, fmt.Sprintf("_LOD%v", i+1))
	}
	return t.Names[meshName]
}

// SkipsGroupMaterial reports whether the export skips a mesh group because of
// its material name: gibs unless gibs are requested, collision and shadow
// materials unless LODs are requested. The catalogue calls it too.
func SkipsGroupMaterial(materialName string, includeGibs, includeLODs bool) bool {
	if strings.Contains(materialName, "gibs") && !includeGibs {
		return true
	}
	return (strings.Contains(materialName, "collis") || strings.Contains(materialName, "shadow")) && !includeLODs
}

// importDetail keeps the existing name and unnamed-mesh filters. When no game
// bone supplies a name table, the unit’s ranked detail entries also apply to
// named meshes.
func (t MeshTable) importDetail(unnamed bool, nameLevel, dataLevel int, allLevels bool) (int, bool) {
	level := max(nameLevel, 0)
	if unnamed || t.GameBone == -1 {
		level = max(level, dataLevel)
	}
	return level, !allLevels && level > 0
}

// fullIndices reports whether the mesh uses its entire index accessor.
// Ranked detail selection has already run, including for unknown names.
func (t MeshTable) fullIndices(name string, namedBase, unsplit, requestedLower bool) bool {
	return requestedLower || strings.Contains(name, "0x") || t.GameBone == -1 || (namedBase && unsplit)
}
