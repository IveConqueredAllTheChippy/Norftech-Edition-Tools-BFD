package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/qmuntal/gltf"
	"github.com/xypwn/filediver/dds"
	"github.com/xypwn/filediver/stingray"
)

func TestExportArmourWithoutCamo(t *testing.T) {
	header := dds.Header{
		Size: 124, Width: 1, Height: 1,
		Flags:       dds.HeaderFlagCaps | dds.HeaderFlagWidth | dds.HeaderFlagHeight | dds.HeaderFlagPixelFormat,
		Caps:        dds.CapsTexture,
		PixelFormat: dds.PixelFormat{Size: 32, Flags: dds.PixelFormatFlagFourCC, FourCC: [4]byte{'D', 'X', '1', '0'}},
	}
	dx10 := dds.DXT10Header{DXGIFormat: dds.DXGIFormatR8G8B8A8UNorm, ResourceDimension: dds.D3D10ResourceDimensionTexture2D, ArraySize: 1}
	fixture := bytes.NewBufferString("DDS ")
	if err := binary.Write(fixture, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(fixture, binary.LittleEndian, dx10); err != nil {
		t.Fatal(err)
	}
	fixture.Write([]byte{1, 2, 3, 255})

	doc := &gltf.Document{
		Materials: []*gltf.Material{
			{Extras: map[string]any{"material_lut": uint32(0)}},
			{Extras: map[string]any{"material_lut": uint32(0)}},
		},
		Textures: []*gltf.Texture{{Extensions: gltf.Extensions{
			"MSFT_texture_dds": map[string]uint32{"source": 0},
		}}},
		Images:      []*gltf.Image{{BufferView: gltf.Index(0)}},
		BufferViews: []*gltf.BufferView{{Buffer: 0, ByteLength: uint32(fixture.Len())}},
		Buffers:     []*gltf.Buffer{{Data: fixture.Bytes()}},
	}
	camo := stingray.Sum("content/art_shared/textures/customization/camo_library/cam_pattern_tilers/customization_camo_tiler_array")
	requests := 0
	read := func(hash stingray.Hash) ([]byte, error) {
		if hash == camo {
			requests++
			return nil, errors.New("texture absent")
		}
		return fixture.Bytes(), nil
	}
	var result manifest
	var warnings bytes.Buffer
	if err := exportArmour(t.TempDir(), doc, &result, read, &warnings); err != nil {
		t.Fatal(err)
	}
	if requests != 1 || strings.Count(warnings.String(), "[WARNING] camo texture unavailable:") != 1 {
		t.Fatalf("got %d camo requests and warnings %q", requests, warnings.String())
	}
	if len(result.Materials) != 2 || len(result.Files) != 3 {
		t.Fatalf("got %d materials and %d files, want 2 and 3", len(result.Materials), len(result.Files))
	}
	for _, material := range result.Materials {
		want := []string{"material_lut", compositeSlot, detailSlot}
		if len(material.Textures) != len(want) {
			t.Fatalf("material %d textures = %v", material.Index, material.Textures)
		}
		for i, use := range want {
			if material.Textures[i].Use != use {
				t.Fatalf("material %d texture %d = %q, want %q", material.Index, i, material.Textures[i].Use, use)
			}
		}
	}
}

func TestBuildingReportsMissingSurfaceOnceAcrossMaterials(t *testing.T) {
	var result manifest
	writer := armourWriter{
		result: &result,
		readTextureDDS: func(stingray.Hash) ([]byte, error) {
			return nil, errors.New("texture absent")
		},
	}
	for i := range 2 {
		if _, err := writer.building(&gltf.Document{}, i, nil); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"0x97ee41341417ad13", "0x52b7dfa8854a8a4a"}
	if !slices.Equal(result.MissingTextures, want) {
		t.Fatalf("missing surfaces: got %v, want %v", result.MissingTextures, want)
	}
}

func TestRunRejectsUnknownCommandBeforeFlags(t *testing.T) {
	_, err := new(engine).run(context.Background(), "frobnicate", []string{"--bad-flag"}, &requestStage{})
	if err == nil || err.Error() != `unknown command "frobnicate"` {
		t.Fatalf("unexpected error: %v", err)
	}
}
