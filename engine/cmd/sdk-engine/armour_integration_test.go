package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qmuntal/gltf"
	"github.com/xypwn/filediver/app"
	"github.com/xypwn/filediver/app/appconfig"
	"github.com/xypwn/filediver/config"
	datalib "github.com/xypwn/filediver/datalibrary"
	"github.com/xypwn/filediver/datalibrary/enum"
	"github.com/xypwn/filediver/exec"
	"github.com/xypwn/filediver/extractor/single_glb_helper"
	"github.com/xypwn/filediver/stingray"
)

// NORFTECH_TEST_LIVE_DATA points to the offline 08b756f5 fixture root (containing data/).
func TestArmourIndexAndExport(t *testing.T) {
	game := os.Getenv("NORFTECH_TEST_LIVE_DATA")
	if game == "" {
		t.Skip("set NORFTECH_TEST_LIVE_DATA to the offline 08b756f5 fixture")
	}
	status, err := buildIndex(game, t.TempDir(), true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, path, _ := strings.Cut(status, " ")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	type kitRow struct {
		ID, Helmet uint32
		Archive    string
		Pieces     []struct{ Unit, Slot string }
	}
	var doc struct {
		Groups []struct{ Kits []kitRow }
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	kits := make(map[uint32]kitRow)
	for _, group := range doc.Groups {
		for _, kit := range group.Kits {
			kits[kit.ID] = kit
		}
	}
	for armour, helmet := range map[uint32]uint32{621795009: 562097037, 2756937165: 3244366537, 1561165826: 191298645} {
		if got := kits[armour].Helmet; got != helmet {
			t.Errorf("armour %d selected helmet %d, want %d", armour, got, helmet)
		}
	}

	ctx := context.Background()
	e := new(engine)
	if err := e.load(ctx, game, "", "", make(map[string]float64)); err != nil {
		t.Fatal(err)
	}
	kit := kits[621795009]
	archive, err := stingray.ParseHash(kit.Archive)
	if err != nil {
		t.Fatal(err)
	}
	set := e.app.ArmorSets[archive]
	// Exercise the switch even if the fixture kit has no camouflage of its own.
	// Give one unit a forest variant that reuses its existing base LUT.
	for _, piece := range kit.Pieces {
		unit, err := stingray.ParseHash(piece.Unit)
		if err != nil {
			t.Fatal(err)
		}
		meta, ok := set.UnitMetadata[unit]
		if !ok || meta.MaterialLut.Value == 0 || piece.Slot == "cape" {
			continue
		}
		meta.CamoflagePieces = []datalib.CamoflagePiece{{
			CamoflageType: enum.CamouflageType_Forest, MaterialLut: meta.MaterialLut,
		}}
		set.UnitMetadata[unit] = meta

		id := stingray.NewFileID(unit, stingray.Sum("unit"))
		var cfg appconfig.Config
		config.InitDefault(&cfg)
		cfg.Model.Format = "glb"
		cfg.Unit.SingleFile = true
		runner := exec.NewRunner()
		output := t.TempDir()
		log := func(string, ...any) {}
		control, _ := single_glb_helper.CreateCloseableGltfDocument(ctx, log, output, "model", "glb", runner, e.app.GameBuildInfo)
		if _, err := e.app.ExtractFile(ctx, id, output, cfg, runner, control, []stingray.Hash{archive},
			app.NewConsolePrinter(false, os.Stderr, os.Stderr), log); err != nil {
			t.Fatal(err)
		}
		if !containsForest(t, control) {
			continue
		}

		result, err := e.run(ctx, "export-glb", []string{"--game", game, "--unit", piece.Unit,
			"--out", t.TempDir(), "--archives", kit.Archive}, &requestStage{})
		if err != nil {
			t.Fatal(err)
		}
		model, err := gltf.Open(filepath.Join(filepath.Dir(result), "model.glb"))
		if err != nil {
			t.Fatal(err)
		}
		if containsForest(t, model) {
			t.Error("kit export included the forest camouflage variant")
		}
		wantLUT := indexHash(meta.MaterialLut)
		for _, material := range model.Materials {
			extras, _ := material.Extras.(map[string]any)
			if tex, ok := extras["material_lut"].(float64); ok {
				image := model.Images[*model.Textures[int(tex)].Source]
				if strings.TrimPrefix(image.Name, "0x") == wantLUT {
					return
				}
			}
		}
		t.Fatalf("kit export did not use the selected archive's LUT %s", wantLUT)
	}
	t.Fatal("fixture failed to produce the forest camouflage control")
}

func containsForest(t *testing.T, model *gltf.Document) bool {
	t.Helper()
	// The in-memory extension uses typed variants while decoded GLBs use JSON data.
	encoded, err := json.Marshal(model.Extensions["KHR_materials_variants"])
	if err != nil {
		t.Fatal(err)
	}
	var extension struct {
		Variants []struct{ Name string }
	}
	if err := json.Unmarshal(encoded, &extension); err != nil {
		t.Fatal(err)
	}
	for _, variant := range extension.Variants {
		if variant.Name == "forest" {
			return true
		}
	}
	return false
}
