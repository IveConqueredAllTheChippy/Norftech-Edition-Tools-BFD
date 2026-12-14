# Norftech(tm) Edition Tools BFD

A Blender add-on called **Norftech SDK** (in Blender's extension list) that reads a Helldivers 2 game folder and imports its models and armour into Blender, with their materials. You browse and search the game's files from a panel in Blender's 3D View, pick one, and press **Import**.

- It only reads the game folder you point it at. It never writes to the game, never starts it, and never talks to the network. What it imports exists only in your Blender scene, so it cannot affect anyone else's game.
- Works with Blender 4.5 or newer, on Windows and on Linux (x86-64).
- Free software: the add-on is GPL-3.0-or-later (see Credits and licences).
- Source: `https://github.com/IveConqueredAllTheChippy/Norftech-tm-Edition-Tools-BFD`, tag `0.3.0`. That is the corresponding source of the engine programs inside the add-on zip, which are GPL-3.0-or-later.

## Install

1. Download `norftech-sdk-0.3.0.zip` (the add-on, from the release page of this repository).
2. In Blender: *Edit → Preferences → Get Extensions → (down arrow, top right) → Install from Disk…* and pick the zip. Enable the extension. Version 0.3.0 installs over 0.2.0.
3. In the extension's preferences, choose the Helldivers 2 folder that contains `data/` (for example the `Helldivers 2` folder inside your Steam library).

## Use

Open the **Norftech** tab in the 3D View sidebar (press `N` if the sidebar is hidden). When the panel first opens, the list is empty: press Enter in **Search** (an empty search is fine), or click another view, and the list fills.

The **Asset Search** panel has:

- **Search.** Type a name, part of a path, a type, a file hash or an archive hash, then press Enter. Words are combined: every word must match. In the Armour view, a kit number matches when you type all of it or its first digits.
- **View.** *Models*, *Armour* or *All files*. The list is complete: nothing is cut off, so you can scroll to every row. "Showing N of M" tells you how many rows match out of how many the view holds.
- **Filters.** Open *Filters* and tick values, like column filters in a spreadsheet. Inside one feature a row passes if it has any ticked value; across features it must pass every feature that has a tick. Models and All files: *Type*, *Name* (named or hash only), *Patched* (changed by an installed patch, or stock). Armour: *Kit kind* (Armour, Helmet, Cape) and *Name*. **Clear filters** unticks everything and leaves the search text alone.
- **Group.** None, Type or Name (Armour: None or Kit kind). Each group has a header with its row count. Click a header to fold or unfold the group; clicking a header never imports.
- **Sort.** Name, Hash or Type, with a reverse switch. Named rows come before rows that only have a hash. With groups, the sort applies inside each group.
- **Import.** Select a row and press *Import*, or double-click it. The details box shows the path, hash and archives. For armour you can leave out the matching helmet (**Helmet**) and include cape pieces (**Cape**, off by default). *Installed mods* lists the patches in your game folder. Imports use the stock game assets even when a patch changes the model.

**Skeletons.** A model with a skeleton is imported with its armature object, but the bones are put in a hidden bone collection called *Imported bones* and drawn as sticks, so they do not clutter the viewport. The armature is listed in the Outliner. To see the bones, select the armature, open *Object Data Properties* (the green stick-figure tab), open *Bone Collections* and click the eye next to *Imported bones*.

If an import is stopped (for example by an undo, or by purging unused data from another window while it runs), the panel says so in plain words, and what was imported so far is removed.

From Blender's Python console you can also run `bpy.ops.norftech.import_unit(unit="0x…")` with a unit hash from your build; separate several hashes with commas.

## Build from source

You need Python 3.11 or newer, Go 1.25.4, and a local Go module cache served as a file proxy (the build runs offline). From the top of this repository:

```
export NORFTECH_GOPROXY_DIR=/path/to/your/go/file/proxy
python3 tools/release.py --out dist
```

This builds the engine in `engine/` for Windows and Linux and writes `dist/norftech-sdk-<version>.zip`. The build refuses to run if the `engine/` folder differs from the content hash in `engine-pin.json` or if a built engine's checksum differs from the pin. After you change the engine on purpose, run `python3 tools/release.py --print-hashes --out dist` and put the printed values in `engine-pin.json`. The zip's comment holds a hash of its sources.

## Run the tests

```
python3 -m unittest discover -s tests -v
```

The panel's own code (`addon/panel.py`) has no automated test beyond the import-stopped messages and the rule for when an import waits; it needs Blender and a game folder, so try it in Blender after a change.

This runs the tests that need nothing but Python. Two kinds of test **skip** unless you set an environment variable, and a green run without them proves nothing about the code they cover:

- `NORFTECH_TEST_BLENDER=/path/to/blender` runs the tests that start Blender in the background (the packed-image test and the import-stopped message test). Without it they run only if a `blender` is on your PATH.
- `NORFTECH_TEST_LIVE_DATA=/path/to/game/folder` runs the engine's armour test against a real game folder (`cd engine && go test ./...`, which needs the same Go module folder as the build). That test is tied to game build `08b756f5`: on any other build it fails until its kit numbers are changed.

## Known limits

- The Armour list comes from a table inside the engine and may not match your game build. When it does not, the panel says so.
- Embedded skin and weapon paint tables reflect game version 8.0.0. Older builds may list variants that their local data does not contain.
- The 8.0.0 material reader cannot read dynamic-decal usage from shader metadata.
- Blender 4.5: a saved `.blend` can keep a few leftover bytes of the add-on's folder path inside a packed picture's record. Blender 4.5.17 writes memory it did not clear; Blender 5.2 does not. Nothing readable beyond that part of a path is written. If that matters to you, use Blender 5.2 or newer for files you share.
- Blender keeps every model you import in memory (about 24 MB per model in our tests), and in Rendered or Material Preview view every texture is also loaded onto the graphics card, hidden models included. After many imports Blender can run slowly or stop. Delete models you are done with, and save the file before you load many.
- Capes can be listed but not imported yet.
- Very large models take a while: the panel says "Blender will pause for a few seconds…" while it builds them, and one model (the ICBM silo) asks for confirmation because it takes about 20 seconds.

## Support Norftech
If you like my work, consider supporting me on [Ko-fi](https://ko-fi.com/fatchippyman).
Every donation goes straight to Norftech R&D (mostly chippy teas). Up the Norf.

## Credits and licences

- The add-on's own code is GPL-3.0-or-later (`LICENSE`). The engine in `engine/` keeps its BSD-3-Clause licence (`engine/LICENSE`) except its two name lists from IveConqueredAllTheChippy, which are GPL-3.0-or-later; engines built from it are GPL-3.0-or-later. Third-party notices are in `NOTICES.md`, and where each part came from is in `SOURCES.md`.
- **Filediver** and its contributors (`https://github.com/xypwn/filediver`): the base of the engine, and the building shader. Filediver credits vgmstream and ww2ogg for Wwise decoding code, ImageMagick for DDS code, and wc-duck/datalibrary for DataLibrary format work.
- **HD2SDK Community Edition** (`https://github.com/Boxofbiscuits97/HD2SDK-CommunityEdition`) and its maintainer, **Boxofbiscuits97** ("BiscuitDev", `https://github.com/Boxofbiscuits97`): the format work this project's readers were written from. The maintainer gave permission to reuse it if the source is credited, in this exchange (the asker's name is covered; see `SOURCES.md`):

  ![The HD2SDK Community Edition maintainer's reply about reusing the code](docs/maintainer-permission-chat.png)

  The maintainer's GitHub profile:

  [![Boxofbiscuits97 on GitHub](docs/maintainer-github-profile.png)](https://github.com/Boxofbiscuits97)
- **Helldivers 2 armour shader:** original shader by @thejudsub, from The Helldivers Archive Discord server. The Filediver developers added camo patterns, dynamic decals, emissive and transparency. This add-on uses their version with further changes.
- **Name lists:** Hellextractor by Xaymar, hd2-name-db by DTZxPorter, and the Helldivers 2 Hashlist by HW12Dev; and further names found by name guessing, by **IveConqueredAllTheChippy** (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`), in `engine/hashes/norftech_names.txt` and `norftech_thinhashes.txt`. The other lists in `engine/hashes/` are Filediver's, merged with names this project already had.
- **The crew** (role, pseudonym): Planner, Big 'enry; Writer, Wazza; Auditor, Baz; Researcher, Big Dave; Consolidator, Joff; HID, Clive. The owner, IveConqueredAllTheChippy, set the aims, ran the tests on his own computer and made every decision.

*Helldivers 2 is a trademark of its owners. This project is not affiliated with or endorsed by them. It contains no game files, apart from 21 packed settings tables that upstream Filediver carries and builds into the engine (`engine/datalibrary/`). The add-on uses 9 of them: every model export loads them, and the armour list and the mount names fall back to them when your game's own tables can't be read.*

*The crew named above are AI agents, orchestrated with Multica (`https://github.com/multica-ai/multica`), which we recommend.*
