# Norftech(tm) Edition Tools BFD

Two Blender add-ons that read a Helldivers 2 game folder and import its models and armour into Blender, with their materials. You browse and search the game's files from a panel in Blender's 3D View, pick one, and press **Import**.

| | **Norftech SDK** (full) | **Norftech SDK Lite** |
|---|---|---|
| Version | 0.4.0 | 0.3.3 |
| Zip | `norftech-sdk-0.4.0.zip` | `norftech-sdk-lite-0.3.3.zip` |
| What it is | Everything: the search list **and the Model Grid** (a picture for each model) | The quick tool: the search list and import, with no grid, no picture helper and no whole-game catalogue |
| Use it when | You want to browse by picture, folder and size | You already know what you want and want it fast |

You can install **both at once**. They have different names inside Blender, so they do not replace each other, and each keeps its own settings and its own cache folder. Both give the same imports: every import fix is in both.

- They only read the game folder you point them at. They never write to the game, never start it, and never talk to the network. What they import exists only in your Blender scene, so it cannot affect anyone else's game.
- Work with Blender 4.5 or newer, on Windows and on Linux (x86-64).
- Free software: the add-ons are GPL-3.0-or-later (see Credits and licences).
- The corresponding source of the engine programs inside the zips (GPL-3.0-or-later) is this repository at the tag of the release you downloaded.

## Install

1. Download the zip you want from the release page of this repository (`norftech-sdk-0.4.0.zip`, `norftech-sdk-lite-0.3.3.zip`, or both). Check its SHA-256 against `SHA256SUMS.txt`.
2. In Blender: *Edit → Preferences → Get Extensions → (down arrow, top right) → Install from Disk…*, pick the zip, and enable the extension. Do it once for each zip.
3. **Set the game folder in each add-on you installed.** Each add-on keeps its own preferences, so Lite does not see the folder you gave the full one. Open *Edit → Preferences → Add-ons*, open the add-on, and choose the Helldivers 2 folder that contains `data/` (for example the `Helldivers 2` folder inside your Steam library).

Notes:
- **Full 0.4.0 replaces 0.3.2.** It has the same Blender id as 0.3.x, so installing it over an older full version upgrades it. Lite is a separate add-on and does not replace anything.
- To uninstall, disable and remove the add-on in Preferences. Blender also deletes its folder under your Blender user folder (`extensions/.user/user_default/norftech_sdk/` for full, `norftech_sdk_lite` for Lite), with its catalogue, index and picture cache. If you only disable the add-on, the folder stays.

## Use: the search list (both add-ons)

Open the **Norftech** tab (full) or the **Norftech Lite** tab (Lite) in the 3D View sidebar (press `N` if the sidebar is hidden). When the panel first opens, the list is empty: press Enter in **Search** (an empty search is fine), or click another view, and the list fills.

The **Asset Search** panel has:

- **Search.** Type a name, part of a path, a type, a file hash or an archive hash, then press Enter. Words are combined: every word must match. In the Armour view, a kit number matches when you type all of it or its first digits.
- **View.** *Models*, *Armour* or *All files*. The list is complete: nothing is cut off, so you can scroll to every row. "Showing N of M" tells you how many rows match out of how many the view holds.
- **Filters.** Open *Filters* and tick values, like column filters in a spreadsheet. Inside one feature a row passes if it has any ticked value; across features it must pass every feature that has a tick. Models and All files: *Type*, *Name* (named or hash only), *Patched* (changed by an installed patch, or stock). Armour: *Kit kind* (Armour, Helmet, Cape) and *Name*. **Clear filters** unticks everything and leaves the search text alone.
- **Group.** None, Type or Name (Armour: None or Kit kind). Each group has a header with its row count. Click a header to fold or unfold the group; clicking a header never imports.
- **Sort.** Name, Hash or Type, with a reverse switch. Named rows come before rows that only have a hash. With groups, the sort applies inside each group.
- **Import.** Select a row and press *Import*, or double-click it. The details box shows the path, hash and archives. For armour you can leave out the matching helmet (**Helmet**) and include cape pieces (**Cape**, off by default). *Installed mods* lists the patches in your game folder. Imports use the stock game assets even when a patch changes the model.
- **Import all LODs** (new in 0.3.3 and 0.4.0; in both add-ons; off by default). A model can come in several levels of detail ("LODs"). With the box off you get only the highest-detail level. With it on, every level comes in: level 0 as before, and each lower level in its own collection `LOD1`, `LOD2`, … with objects named `<mesh>_lod<n>`. Only `LOD0` is visible; the others are hidden in the viewport and in renders, so you can switch them on one by one. Collision, shadow and culling meshes stay out either way (except the few shadow meshes under Known limits). The box is in the import panel and is kept in the add-on's preferences.

