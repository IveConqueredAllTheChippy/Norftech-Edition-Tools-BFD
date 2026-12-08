"""Check that two offline SDK-engine exports of the same units produce the same files."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile


def snapshot(engine, game, unit, staging):
    manifest = Path(subprocess.check_output(
        [engine, "export-glb", "--game", game, "--unit", unit, "--out", staging],
        text=True,
    ).strip())
    metadata = json.loads(manifest.read_text(encoding="utf-8"))
    metadata.pop("seconds")
    files = {}
    for path in manifest.parent.rglob("*"):
        if path.is_file() and path != manifest:
            with path.open("rb") as stream:
                files[path.relative_to(manifest.parent).as_posix()] = hashlib.file_digest(stream, "sha256").hexdigest()
    return metadata, files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument("game", type=Path, help="directory of an offline game build")
    parser.add_argument("unit", help="unit hash or a comma-separated list of hashes")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as staging:
        engine, game = args.engine.resolve(), args.game.resolve()
        first_manifest, first_files = snapshot(engine, game, args.unit, staging)
        second_manifest, second_files = snapshot(engine, game, args.unit, staging)
    changed = sorted(
        name for name in first_files.keys() | second_files.keys()
        if first_files.get(name) != second_files.get(name)
    )
    if first_manifest != second_manifest:
        changed.append("manifest.json (excluding timings)")
    if changed:
        parser.exit(1, "Export files differ: " + ", ".join(changed) + "\n")
    print(f"Both exports match across {len(first_files)} files and the manifest (excluding timings).")


if __name__ == "__main__":
    main()
