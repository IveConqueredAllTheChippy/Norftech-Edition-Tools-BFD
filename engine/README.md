# Norftech SDK engine

The Norftech SDK uses this Go program to read Helldivers 2 assets offline and export models for Blender. The repository also carries Filediver's command-line exporter.

Build the SDK engine with Go and a local module cache. Run `CGO_ENABLED=0 go build -mod=readonly ./cmd/sdk-engine` from the repository root. The add-on's release build checks a hash of this folder's content and the hashes of the executables it builds (`tools/release.py` beside this folder).

`sdk-engine index --game <folder> --out <cache>` builds or reuses a searchable index of stock assets. `sdk-engine mods --game <folder>` lists the contents of installed patches. The SDK uses `sdk-engine serve --stdio` for successive exports from a single process.

See [FORK.md](FORK.md) for provenance and [LICENSE](LICENSE) for the licence.

**Licences.** The source is BSD-3-Clause (Filediver contributors), except `hashes/norftech_names.txt` and `hashes/norftech_thinhashes.txt`, which are GPL-3.0-or-later (copyright IveConqueredAllTheChippy; see the header of each file). A built engine embeds those two lists, so built engines are distributed under GPL-3.0-or-later, with the BSD-3-Clause notice kept for the upstream code.
