package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/stingray"
)

var errSealedCustomizationTable = errors.New("sealed customization table could not be opened")

func readCustomizationTable(gameDir, name string, keys *tableKeys) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(gameDir, "data", "game", name))
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte("LTLD")) {
		return data, nil
	}
	if i := bytes.Index(data[:min(64, len(data))], []byte("LDLD")); i >= 0 {
		return data, nil
	}
	return keys.open(data)
}

func buildArmorSets(gameDir string, mapping map[uint32]string, h datalib.HashLookup, thin datalib.ThinHashLookup, strings datalib.StringsLookup, keys *tableKeys) (map[stingray.Hash]datalib.ArmorSet, error) {
	types, err := readCustomizationTable(gameDir, "dl_library.dl_typelib", keys)
	if err != nil {
		return nil, err
	}
	pieceSize, ok := datalib.TypeSizeFromTypelib(types, datalib.Sum("HelldiverCustomizationPieceInfo"))
	if !ok {
		return nil, fmt.Errorf("armor piece type missing from customization type library")
	}
	passiveSize, ok := datalib.TypeSizeFromTypelib(types, datalib.Sum("HelldiverCustomizationPassiveBonusSettings"))
	if !ok {
		return nil, fmt.Errorf("passive settings type missing from customization type library")
	}

	passiveData, err := readCustomizationTable(gameDir, "generated_customization_passive_bonuses.dl_bin", keys)
	if err != nil {
		return nil, err
	}
	passives, err := datalib.LoadPassiveBonusDefinitionsFromData(passiveData, h, thin, strings, passiveSize)
	if err != nil {
		return nil, err
	}
	armorData, err := readCustomizationTable(gameDir, "generated_customization_armor_sets.dl_bin", keys)
	if err != nil {
		return nil, err
	}
	return datalib.LoadArmorSetDefinitionsFromData(armorData, mapping, passives, pieceSize)
}

func loadArmorSets(gameDir string, mapping map[uint32]string, h datalib.HashLookup, thin datalib.ThinHashLookup, strings datalib.StringsLookup, keyFile string) (map[stingray.Hash]datalib.ArmorSet, string, error) {
	keys, err := loadTableKeys(keyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[WARNING] %v\n", err)
	}
	if keys != nil {
		defer keys.clear()
	}
	sets, err := buildArmorSets(gameDir, mapping, h, thin, strings, keys)
	if err == nil {
		return sets, "build", nil
	}
	if keyFile != "" || !errors.Is(err, errSealedCustomizationTable) {
		fmt.Fprintf(os.Stderr, "[WARNING] using built-in armor tables: %v\n", err)
	}
	passives, err := datalib.LoadPassiveBonusDefinitions(h, thin, strings)
	if err != nil {
		return nil, "", fmt.Errorf("loading embedded passive settings: %w", err)
	}
	sets, err = datalib.LoadArmorSetDefinitions(mapping, passives)
	return sets, "embedded", err
}
