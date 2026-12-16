// Includes adaptations from Filediver contributors, BSD-3-Clause.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/qmuntal/gltf"
	"github.com/xypwn/filediver/app"
	"github.com/xypwn/filediver/app/appconfig"
	"github.com/xypwn/filediver/config"
	"github.com/xypwn/filediver/exec"
	"github.com/xypwn/filediver/extractor"
	"github.com/xypwn/filediver/extractor/single_glb_helper"
	"github.com/xypwn/filediver/hashes"
	"github.com/xypwn/filediver/stingray"
	stingraystrings "github.com/xypwn/filediver/stingray/strings"
)

type fileRecord struct {
	Name   string `json:"name"`
	Size   int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	AllLODLevels    bool               `json:"all_lod_levels,omitempty"`
	MissingTextures []string           `json:"missing_textures,omitempty"`
	Materials       []armourMaterial   `json:"materials,omitempty"`
	Files           []fileRecord       `json:"files"`
	Seconds         map[string]float64 `json:"seconds"`
	ArmorSetsSource string             `json:"armor_sets_source"`
	Warnings        []string           `json:"warnings,omitempty"`
}

type engine struct {
	app                        *app.App
	game, keyFile, fingerprint string
}

func (e *engine) load(ctx context.Context, game, keyFile, expected string, timing map[string]float64) error {
	game, err := filepath.EvalSymlinks(game)
	if err != nil {
		return err
	}
	fingerprint, err := indexFingerprint(filepath.Join(game, "data"))
	if err != nil {
		return err
	}
	if expected != "" && fingerprint != expected {
		return errors.New("The game files have changed. Search again.")
	}
	if e.app != nil && e.game == game && e.keyFile == keyFile && e.fingerprint == fingerprint {
		return nil
	}
	e.app = nil
	start := time.Now()
	full := hashes.ParseHashes(hashes.Hashes)
	thin := hashes.ParseHashes(hashes.ThinHashes)
	timing["parse_hash_lists"] = time.Since(start).Seconds()
	loaded, err := app.OpenGameDirWithKeyFile(ctx, game, full, thin,
		stingraystrings.LanguageFriendlyNameToHash["en"], func(_, _ int) {}, keyFile)
	timing["load"] = time.Since(start).Seconds()
	if err != nil {
		return err
	}
	after, err := indexFingerprint(filepath.Join(game, "data"))
	if err != nil {
		return err
	}
	if after != fingerprint {
		return errors.New("The game files have changed. Search again.")
	}
	e.app, e.game, e.keyFile, e.fingerprint = loaded, game, keyFile, fingerprint
	return nil
}

func outputPath(dir, name string) (string, error) {
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if parent != dir || filepath.Base(name) != name || !filepath.IsLocal(name) {
		return "", fmt.Errorf("invalid staging path")
	}
	path := filepath.Join(parent, name)
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("staging destination already exists or is inaccessible")
	}
	return path, nil
}

func writeFile(dir, name string, write func(io.Writer) error) (fileRecord, error) {
	path, err := outputPath(dir, name)
	if err != nil {
		return fileRecord{}, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fileRecord{}, err
	}
	hash := sha256.New()
	err = errors.Join(write(io.MultiWriter(f, hash)), f.Close())
	if err != nil {
		return fileRecord{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fileRecord{}, err
	}
	return fileRecord{name, info.Size(), fmt.Sprintf("%x", hash.Sum(nil))}, nil
}

func (e *engine) run(ctx context.Context, cmd string, args []string, stage *requestStage) (string, error) {
	if cmd != "export-glb" && cmd != "export-raw" {
		return "", fmt.Errorf("unknown command %q", cmd)
	}
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	game := flags.String("game", "", "game directory")
	keyFile := flags.String("key-file", "", "local key file for sealed armour tables")
	out := flags.String("out", "", "staging root")
	unit := flags.String("unit", "", "comma-separated unit hashes")
	kind := flags.String("type", "", "resource type hash")
	name := flags.String("name", "", "resource name hash")
	var expected, archiveList string
	var allLODLevels bool
	if cmd == "export-glb" {
		flags.BoolVar(&allLODLevels, "all-lod-levels", false, "include lower detail levels")
		flags.StringVar(&expected, "fingerprint", "", "required game build fingerprint")
		flags.StringVar(&archiveList, "archives", "", "comma-separated armour kit archive hashes")
	}
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() != 0 || !filepath.IsAbs(*game) || !filepath.IsAbs(*out) {
		return "", fmt.Errorf("expected absolute --game and --out paths")
	}
	root, err := filepath.EvalSymlinks(*out)
	if err != nil {
		return "", err
	}
	gameRoot, err := filepath.EvalSymlinks(*game)
	if err != nil {
		return "", err
	}
	if relative, err := filepath.Rel(gameRoot, root); err == nil && filepath.IsLocal(relative) {
		return "", errors.New("staging must be outside the game folder")
	}
	dir, err := stage.create(ctx, root)
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(dir)
		}
	}()
	result := manifest{Files: []fileRecord{}, Seconds: map[string]float64{}}
	if err := e.load(ctx, gameRoot, *keyFile, expected, result.Seconds); err != nil {
		return "", err
	}
	result.ArmorSetsSource = e.app.ArmorSetsSource
	result.Warnings = e.app.Warnings
	switch cmd {
	case "export-glb":
		err = e.glb(ctx, dir, *unit, archiveList, &result, allLODLevels)
	case "export-raw":
		err = e.raw(ctx, dir, *kind, *name, &result)
	}
	if err != nil {
		return "", err
	}
	if _, err := writeFile(dir, "manifest.json", func(w io.Writer) error {
		return json.NewEncoder(w).Encode(result)
	}); err != nil {
		return "", err
	}
	success = true
	return filepath.Join(dir, "manifest.json"), nil
}