**Skeletons.** A model with a skeleton is imported with its armature object, but the bones are put in a hidden bone collection called *Imported bones* and drawn as sticks, so they do not clutter the viewport. The armature is listed in the Outliner. To see the bones, select the armature, open *Object Data Properties* (the green stick-figure tab), open *Bone Collections* and click the eye next to *Imported bones*.

If an import is stopped (for example by an undo, or by purging unused data from another window while it runs), the panel says so in plain words, and what was imported so far is removed.

From Blender's Python console you can also run the import operator with a unit hash from your build; separate several hashes with commas. The operator name carries the add-on's prefix, so it differs between full and Lite.

## Use: the Model Grid (full add-on only)

The **Model Grid** panel shows a picture tile for every model, so you can recognise a model by sight. Click a drawn tile to import that model.

- **Tabs.** Units, Levels, Buildings & large, Armour, Capes, Vehicles, No view; then All, New and changed, and Pinned and recent. Each tab shows its count, and a model's picture is drawn only when you look at it. **Large from** (5 to 200 m, default 20 m) sets how big a model must be to count as Buildings & large.
- **Folders.** Inside a tab, models sit in the game's own folder tree, with a breadcrumb you can click at every level. Models with no known name collect in an *Unnamed* folder per tab, grouped by archive.
- **Search, filters and sorts.** The same search as the list, plus tokens: `tab:`, `group:`, `folder:`, `archive:`, `size:`, `tris:`, `new:` and `unnamed:`; `-word` leaves a word out. Filters include Named only and Hide no preview. Sorts include Name, Folder, Triangles, All-LOD triangles, Model size and Size mismatch.
- **What the catalogue knows.** For every model the add-on keeps its size, triangle count (with and without the lower levels of detail), number of levels of detail, and, when a model can't be shown or imported cleanly, a plain reason. You use them to sort (Triangles, All-LOD triangles, Model size, Size mismatch), to filter and with the `size:` and `tris:` tokens. A model too large to draw unasked shows a placeholder with its size and triangle count until you click it.
- **Tiles.** A tile shows the picture, the model's name, "N archives" when the model is in more than one archive, an **Import** button and a star. A badge tells you when the picture and the import differ or the import may give nothing; a tile that can't be drawn says why in words. Clicking Import still imports.
- **Make tiles for…** queues pictures for the current view, folder, search result or chosen archives, behind what is on screen. **Stop tile helper** stops them.
- **Pinned and recent.** Star a model to pin it. The last 50 imports are remembered. After an import, a strip shows the other models in the same folder.

What the picture shows is what the import gives you, not the game's own full model: parts the import hides stay hidden in the tile.

**How it works.** The grid starts a helper program (`sdk-tiles`) that draws each picture off-screen with OpenGL 4.3, and stores the pictures in a cache folder under your Blender user folder. The first time you open a game build, the add-on builds a catalogue of it. Pictures are drawn on your own computer, once per game build; after a game update only changed models are drawn again. **No pictures are part of the release.** If the helper can't start (no OpenGL 4.3, the game folder can't be read, the cache folder can't be written), the tiles show the reason in words, and the search list and import keep working. The Lite add-on has none of this.

## Full or Lite

