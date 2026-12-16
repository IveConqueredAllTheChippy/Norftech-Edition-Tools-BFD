# Sources and permissions

This page records where the code and data in this repository came from, and on what terms.

## Upstream projects

- **HD2SDK Community Edition**, `https://github.com/Boxofbiscuits97/HD2SDK-CommunityEdition`, commit `ed4a05e7e39a`. The source has no licence file. Its maintainer replied to a question about reuse in a private chat: “I mean pretty much if you just attribute source properly it's pretty much fine with me. I do have to ask, what do you plan to work on with it?” That is the permission this project relies on, and the reason the credits below name the upstream authors. The format files in `formats/` were written new from the file formats, using that source as a reference; they carry no text from it except where the table below says "carried as text". The same exchange is shown as a picture in `docs/maintainer-permission-chat.png` (the asker's name is covered), and in the README's credits, with the maintainer's GitHub profile (`docs/maintainer-github-profile.png`).
- **Filediver**, `https://github.com/xypwn/filediver`, v0.7.70, commit `4ecdc30694b18ec7aa264c867affc420da4ed1ef`, BSD-3-Clause (copyright Filediver contributors). The engine in `engine/` starts from a source snapshot of it. See `engine/FORK.md` for what was left out and what was changed, and `engine/LICENSE` for the licence.
- **Armour shader**, from Filediver's `scripts/resources/Helldivers2 shader script v1.0.6-1.py` and `Helldivers2 Shader v1.0.5.blend` at that same commit. The shader has no stated licence. It is carried with its original attribution (see `README.md`, Credits).
- **Name lists** in `engine/hashes/`: `hashes.txt` and `thinhashes.txt` are the lists of Filediver (commit `33b9d68a0b4e`; Hellextractor by Xaymar, hd2-name-db by DTZxPorter and the Helldivers 2 Hashlist by HW12Dev, by way of Filediver) merged with the names this project already had. `norftech_names.txt` and `norftech_thinhashes.txt` hold the names found by IveConqueredAllTheChippy (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`, GPL-3.0-or-later) that are not in those lists.

## What each part was taken from

| Part | Our file | Source file | Carried as text, or written new from the format | Upstream commit | Lines | Upstream authors (commits) |
|---|---|---|---|---|---|---|
| Stream reader | `formats/stream.py` | none | Written new | n/a | n/a | this project |
| State machine format | `formats/state_machine.py` | `stingray/state_machine.py` (HD2SDK Community Edition) | Written new from the format | `ed4a05e7e39a` | 1–375 | evie 7, biscuitdev 1 |
| Bones format | `formats/bones.py` | `stingray/bones.py` (HD2SDK Community Edition) | Written new from the format | `ed4a05e7e39a` | 1–47 | evie 3, biscuitdev 2 |
| Type ids | `formats/type_ids.py` | `utils/constants.py` (HD2SDK Community Edition) | Carried as text | `ed4a05e7e39a` | 1–98 | biscuitdev 5, evie 2, martes 1 |
| Armour shader | `addon/armour.py`, `addon/shaders/armour.blend` | Filediver armour shader script and library | Adapted from Filediver | `4ecdc30694b1` | n/a | @thejudsub, Filediver developers |
| Building shader | `addon/building.py`, `addon/shaders/building.blend` | Filediver building loader and shader library | Adapted from Filediver, BSD-3-Clause | `4ecdc30694b1` | n/a | Filediver contributors |

Parts not listed in the table were written for this project.

The 'Import all LODs' option and its `_lod<n>` naming follow HD2SDK Community Edition's 'Import LODs' option (https://github.com/Boxofbiscuits97/HD2SDK-CommunityEdition, commit `464acd1ec38d`); no code was copied.
