package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/qmuntal/gltf"
	"github.com/xypwn/filediver/dds"
	"github.com/xypwn/filediver/stingray"
	stingraytexture "github.com/xypwn/filediver/stingray/unit/texture"
)

const detailSlot = "customization_material_detail_tiler_array"
const compositeSlot = "composite_array"

type textureInfo struct {
	Use    string `json:"use"`
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Layers int    `json:"layers"`
}

type armourMaterial struct {
	Family   string         `json:"family"`
	Index    int            `json:"index"`
	Settings map[string]any `json:"settings"`
	Textures []textureInfo  `json:"textures"`
}

func imageData(doc *gltf.Document, index uint32) ([]byte, error) {
	if int(index) >= len(doc.Images) || doc.Images[index].BufferView == nil {
		return nil, fmt.Errorf("missing image buffer")
	}
	view := doc.BufferViews[*doc.Images[index].BufferView]
	data := doc.Buffers[view.Buffer].Data
	if view.ByteOffset > uint32(len(data)) || view.ByteLength > uint32(len(data))-view.ByteOffset {
		return nil, fmt.Errorf("invalid image buffer range")
	}
	return data[view.ByteOffset : view.ByteOffset+view.ByteLength], nil
}

func (e *engine) textureDDS(hash stingray.Hash) ([]byte, error) {
	id := stingray.NewFileID(hash, stingray.Sum("texture"))
	var parts []io.Reader
	for kind := range stingray.NumDataType {
		b, err := e.app.DataDir.Read(id, kind)
		if errors.Is(err, stingray.ErrFileDataTypeNotExist) && kind != stingray.DataMain {
			continue
		}
		if err != nil {
			return nil, err
		}
		parts = append(parts, bytes.NewReader(b))
	}
	r := io.MultiReader(parts...)
	if _, err := stingraytexture.DecodeInfo(r); err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

type armourWriter struct {
	readTextureDDS func(stingray.Hash) ([]byte, error)
	result         *manifest
	dir            string
	saved          map[string]textureInfo
}

func (w *armourWriter) write(key, suffix string, size textureInfo, encode func(io.Writer) error) (textureInfo, error) {
	size.File = fmt.Sprintf("textures/%d.%s", len(w.saved), suffix)
	record, err := writeFile(filepath.Join(w.dir, "textures"), filepath.Base(size.File), encode)
	if err != nil {
		return size, err
	}
	record.Name = size.File
	w.result.Files = append(w.result.Files, record)
	w.saved[key] = size
	return size, nil
}

func (w *armourWriter) fromGame(path string) (textureInfo, error) {
	if size, ok := w.saved[path]; ok {
		return size, nil
	}
	hash, err := stingray.ParseOrSum(path)
	if err != nil {
		return textureInfo{}, err
	}
	data, err := w.readTextureDDS(hash)
	if err != nil {
		return textureInfo{}, err
	}
	tex, err := dds.Decode(bytes.NewReader(data), false)
	if err != nil {
		return textureInfo{}, err
	}
	layers := len(tex.Images)
	if layers > 1 {
		tex = dds.StackLayers(tex)
	}
	size := textureInfo{Width: tex.Bounds().Dx(), Height: tex.Bounds().Dy(), Layers: layers}
	return w.write(path, "png", size, func(out io.Writer) error {
		return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(out, tex)
	})
}

func (w *armourWriter) fromGLB(doc *gltf.Document, use string, index uint32) (textureInfo, error) {
	if int(index) >= len(doc.Textures) {
		return textureInfo{}, fmt.Errorf("bad texture index %d", index)
	}
	tex := doc.Textures[index]
	raw, hasDDS := tex.Extensions["MSFT_texture_dds"].(map[string]uint32)
	isLUT := strings.HasSuffix(use, "_lut") || strings.HasPrefix(use, "lut_")
	if isLUT {
		if !hasDDS {
			return textureInfo{}, fmt.Errorf("LUT has no raw DDS")
		}
		key := fmt.Sprintf("exr:%d", raw["source"])
		if size, ok := w.saved[key]; ok {
			return size, nil
		}
		data, err := imageData(doc, raw["source"])
		if err != nil {
			return textureInfo{}, err
		}
		lut, err := readLUT(data)
		if err != nil {
			return textureInfo{}, err
		}
		size := textureInfo{Width: lut.width, Height: lut.height, Layers: 1}
		return w.write(key, "exr", size, lut.encode)
	}
	return w.fromGLBPicture(doc, tex)
}

func (w *armourWriter) fromGLBPicture(doc *gltf.Document, tex *gltf.Texture) (textureInfo, error) {
	if tex.Source == nil {
		return textureInfo{}, fmt.Errorf("missing GLB texture source")
	}
	key := fmt.Sprintf("png:%d", *tex.Source)
	if size, ok := w.saved[key]; ok {
		return size, nil
	}
	data, err := imageData(doc, *tex.Source)
	if err != nil {
		return textureInfo{}, err
	}
	info, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return textureInfo{}, err
	}
	size := textureInfo{Width: info.Width, Height: info.Height, Layers: 1}
	if extra, ok := tex.Extras.(map[string]any); ok {
		if layers, ok := extra["layers"].([]float32); ok && len(layers) == 1 {
			size.Layers = int(layers[0])
		}
	}
	return w.write(key, "png", size, func(out io.Writer) error {
		_, err := out.Write(data)
		return err
	})
}

const camoSlot = "customization_camo_tiler_array"

