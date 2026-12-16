# Patch notes: Norftech(tm) Edition Tools BFD 0.4.0 (full) and 0.3.3 (Lite)

These notes cover what changed since 0.3.2 (the last published version). 0.4.0 is the full add-on "Norftech SDK"; 0.3.3 is the new, smaller add-on "Norftech SDK Lite". Install either, or both side by side (README, "Install").

## Release text for the GitHub release page

```
Norftech(tm) Edition Tools BFD: two Blender add-ons that import Helldivers 2 models and armour from your own game folder. Blender 4.5 or newer, Windows and Linux (x86-64).

- norftech-sdk-0.4.0.zip: "Norftech SDK", the full add-on. New: the Model Grid, a picture for every model, with tabs, folders, filters and search tokens.
- norftech-sdk-lite-0.3.3.zip: "Norftech SDK Lite", the quick tool: the search list and import, none of the heavy parts. It installs beside the full add-on. Lite 0.3.3 continues the 0.3.x line.

Install: in Blender, Edit > Preferences > Get Extensions > (down arrow) > Install from Disk, and pick a zip. Then set the Helldivers 2 folder in each add-on's preferences (each keeps its own).

SHA-256:
  norftech-sdk-0.4.0.zip           9bc3377e81937d5338c47b1eafe83812cc4979bc56b0d92a153c3f9affff08de
  norftech-sdk-lite-0.3.3.zip      2f4225eb64cd1c5db807b6ff92f39b1f7a9a4699607d2a0fb9d57b65dd93ae5b

Source: the engine programs inside the zips are GPL-3.0-or-later. Their corresponding source is this repository at the tag of this release.

What is new, what is fixed and the known limits are in CHANGES.md and README.md. Credits and licences are in README.md, NOTICES.md and SOURCES.md. The add-ons contain no game files, apart from 21 packed settings tables that upstream Filediver carries (engine/datalibrary/); the tile pictures are drawn on your computer and are not part of the release.
```

## 0.4.0, Norftech SDK (full)

### New

- **Model Grid.** A picture tile for every model, drawn on your computer by a helper program, once per game build. Click a tile to import the model.
  - Ten tabs: Units, Levels, Buildings & large, Armour, Capes, Vehicles, No view, All, New and changed, Pinned and recent, each with its count. "Large from" (5 to 200 m) sets the Buildings & large line.
  - A folder tree and a clickable breadcrumb inside each tab, following the game's own folders. Models without a name collect in an Unnamed folder per tab, grouped by archive.
  - The search of the list, plus tokens (`tab:`, `group:`, `folder:`, `archive:`, `size:`, `tris:`, `new:`, `unnamed:`) and `-word` to leave a word out; filters (Named only, Hide no preview) and facets; sorts by Name, Folder, Triangles, All-LOD triangles, Model size and Size mismatch.
  - **Make tiles for…** a view, folder, search result or archives, queued behind what is on screen; **Stop tile helper**.
  - Pinned models and the last 50 imports; after an import, the other models of the same folder.
  - A model too large to draw unasked shows a placeholder with its size and triangle count until you click it. A tile that cannot be drawn, or whose import may differ from the picture or give nothing, says why. On a tile for a piece found in several archives, the Import button's tooltip explains that those archives can give it different looks and that importing the kit from the search panel gives the kit's own look.
- **A catalogue of the game build** (built the first time you open a build): size, triangle count, levels of detail and reason for each model. It drives the grid's sorts, filters and tokens.
- The tile cache, the catalogue and the helper's temporary files all live under the add-on's folder in your Blender user folder. Uninstalling the add-on in Blender removes them too; only disabling keeps them.

### Same as 0.3.3 (shared with Lite)

See the 0.3.3 list below. Everything that changes what an import gives is in both add-ons.

### Requirements added by the grid

- The tile helper needs **OpenGL 4.3**; the bundled Linux helper needs **glibc 2.38 or newer**. If it cannot start, the tiles show the reason in words, and the list and import keep working.
- The Windows programs are not signed, so Windows may warn the first time they start.

## 0.3.3, Norftech SDK Lite (new add-on)

Lite is a new add-on beside the full one, with its own name, its own sidebar tab ("Norftech Lite"), its own settings and its own cache folder. It is the 0.3.2 layout: search, browse list, filters and groups, and import. It has no Model Grid, no tile helper, no catalogue pass and no extra program besides the engine. Its zip is about half the size of the full one. Set its game folder once in its own preferences.

### New in Lite and in full

- **Import all LODs** checkbox (off by default). Off: one model, its highest level of detail. On: every level of detail comes in, lower levels in collections `LOD1`, `LOD2`, … with objects named `<mesh>_lod<n>`, and only `LOD0` visible. Collision, shadow and culling meshes stay out either way (except the few shadow meshes under Known limits). The option and its naming follow HD2SDK Community Edition's "Import LODs" option; no code was copied.
- **Civilian heads** import with a skin colour (before, they came in with no colours). This uses the default row of the game's skin palette; there is no skin-tone choice yet.

### Fixed

- **Models that imported every level of detail stacked in one place** (for example the hive lord, some rubble and cars, and the civilian heads) now import one level, the one with the most detail. On game build 8.0.0 this changes 59 of the 8,138 models. Apart from them and the skin colour of the civilian parts, no model imports differently.

## Not in Lite on purpose

The Model Grid, its tabs and tree, the tile helper and cache, and the catalogue pass. If you want those, install the full add-on; the two do not interfere.

## Known limits

Same list for both add-ons unless it names the grid. The README, "Known limits", is the full text.

- Lite builds its own index of each game build once, separate from the full add-on's.
- Windows may warn on first start; the helper and engine are not signed.
- Grid: needs OpenGL 4.3; Linux helper needs glibc 2.38 or newer.
- A few models (four found on game build 8.0.0) import a shadow mesh on top of the model that the grid's triangle count does not include. Delete it in Blender. A fix is planned.
- Heads have a default skin colour and no tone choice.
- Armour kits and vehicles are not assembled in the grid; their parts get single-model tiles. No stacks of variants, no "Animated only" or "File size" filters, no zoom picture yet.
- A model whose game data hides parts by name hides them in the tile as in the import.
- Capes can be listed but not imported yet.
- Blender holds every imported model in memory (about 24 MB each in our tests); after many imports it can slow down. Delete models you are done with.
- Very few units import with no mesh because the game data lists only their lower levels.
- Tested offline against game build 8.0.0 (Blender 5.2.5); the owner ran the full add-on on Windows against 8.0.1.

## Install both side by side

1. Install `norftech-sdk-0.4.0.zip` (Install from Disk). If you have 0.3.2, this upgrades it.
2. Install `norftech-sdk-lite-0.3.3.zip` the same way. Both are listed as "Norftech SDK" and "Norftech SDK Lite", each with its own sidebar tab.
3. Set the Helldivers 2 folder in the preferences of **each**.
4. Use whichever panel suits the job. Disabling one leaves the other working.