func (e *engine) glb(ctx context.Context, dir, unit, archiveList string, result *manifest, allLODLevels bool) error {
	units := strings.Split(unit, ",")
	ids := make([]stingray.FileID, 0, len(units))
	for _, input := range units {
		hash, err := stingray.ParseHash(input)
		if err != nil {
			return err
		}
		ids = append(ids, stingray.NewFileID(hash, stingray.Sum("unit")))
	}
	var archives []stingray.Hash
	if archiveList != "" {
		for _, entry := range strings.Split(archiveList, ",") {
			archive, err := stingray.ParseHash(entry)
			if err != nil {
				return fmt.Errorf("invalid armour archive: %w", err)
			}
			if _, ok := e.app.DataDir.Archives[archive]; !ok {
				return fmt.Errorf("armour archive %s is absent from this build", archive)
			}
			archives = append(archives, archive)
		}
	}
	var cfg appconfig.Config
	config.InitDefault(&cfg)
	cfg.Model.Format = "glb"
	cfg.Model.AllLODLevels = allLODLevels
	result.AllLODLevels = allLODLevels
	cfg.Unit.SingleFile = true
	ctx = extractor.WithUnknownMeshDetail(extractor.WithStableTerrain(ctx))
	if len(archives) != 0 {
		ctx = extractor.WithOnlyArmorBaseMaterial(ctx)
	}
	runner := exec.NewRunner()
	status := func(string, ...any) {}
	doc, _ := single_glb_helper.CreateCloseableGltfDocument(ctx, status, dir, "model", "glb", runner, e.app.GameBuildInfo)
	printer := app.NewConsolePrinter(false, os.Stderr, os.Stderr)
	start := time.Now()
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		files, err := e.app.ExtractFile(ctx, id, dir, cfg, runner, doc, archives, printer, status)
		if err != nil {
			return fmt.Errorf("exporting unit %s: %w", id.Name, err)
		}
		if len(files) != 0 {
			return fmt.Errorf("unit unexpectedly wrote standalone files")
		}
	}
	result.Seconds["export"] = time.Since(start).Seconds()
	if len(doc.Buffers) != 1 || len(doc.Nodes) == 0 {
		return fmt.Errorf("expected a model with one embedded GLB buffer")
	}
	for _, image := range doc.Images {
		if image.URI != "" && !strings.HasPrefix(image.URI, "data:") {
			return fmt.Errorf("expected embedded model textures")
		}
	}
	if err := exportArmour(dir, doc, result, e.textureDDS, os.Stderr); err != nil {
		return err
	}
	preserveVertexColours(doc)

	stage := time.Now()
	record, err := writeFile(dir, "model.glb", func(w io.Writer) error {
		return gltf.NewEncoder(w).Encode(doc)
	})
	result.Seconds["staging_write"] = time.Since(stage).Seconds()
	result.Files = append(result.Files, record)
	return err
}

func preserveVertexColours(doc *gltf.Document) {
	// Preserve vertex colours as custom attributes without applying them as glTF tint.
	for _, mesh := range doc.Meshes {
		for _, primitive := range mesh.Primitives {
			for attribute, index := range primitive.Attributes {
				if strings.HasPrefix(attribute, "COLOR_") {
					delete(primitive.Attributes, attribute)
					primitive.Attributes["_"+attribute] = index
				}
			}
		}
	}

}

func (e *engine) raw(ctx context.Context, dir, kind, name string, result *manifest) error {
	t, err := stingray.ParseHash(kind)
	if err != nil {
		return err
	}
	n, err := stingray.ParseHash(name)
	if err != nil {
		return err
	}
	id := stingray.NewFileID(n, t)
	for _, part := range []struct {
		name string
		kind stingray.DataType
	}{{"main.bin", stingray.DataMain}, {"gpu.bin", stingray.DataGPU}, {"stream.bin", stingray.DataStream}} {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := time.Now()
		data, err := e.app.DataDir.Read(id, part.kind)
		if err != nil && (!errors.Is(err, stingray.ErrFileDataTypeNotExist) || part.kind == stingray.DataMain) {
			return err
		}
		result.Seconds["export"] += time.Since(start).Seconds()
		stage := time.Now()
		record, err := writeFile(dir, part.name, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
		if err != nil {
			return err
		}
		result.Seconds["staging_write"] += time.Since(stage).Seconds()
		result.Files = append(result.Files, record)
	}
	return nil
}

func main() {
	const usage = "usage: sdk-engine version | export-glb | export-raw | index | catalogue | mods | serve"
	if len(os.Args) == 2 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		fmt.Println(usage)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println("sdk-engine", runtime.Version())
		return
	}
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	command, args := os.Args[1], os.Args[2:]
	var path string
	var err error
	switch command {
	case "serve":
		if len(args) != 1 || args[0] != "--stdio" {
			err = errors.New("usage: sdk-engine serve --stdio")
		} else {
			err = serveStdio()
		}
	case "index":
		path, err = runIndex(args)
		if errors.Is(err, flag.ErrHelp) {
			return
		}
	case "catalogue":
		err = runUnits(args)
		if errors.Is(err, flag.ErrHelp) {
			return
		}
	case "mods":
		err = runMods(args, os.Stdout)
		if errors.Is(err, flag.ErrHelp) {
			return
		}
	default:
		path, err = new(engine).run(context.Background(), command, args, &requestStage{})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if path != "" {
		fmt.Println(path)
	}
}