func exportArmour(dir string, doc *gltf.Document, result *manifest, readTextureDDS func(stingray.Hash) ([]byte, error), warnings io.Writer) error {
	if err := os.Mkdir(filepath.Join(dir, "textures"), 0700); err != nil {
		return err
	}
	result.Materials = []armourMaterial{}
	writer := armourWriter{readTextureDDS: readTextureDDS, result: result, dir: dir, saved: make(map[string]textureInfo)}
	camoUnavailable := false
	for i, material := range doc.Materials {
		extra, ok := material.Extras.(map[string]any)
		if !ok {
			continue
		}
		if _, hasLUT := extra["texture_lut"]; hasLUT {
			if _, building := extra["material_1_surface"]; building {
				entry, err := writer.building(doc, i, extra)
				if err != nil {
					return err
				}
				extra["sdk_material"] = i
				result.Materials = append(result.Materials, entry)
				continue
			}
		}
		if _, ok := extra["material_lut"].(uint32); !ok {
			continue
		}
		if _, cape := extra["cape_lut"]; cape {
			continue
		}
		entry := armourMaterial{Family: "armour", Index: i, Settings: make(map[string]any)}
		for _, use := range slices.Sorted(maps.Keys(extra)) {
			index, texture := extra[use].(uint32)
			if !texture {
				entry.Settings[use] = extra[use]
				continue
			}
			info, err := writer.fromGLB(doc, use, index)
			if err != nil {
				return fmt.Errorf("material %d, %s: %w", i, use, err)
			}
			info.Use = use
			entry.Textures = append(entry.Textures, info)
		}
		for _, input := range []struct{ use, hash string }{
			{compositeSlot, "0x7db10f0a89343dc7"},
			{camoSlot, "content/art_shared/textures/customization/camo_library/cam_pattern_tilers/customization_camo_tiler_array"},
			{detailSlot, "content/art_shared/textures/customization/material_library/detail_tilers/customization_detail_tiler_array"},
		} {
			if _, already := extra[input.use].(uint32); already {
				continue
			}
			if input.use == camoSlot && camoUnavailable {
				continue
			}
			info, err := writer.fromGame(input.hash)
			if err != nil {
				if input.use == camoSlot {
					fmt.Fprintf(warnings, "[WARNING] camo texture unavailable: %v\n", err)
					camoUnavailable = true
					continue
				}
				return fmt.Errorf("material %d, %s: %w", i, input.use, err)
			}
			info.Use = input.use
			entry.Textures = append(entry.Textures, info)
		}
		extra["sdk_material"] = i
		result.Materials = append(result.Materials, entry)
	}
	return nil
}

func (w *armourWriter) building(doc *gltf.Document, index int, extra map[string]any) (armourMaterial, error) {
	entry := armourMaterial{Family: "building", Index: index, Settings: make(map[string]any)}
	for _, key := range slices.Sorted(maps.Keys(extra)) {
		switch key {
		case "surface_data_array", "Detail_Data":
			continue
		case "NAC", "decal_sheet", "texture_lut":
			texture, ok := extra[key].(uint32)
			if !ok || uint64(texture) >= uint64(len(doc.Textures)) {
				return entry, fmt.Errorf("material %d has an invalid %s texture", index, key)
			}
			if _, decal := extra["decal_wear"]; key == "decal_sheet" && !decal {
				continue
			}
			var info textureInfo
			var err error
			if key == "texture_lut" {
				info, err = w.buildingLUT(doc, doc.Textures[texture])
			} else {
				info, err = w.fromGLBPicture(doc, doc.Textures[texture])
			}
			if err != nil {
				return entry, fmt.Errorf("material %d, %s: %w", index, key, err)
			}
			info.Use = key
			entry.Textures = append(entry.Textures, info)
		default:
			entry.Settings[key] = extra[key]
		}
	}
	// The Filediver shader carries these two images inside its library. The SDK
	// ships an image-free library and restores them from the installed game.
	for _, surface := range []struct{ use, hash string }{
		{"surface_data_array", "0x97ee41341417ad13"},
		{"Detail_Data", "0x52b7dfa8854a8a4a"},
	} {
		info, err := w.fromGame(surface.hash)
		if err != nil {
			index, ok := extra[surface.use].(uint32)
			if !ok || index == extra["texture_lut"] || uint64(index) >= uint64(len(doc.Textures)) {
				if !slices.Contains(w.result.MissingTextures, surface.hash) {
					w.result.MissingTextures = append(w.result.MissingTextures, surface.hash)
				}
				continue
			}
			info, err = w.fromGLBPicture(doc, doc.Textures[index])
		}
		if err != nil {
			return entry, fmt.Errorf("material %d, %s: %w", index, surface.use, err)
		}
		info.Use = surface.use
		entry.Textures = append(entry.Textures, info)
	}
	return entry, nil
}

// Building LUTs do not carry a DDS in the GLB. Read the original where the
// colour-table decoder supports it and otherwise use the GLB's sRGB picture.
func (w *armourWriter) buildingLUT(doc *gltf.Document, texture *gltf.Texture) (textureInfo, error) {
	if texture.Source == nil || uint64(*texture.Source) >= uint64(len(doc.Images)) {
		return textureInfo{}, errors.New("missing building LUT picture")
	}
	name := doc.Images[*texture.Source].Name
	key := "building-lut:" + name
	if info, ok := w.saved[key]; ok {
		return info, nil
	}
	if hash, err := stingray.ParseHash(name); err == nil {
		if data, err := w.readTextureDDS(hash); err == nil {
			if lut, err := readLUT(data); err == nil {
				return w.write(key, "exr", textureInfo{Width: lut.width, Height: lut.height, Layers: 1}, lut.encode)
			}
		}
	}
	return w.fromGLBPicture(doc, texture)
}
