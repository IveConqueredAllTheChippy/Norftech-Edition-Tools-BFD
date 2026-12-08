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
- Load the default camo texture for armour without its own.

The two lists `hashes/norftech_names.txt` and `hashes/norftech_thinhashes.txt` hold names found by name guessing by IveConqueredAllTheChippy (`https://github.com/IveConqueredAllTheChippy/filediver_Norftech-Edition`), as far as they are not already in the lists beside them. They are GPL-3.0-or-later; the upstream lists stay BSD-3-Clause.