- **Lite** is the full add-on without the heavy parts: the picture grid and its tabs and tree, the tile helper with its graphics libraries and picture cache, and the whole-game catalogue pass. It adds no program besides the engine, draws nothing, and writes no catalogue. Everything that changes what an import gives is in both: the fixes below, and the "Import all LODs" box.
- **Full** has all of Lite, plus the grid.
- Both were built from one source tree. Where they share a file, it is the same file.
- Tested: the offline checks ran against game build 8.0.0, with Blender 5.2.5. The owner ran the full add-on on Windows with Blender 5.2.5 against game build 8.0.1.

## Build from source

Build on Linux with Python 3.11 or newer, Go 1.25.4, GCC and G++, the OpenGL and X11 development libraries, and the x86-64 MinGW-w64 GCC and G++ cross-compilers. Use a local Go module cache served as a file proxy for the offline build. From the top of this repository:

```
export NORFTECH_GOPROXY_DIR=/path/to/your/go/file/proxy
python3 tools/release.py --lite --out dist    # builds both zips: full and Lite
```

This builds the engine and the Model Grid tile helper from `engine/` for 64-bit Windows and Linux and writes `dist/norftech-sdk-<version>.zip` (Lite: `norftech-sdk-lite-<version>.zip`). The packer checks the source tree and all four executables against `engine-pin.json`. To refresh the pin after an intentional change, run `python3 tools/release.py --print-hashes --out dist` and save the printed JSON as `engine-pin.json`. Use the same C/C++ toolchain and development libraries to reproduce a pinned build. The zip's comment holds a hash of its sources.

## Run the tests

```
python3 -m unittest discover -s tests -v
```

This runs the tests that need nothing but Python. Some tests **skip** unless you set an environment variable, and a green run without them proves nothing about the code they cover:

- `NORFTECH_TEST_BLENDER=/path/to/blender` runs the tests that start Blender in the background (six tests, among them the packed-image, import-stopped and search-list tests). Without it they run only if a `blender` is on your PATH.
- `NORFTECH_TEST_LIVE_DATA=/path/to/game/folder` runs the engine's armour test against a real game folder (`cd engine && go test ./...`, which needs the same Go module folder as the build). That test is tied to game build `08b756f5`: on any other build it fails until its kit numbers are changed.

The panels need Blender and a game folder; try them in Blender after a change. The tile helper's own packages need a C compiler and fail to set up in a plain environment.

## Known limits

