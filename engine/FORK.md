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
