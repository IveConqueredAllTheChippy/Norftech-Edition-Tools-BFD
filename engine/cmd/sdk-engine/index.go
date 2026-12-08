package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
)

const indexFormat = 2

const (
	indexArmorTable   = "generated_customization_armor_sets.dl_bin"
	indexPassiveTable = "generated_customization_passive_bonuses.dl_bin"
	indexEntityTable  = "generated_entities.dl_bin"
	indexTypeLibrary  = "dl_library.dl_typelib"
)

var indexEngineCommit string // Can be set by the linker when building from a source archive.

type droppedGroups struct {
	ArmourKits  int `json:"armour_kits"`
	MountGroups int `json:"mount_groups"`
}

type indexDocument struct {
	Dropped      droppedGroups `json:"dropped"`
	FailedTables []string      `json:"failed_tables"`

	Format      int               `json:"format"`
	Engine      string            `json:"engine"`
	Fingerprint string            `json:"fingerprint"`
	TypeHashes  []string          `json:"type_hashes"`
	Types       []string          `json:"types"`
	Archives    []string          `json:"archives"`
	Files       [][4]any          `json:"files"`
	Names       map[string]string `json:"names"`
	Groups      []any             `json:"groups"`
	Notes       []string          `json:"notes"`
}

func runIndex(args []string) (string, error) {
	flags := flag.NewFlagSet("index", flag.ContinueOnError)
	game := flags.String("game", "", "game directory")
	out := flags.String("out", "", "index cache directory")
	force := flags.Bool("force", false, "rebuild the index")
	known := flags.String("known-fingerprint", "", "fingerprint of an index already loaded by the caller")
	includeMods := flags.Bool("include-mods", false, "return the index status and installed patches as JSON")
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if *game == "" || *out == "" || flags.NArg() != 0 {
		return "", errors.New("usage: sdk-engine index --game <game folder> --out <cache folder> [--force] [--known-fingerprint <sha256>] [--include-mods]")
	}
	status, err := buildIndex(*game, *out, *force, *known)
	if err != nil || !*includeMods {
		return status, err
	}
	mods, err := installedMods(*game)
	if err != nil {
		return "", err
	}
	response, err := json.Marshal(struct {
		Index string         `json:"index"`
		Mods  []installedMod `json:"mods"`
	}{status, mods})
	return string(response), err
}

func buildIndex(game, out string, force bool, known string) (string, error) {
	game, err := filepath.EvalSymlinks(game)
	if err != nil {
		return "", err
	}
	game, err = filepath.Abs(game)
	if err != nil {
		return "", err
	}
	out, err = resolveIndexOutput(out)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(game, out)
	if err == nil && filepath.IsLocal(relative) {
		return "", errors.New("index cache must be outside the game folder")
	}

	dataDir := filepath.Join(game, "data")
	fingerprint, err := indexFingerprint(dataDir)
	if err != nil {
		return "", err
	}
	if !force && known == fingerprint {
		return "unchanged", nil
	}
	path := filepath.Join(out, fingerprint+".json")
	revision := indexRevision()
	if !force && revision != "unknown" && reusableIndex(path, revision, fingerprint) {
		return "reused " + path, nil
	}

	archives, err := stingray.OpenDataDir(context.Background(), dataDir, nil)
	if err != nil {
		return "", err
	}
	fullNames := make(map[stingray.Hash]string)
	for _, name := range hashes.ParseHashes(hashes.Hashes) {
		fullNames[stingray.Sum(name)] = name
	}
	doc := indexDocument{
		Format: indexFormat, Engine: revision, Fingerprint: fingerprint,
		Groups: []any{}, Notes: []string{}, FailedTables: []string{},
	}
	doc.addFiles(archives, fullNames)
	doc.addGroups(archives)
	slices.Sort(doc.Notes)
	after, err := indexFingerprint(dataDir)
	if err != nil {
		return "", err
	}
	if after != fingerprint {
		return "", errors.New("stock files changed during indexing")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return "", err
	}
	if err := writeIndex(path, doc); err != nil {
		return "", err
	}
	return "built " + path, pruneIndexes(out, path)
}

func resolveIndexOutput(out string) (string, error) {
	path, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	// Resolve the nearest existing parent so a symlink cannot hide a path inside the game.
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(append([]string{resolved}, missing...)...), nil
		}
		if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		missing = append([]string{filepath.Base(path)}, missing...)
		path = parent
	}
}

func indexRevision() string {
	if indexEngineCommit != "" {
		return indexEngineCommit
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return "unknown"
		}
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return "unknown"
}

