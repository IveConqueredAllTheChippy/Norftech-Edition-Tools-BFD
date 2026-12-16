// SPDX-License-Identifier: BSD-3-Clause
// Written for this engine (the tile helper, spec 17: one named look for a piece found in several archives).

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
)

// loadArmourSets reads the armour sets the way `sdk-engine index` and the export do without a key: the build's own
// tables when they are plain, else the table embedded in the engine. It never reads a key file. The sets give each
// armour piece the textures of the kit that uses it, per archive.
func loadArmourSets(dataDir string) map[stingray.Hash]datalib.ArmorSet {
	game := filepath.Join(dataDir, "game")
	library, armour := plainTable(filepath.Join(game, "dl_library.dl_typelib")), plainTable(filepath.Join(game, "generated_customization_armor_sets.dl_bin"))
	if library != nil && armour != nil {
		if size, ok := datalib.TypeSizeFromTypelib(library, datalib.Sum("HelldiverCustomizationPieceInfo")); ok {
			if sets, err := datalib.LoadArmorSetDefinitionsFromData(armour, nil, nil, size); err == nil {
				return sets
			}
		}
	}
	sets, err := datalib.LoadArmorSetDefinitions(nil, nil)
	if err != nil {
		return map[stingray.Hash]datalib.ArmorSet{}
	}
	return sets
}

// plainTable returns a customization table that is stored in the clear, or nil if it is missing or sealed.
func plainTable(path string) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	var prefix [64]byte
	n, _ := io.ReadFull(file, prefix[:])
	header := prefix[:n]
	if !bytes.HasPrefix(header, []byte("LTLD")) && !bytes.Contains(header, []byte("LDLD")) {
		return nil
	}
	data, err := io.ReadAll(io.MultiReader(bytes.NewReader(header), file))
	if err != nil {
		return nil
	}
	return data
}
