# Filediver provenance

This repository starts from [Filediver v0.7.70](https://github.com/xypwn/filediver/tree/4ecdc30694b18ec7aa264c867affc420da4ed1ef), commit `4ecdc30694b18ec7aa264c867affc420da4ed1ef`. Filediver contributors wrote the upstream code under the BSD 3-Clause licence. Their names are recorded in [the upstream history](https://github.com/xypwn/filediver/commits/4ecdc30694b18ec7aa264c867affc420da4ed1ef/).

The upstream Git history contains game art, so this repository begins with a source snapshot. It omits the GUI, workflows and issue forms, Blender helper, raw tables, screenshots, icons and picture fixtures. The decoder tests use generated pixel data. The expected checksums were recorded from the decoder in this source snapshot. The packed settings tables and original module path remain.

Changes applied as individual commits include work from Norftech's Filediver edition.

- Confine extraction paths and require absolute helper paths.
- Bound hash lookup records and tolerate older cosmetic metadata.
- Read launch-era mesh vertex layouts.
- Load bounded customization tables from older builds.
- Carry scoped vehicle scene and seat animation export.
- Merge missing edition asset names.
- Add the run-once SDK engine and armour texture manifests.
- Support user-supplied keys for offline sealed armour tables.
- Take upstream's 8.0.0 data tables and readers (Filediver `0dd4580`, BSD-3-Clause) for the unit and weapon customization tables, their entity tables and the type library, together. Check every count and offset in the customization tables before it is used. Report the optional tables the open could not read in the export manifest.
- Add the names that upstream Filediver `aca16c7` (master of 2026-12-10, BSD-3-Clause) has and these lists lacked to the upstream-derived lists, and the owner's names from his edition (`158151a`) that were still missing to his own two files, under their GPL-3.0-or-later header. Every name already here stays; nothing is removed or renamed.
- Read mount rows by the member offsets the build's type library gives for `MountComponent` and `MountInfo`, so the 120-byte rows of older tables and the 128-byte rows of 8.0.0 both decode (`datalibrary/index_components.go`). The approach of reading entity rows through the type library when datalib's fixed structs do not fit follows the Norftech edition (`f29fef015716`, BSD-3-Clause for these files, per the owner); the code is written here and the fork's code is not copied.
- Load the default camo texture for armour without its own.

The two lists `hashes/norftech_names.txt` and `hashes/norftech_thinhashes.txt` hold names found by name guessing by IveConqueredAllTheChippy (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`), as far as they are not already in the lists beside them. They are GPL-3.0-or-later; the upstream lists stay BSD-3-Clause.

The Norftech edition refresh at `f29fef015716` added 34 names to `hashes/norftech_names.txt` under the same credit and licence. Of these, 33 came from package-based name guessing in `161e7c9`, and one came from animation name guessing in `c8d2878`. Names already present retain the credit and licence of their existing list.

## Unit probe and tab rules (catalogue/probe)

`catalogue/probe` is a port of files of the Norftech edition of Filediver by IveConqueredAllTheChippy (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`, commit `f29fef015716`): `cmd/filediver-gui/widgets/previews/unit_probe.go`, `no_view.go` (without the grid's thumbnail method), `unit_meshes.go`, `gridUnitTab` of `cmd/filediver-gui/grid_tabs.go` (as `UnitTab`), and a few small helpers from the same package (`types.go`). His copyright lines stay in the files. In his repository the files are GPL-3.0-or-later; BSD-3-Clause is the licence he chose for this reuse in this engine. Changes on our side: the grid's thumbnail method is not ported; a geometry group with fewer mesh names than headers is an error with a reason, and each unit's probe runs under its own `recover`.

## Tile helper (cmd/sdk-tiles)

`cmd/sdk-tiles` is a port of files of the Norftech edition of Filediver by IveConqueredAllTheChippy (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`, commit `f29fef015716`): `cmd/filediver-gui/widgets/previews/` (`unit_preview.go`, `unit_thumbnails.go`, `harness_export.go`, `viewport_lighting.go`, `viewport_transparency.go`, `unit_materials.go`, `common/`, the whole `materials/` folder with its shaders), `cmd/filediver-gui/glutils/`, the framebuffer part of `cmd/filediver-gui/widgets/gl_view.go` (as `glview`), and the helpers of `assembly_preview.go` the unit render uses (`support.go`). His copyright lines and the origin are in each file. In his repository the files are GPL-3.0-or-later and derive from Filediver (BSD-3-Clause); BSD-3-Clause is the licence he chose for this reuse in this engine. Changes on our side: all imgui drawing is cut, as are animation, riders, assembly, armour-set loading and the grid's tile sources (not in this helper); sizes use a plain `Vec2`; units draw in their bind pose until the skin bind is ported; the mesh functions live in `catalogue/probe` and are shared; the hidden OpenGL context is new (`ctx`). Small additions to his files for the helper: `UnitThumbnails.SetSize`, `.LastLoad` and `.ReleaseTextureData` (tile size per request, load time, and giving back textures between units, so memory does not grow over a whole build), and `materials.TextureUsed` (a hook that names each texture a material asks for, so the tile cache can tell which files a tile depends on). `cmd/sdk-tiles/meshread` is a copy of `loadMesh` and `LoadMeshes` from his `stingray/unit/unit.go` (same commit): vertex counts from the index buffer (a group's header count is not reliable), the `[4]float16` tangent items of capes, and bone indices remapped through the skeleton map. Without it armour pieces such as the winter warrior arm drew as spikes. The shared `stingray/unit`, and with it the export and the import, is unchanged; his `skin_bind.go` is not ported, because tiles draw in the bind pose and only his animation preview uses it. The LUT shader's random detail seed and the squid ruin instance seed, which his code draws at random for each run, are fixed at 0, so a tile is the same in every run (before, the same unit differed along the edges of its detail pattern from run to run, in his harness too). The speedtree mesh range and the normal lookup size are checked in `previews/r3.go`; `meshread` checks its counts against the GPU data before their counts size any allocation.

## Civilian skin palette (extractor/material/character_skin.go)

The rule that reads the skin colour from the indexed game palette (256 palette columns, read at v = 0.125) follows the Norftech edition's shader `cmd/filediver-gui/widgets/previews/materials/shaders/object.frag` (line 41), the same shader the tile helper port above uses (same repository and commit, `f29fef015716`). Only the rule is taken; the Go code is ours, with bounds-checked reads that warn on an error.