func isStockArchive(name string) bool {
	if stingray.IsStockBundleName(name) {
		return true
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if ext := filepath.Ext(name); ext != "" && ext != ".gpu_resources" && ext != ".stream" {
		return false
	}
	return stingray.IsArchiveMainName(base)
}

func indexFingerprint(dataDir string) (string, error) {
	tables := []string{indexTypeLibrary, indexArmorTable, indexEntityTable, indexPassiveTable}
	paths := make([]string, 0)
	for _, dir := range []string{dataDir, filepath.Join(dataDir, "game")} {
		info, err := os.Lstat(dir)
		if dir != dataDir && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%s must be a real directory", filepath.Base(dir))
		}
		if dir != dataDir {
			for _, table := range tables {
				paths = append(paths, "game/"+table)
			}
			break
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			if isStockArchive(entry.Name()) {
				paths = append(paths, entry.Name())
			}
		}
	}
	slices.Sort(paths)
	hash := sha256.New()
	for _, name := range paths {
		info, err := os.Lstat(filepath.Join(dataDir, filepath.FromSlash(name)))
		if strings.HasPrefix(name, "game/") && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("index input %q must be a regular file", name)
		}
		fmt.Fprintf(hash, "%q %d %d\n", name, info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func reusableIndex(path, revision, fingerprint string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var header struct {
		Format      int
		Engine      string
		Fingerprint string
	}
	return json.Unmarshal(content, &header) == nil && header.Format == indexFormat &&
		header.Engine == revision && header.Fingerprint == fingerprint
}

func writeIndex(path string, doc indexDocument) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".index-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	encodeErr := json.NewEncoder(f).Encode(doc)
	if err := errors.Join(encodeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func indexHash(hash stingray.Hash) string {
	return fmt.Sprintf("%016x", hash.Value)
}

func (doc *indexDocument) addFiles(data *stingray.DataDir, names map[stingray.Hash]string) {
	doc.Names = make(map[string]string)
	doc.Types = make([]string, 0)
	doc.Archives = make([]string, 0, len(data.Archives))
	doc.Files = make([][4]any, 0, len(data.Files))

	for archive := range data.Archives {
		doc.Archives = append(doc.Archives, indexHash(archive))
	}
	slices.Sort(doc.Archives)
	archivePositions := make(map[stingray.Hash]int, len(doc.Archives))
	for i, text := range doc.Archives {
		hash, _ := stingray.ParseHash(text)
		archivePositions[hash] = i
	}

	typeNames := make(map[stingray.Hash]string)
	files := make([]stingray.FileID, 0, len(data.Files))
	for id := range data.Files {
		files = append(files, id)
		if _, ok := typeNames[id.Type]; !ok {
			name := names[id.Type]
			if name == "" {
				name = id.Type.String()
			}
			typeNames[id.Type] = name
			doc.Types = append(doc.Types, name)
		}
	}
	slices.Sort(doc.Types)
	typePositions := make(map[string]int, len(doc.Types))
	doc.TypeHashes = make([]string, len(doc.Types))
	for i, name := range doc.Types {
		typePositions[name] = i
	}

	for hash, name := range typeNames {
		doc.TypeHashes[typePositions[name]] = indexHash(hash)
	}
	slices.SortFunc(files, stingray.FileID.Cmp)
	differentSizes := 0
	for _, id := range files {
		copies := data.Files[id]
		positions := make([]int, 0, len(copies))
		var first stingray.FileInfo
		for i, copy := range copies {
			positions = append(positions, archivePositions[copy.ArchiveID])
			if i == 0 || copy.ArchiveID.Cmp(first.ArchiveID) < 0 {
				first = copy
			}
		}
		sizes := [3]uint32{first.Files[0].Size, first.Files[1].Size, first.Files[2].Size}
		for _, copy := range copies {
			if sizes != [3]uint32{copy.Files[0].Size, copy.Files[1].Size, copy.Files[2].Size} {
				differentSizes++
				break
			}
		}
		slices.Sort(positions)
		hash := indexHash(id.Name)
		doc.Files = append(doc.Files, [4]any{hash, typePositions[typeNames[id.Type]], sizes, slices.Compact(positions)})
		if name := names[id.Name]; name != "" {
			doc.Names[hash] = name
		}
	}
	if differentSizes != 0 {
		doc.Notes = append(doc.Notes, fmt.Sprintf("%d files have copies with different sizes; sizes are from the first archive", differentSizes))
	}
}

// Keep the index just built even on filesystems with coarse timestamps.
func pruneIndexes(out, current string) error {
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	type cached struct {
		name     string
		modified time.Time
	}
	var indexes []cached
	for _, entry := range entries {
		name := entry.Name()
		hash, ok := strings.CutSuffix(name, ".json")
		if !ok || len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" || !entry.Type().IsRegular() || name == filepath.Base(current) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		indexes = append(indexes, cached{name, info.ModTime()})
	}
	slices.SortStableFunc(indexes, func(a, b cached) int { return b.modified.Compare(a.modified) })
	for _, index := range indexes[min(4, len(indexes)):] {
		if err := os.Remove(filepath.Join(out, index.name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