- **Lite builds its own index** of a game build the first time you use it with that build (it does not share the full add-on's cache), then opens in seconds.
- **Windows may warn** the first time the helper or engine starts: the programs are not signed.
- **The grid needs OpenGL 4.3.** The bundled Linux tile helper needs glibc 2.38 or newer. Without them the tiles show the reason and the list keeps working.
- **Civilian heads** import with a default skin colour (the default row of the game's skin palette). There is no skin-tone choice yet.
- **Pictures follow the import.** A model whose game data hides parts by name hides them in the tile, as in the import. Armour kits and vehicles are not assembled in the grid yet: armour pieces and vehicle parts get single-model tiles. Not in this release: stacks of variants, "Animated only" and "File size" filters, and a zoom picture.
- A few models (four found on game build 8.0.0) import a shadow mesh on top of the model that the grid's triangle count does not include. Delete it in Blender. A fix is planned.
- **Import all LODs** on a model with many levels brings in several copies of its meshes. They are hidden, but they use memory.
- The Armour list comes from a table inside the engine and may not match your game build. When it does not, the panel says so.
- Embedded skin and weapon paint tables reflect game version 8.0.0. Older builds may list variants that their local data does not contain.
- The 8.0.0 material reader cannot read dynamic-decal usage from shader metadata.
- Blender 4.5: a saved `.blend` can keep a few leftover bytes of the add-on's folder path inside a packed picture's record. Blender 4.5.17 writes memory it did not clear; Blender 5.2 does not. Nothing readable beyond that part of a path is written. If that matters to you, use Blender 5.2 or newer for files you share.
- Blender keeps every model you import in memory (about 24 MB per model in our tests), and in Rendered or Material Preview view every texture is also loaded onto the graphics card, hidden models included. After many imports Blender can run slowly or stop. Delete models you are done with, and save the file before you load many.
- Very few units still import with no mesh because the game data lists only their lower detail levels (for example one armour kit torso).
- Capes can be listed but not imported yet.
- Very large models take a while: the panel says "Blender will pause for a few seconds…" while it builds them, and one model (the ICBM silo) asks for confirmation because it takes about 20 seconds.

## Support Norftech
If you like my work, consider supporting me on [Ko-fi](https://ko-fi.com/fatchippyman).
Every donation goes straight to Norftech R&D (mostly chippy teas). Up the Norf.


## Credits and licences

- The add-ons' own code is GPL-3.0-or-later (`LICENSE`). The engine in `engine/` keeps its BSD-3-Clause licence (`engine/LICENSE`) except its two name lists from IveConqueredAllTheChippy, which are GPL-3.0-or-later; engines built from it are GPL-3.0-or-later. Third-party notices are in `NOTICES.md`, and where each part came from is in `SOURCES.md`.
- **Filediver** and its contributors (`https://github.com/xypwn/filediver`): the base of the engine, and the building shader. Filediver credits vgmstream and ww2ogg for Wwise decoding code, ImageMagick for DDS code, and wc-duck/datalibrary for DataLibrary format work.
- **The Norftech edition of Filediver** (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`, by IveConqueredAllTheChippy): the Model Grid's tile helper uses its rendering and mesh-reading code (BSD-3-Clause), ported into this engine. The ported files are listed in `NOTICES.md` (full add-on). The tile helper also links cimgui-go and Dear ImGui (MIT), GLFW (zlib), go-gl/gl (MIT) and go-gl/mathgl (BSD-3-Clause) and the MinGW-w64 runtime; their notices are in `NOTICES.md`.
- **HD2SDK Community Edition** (`https://github.com/Boxofbiscuits97/HD2SDK-CommunityEdition`) and its maintainer, **Boxofbiscuits97** ("BiscuitDev", `https://github.com/Boxofbiscuits97`): the format work this project's readers were written from. The "Import all LODs" option and its `_lod<n>` naming follow its "Import LODs" option (commit `464acd1ec38d`); no code was copied. The maintainer gave permission to reuse the format work if the source is credited, in this exchange (the asker's name is covered; see `SOURCES.md`):

  ![The HD2SDK Community Edition maintainer's reply about reusing the code](docs/maintainer-permission-chat.png)

  The maintainer's GitHub profile:

  [![Boxofbiscuits97 on GitHub](docs/maintainer-github-profile.png)](https://github.com/Boxofbiscuits97)
- **Helldivers 2 armour shader:** original shader by @thejudsub, from The Helldivers Archive Discord server. The Filediver developers added camo patterns, dynamic decals, emissive and transparency. These add-ons use their version with further changes.
- **Name lists:** Hellextractor by Xaymar, hd2-name-db by DTZxPorter, and the Helldivers 2 Hashlist by HW12Dev; and further names found by name guessing, by **IveConqueredAllTheChippy** (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`), in `engine/hashes/norftech_names.txt` and `norftech_thinhashes.txt`. The other lists in `engine/hashes/` are Filediver's, merged with names this project already had.
- **The crew** (role, pseudonym): Planner, Big 'enry; Writer, Wazza; Auditor, Baz; Researcher, Big Dave; Consolidator, Joff; HID, Clive. The owner, IveConqueredAllTheChippy, set the aims, ran the tests on his own computer and made every decision.

*Helldivers 2 is a trademark of its owners. This project is not affiliated with or endorsed by them. It contains no game files, apart from 21 packed settings tables that upstream Filediver carries and builds into the engine (`engine/datalibrary/`). The add-ons use 9 of them: every model export loads them, and the armour list and the mount names fall back to them when your game's own tables can't be read. The tile pictures are drawn on your computer from your own game files and are not shared by the release.*

*The crew named above are AI agents, orchestrated with Multica (`https://github.com/multica-ai/multica`), which we recommend.*
