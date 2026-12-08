package main

import (
	"errors"
	"slices"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/datalibrary/enum"
	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
)

type indexMountGroup struct {
	Kind   string           `json:"kind"`
	Source string           `json:"source"`
	Entity string           `json:"entity"`
	Unit   string           `json:"unit"`
	Parts  []indexMountPart `json:"parts"`
}

type indexMountPart struct {
	Entity     string         `json:"entity"`
	Unit       string         `json:"unit"`
	AttachNode string         `json:"attach_node"`
	Side       enum.MountSide `json:"side"`
	SlotName   string         `json:"slot_name"`
}

func (t indexTables) addMounts(data *stingray.DataDir, library []byte) {
	entities, err := t.plain(indexEntityTable)
	if err != nil {
		t.note(indexEntityTable, err)
		return
	}
	source := "build"
	if entities == nil {
		source = "embedded"
		library = nil
	} else if library == nil {
		t.note(indexTypeLibrary, errors.New("entity type library is unavailable"))
		return
	}
	mounts, err := datalib.ParseMountComponentsFromData(entities, library)
	if err != nil {
		t.note(indexEntityTable, err)
		return
	}
	units, err := datalib.ParseUnitPathsFromData(entities, library)
	if err != nil {
		t.note(indexEntityTable, err)
		return
	}

	thin := make(map[stingray.ThinHash]string)
	for _, name := range hashes.ParseHashes(hashes.ThinHashes) {
		thin[stingray.Sum(name).Thin()] = name
	}
	for _, name := range []string{"attach_turret", "turret"} {
		thin[stingray.Sum(name).Thin()] = name
	}
	label := func(hash stingray.ThinHash) string {
		if name := thin[hash]; name != "" {
			return name
		}
		return hash.String()
	}

	keys := make([]stingray.Hash, 0, len(mounts))
	for key := range mounts {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, stingray.Hash.Cmp)
	dropped := 0
	for _, entity := range keys {
		parentUnit := units[entity]
		group := indexMountGroup{Kind: "mounts", Source: source, Entity: indexHash(entity), Unit: indexHash(parentUnit), Parts: []indexMountPart{}}
		available := hasIndexUnit(data, parentUnit)
		for _, mount := range mounts[entity].Infos {
			if mount.Path.Value == 0 {
				continue
			}
			unit := units[mount.Path]
			available = available && hasIndexUnit(data, unit)
			group.Parts = append(group.Parts, indexMountPart{
				Entity: indexHash(mount.Path), Unit: indexHash(unit), AttachNode: label(mount.AttachNode),
				Side: mount.MountSide, SlotName: label(mount.Name),
			})
		}
		if source == "embedded" && !available {
			dropped++
		} else {
			t.doc.Groups = append(t.doc.Groups, group)
		}
	}
	t.doc.Dropped.MountGroups = dropped
}
