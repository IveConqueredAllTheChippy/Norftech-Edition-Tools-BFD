"""Build and package the Norftech SDK for offline Blender installs."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import shutil
import tempfile
import tomllib
import zipfile


ROOT = Path(__file__).resolve().parents[1]
SOURCE_FILES = {
    "addon/__init__.py": "__init__.py",
    "addon/armour.py": "armour.py",
    "addon/blender_manifest.toml": "blender_manifest.toml",
    "addon/engine.py": "engine.py",
    "addon/building.py": "building.py",
    "addon/gltf_guard.py": "gltf_guard.py",
    "addon/model.py": "model.py",
    "addon/panel.py": "panel.py",
    "addon/search.py": "search.py",
    "addon/textures.py": "textures.py",
    "addon/shaders.py": "shaders.py",
    "addon/shaders/armour.blend": "shaders/armour.blend",
    "addon/shaders/building.blend": "shaders/building.blend",
}
DOCS = ("README.md", "NOTICES.md", "LICENSE")


def zip_name():
    manifest = ROOT / "addon" / "blender_manifest.toml"
    try:
        return f"norftech-sdk-{tomllib.loads(manifest.read_text(encoding='utf-8'))['version']}.zip"
    except (OSError, KeyError, ValueError) as error:
        raise ValueError("Could not read the add-on's version from addon/blender_manifest.toml") from error
SYSTEMS = {"linux": "sdk-engine-linux-amd64", "windows": "sdk-engine-windows-amd64.exe"}


def tree_hash(root):
    """One SHA-256 over every file's path and content below root, ignoring .git."""
    digest = hashlib.sha256()
    files = sorted(path for path in root.rglob("*") if path.is_file() and ".git" not in path.relative_to(root).parts)
    for path in files:
        if path.is_symlink():
            raise ValueError("The engine folder must hold regular files only")
        with path.open("rb") as file:
            content = hashlib.file_digest(file, "sha256").hexdigest()
        digest.update(f"{path.relative_to(root).as_posix()}\0{content}\n".encode())
    return digest.hexdigest()


def go_environment(work, system):
    environment = dict(os.environ, GOOS=system, GOARCH="amd64", CGO_ENABLED="0",
                       GOTOOLCHAIN="local", GOWORK="off", GOFLAGS="", GOSUMDB="off",
                       GOCACHE=str(work / "build-cache"), GOMODCACHE=str(work / "module-cache"))
    proxy_dir = os.environ.get("NORFTECH_GOPROXY_DIR")
    if not proxy_dir:
        raise ValueError("Set NORFTECH_GOPROXY_DIR to your local Go file proxy directory")
    proxy = Path(proxy_dir).expanduser().resolve()
    if not proxy.is_dir():
        raise ValueError("NORFTECH_GOPROXY_DIR must name an existing directory")
    environment["GOPROXY"] = proxy.as_uri()
    return environment


def build(engine, expected_tree, version, work):
    if not engine.is_dir():
        raise ValueError("The engine folder was not found")
    tree = tree_hash(engine)
    if expected_tree is not None and tree != expected_tree:
        raise ValueError("The engine folder differs from engine-pin.json")
    src = work / "engine"
    shutil.copytree(engine, src, ignore=shutil.ignore_patterns(".git"))
    paths = {}
    hashes = {}
    for system, executable in SYSTEMS.items():
        env = go_environment(work, system)
        actual = subprocess.check_output(["go", "env", "GOVERSION"], env=env, text=True).strip()
        if actual != version:
            raise ValueError(f"Expected {version}, got {actual}")
        target = work / executable
        subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
                        "-ldflags", f"-X main.indexEngineCommit={tree}",
                        "-o", str(target), "./cmd/sdk-engine"], cwd=src, env=env, check=True)
        with target.open("rb") as binary:
            hashes[system] = hashlib.file_digest(binary, "sha256").hexdigest()
        paths["bin/" + executable] = target
    return paths, hashes, tree


def check_source(root):
    actual = {
        path.relative_to(root).as_posix()
        for path in (root / "addon").rglob("*")
        if (path.is_file() or path.is_symlink()) and "__pycache__" not in path.relative_to(root).parts
    }
    if actual != SOURCE_FILES.keys():
        raise ValueError("Add-on files differ from the release list: " + ", ".join(sorted(actual ^ SOURCE_FILES.keys())))


def source_hash(files):
    """Name the exact sources of a zip in its comment: a hash of every packed non-binary file."""
    digest = hashlib.sha256()
    for name, source in sorted(files.items()):
        if not name.startswith("bin/"):
            digest.update(f"{name}\0{hashlib.sha256(source.read_bytes()).hexdigest()}\n".encode())
    return "sources-sha256:" + digest.hexdigest()


def write_zip(out, files, comment):
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=out, prefix=".norftech-", delete=False) as tmp:
        staging = Path(tmp.name)
    try:
        with zipfile.ZipFile(staging, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as archive:
            archive.comment = comment.encode("ascii")
            for name, source in sorted(files.items()):
                meta = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
                meta.create_system = 3
                meta.external_attr = 0o100644 << 16
                archive.writestr(meta, source.read_bytes(), compress_type=zipfile.ZIP_DEFLATED, compresslevel=6)
        staging.replace(out / zip_name())
    finally:
        staging.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--engine", type=Path, default=ROOT / "engine",
                        help="the engine source folder (default: engine/ beside addon/)")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--print-hashes", action="store_true",
                        help="print the engine folder's hash and the built executables' hashes")
    args = parser.parse_args()
    if not args.print_hashes:
        (args.out / zip_name()).unlink(missing_ok=True)
    check_source(ROOT)
    pin_file = ROOT / "engine-pin.json"
    pin = json.loads(pin_file.read_text(encoding="utf-8"))
    with tempfile.TemporaryDirectory(dir=os.environ.get("NORFTECH_BUILD_TMP")) as temp:
        work = Path(temp)
        files, hashes, tree = build(args.engine, None if args.print_hashes else pin["engine_tree_sha256"],
                                    pin["go"], work)
        if args.print_hashes:
            print(json.dumps({"engine_tree_sha256": tree, "sha256": hashes}, indent=2))
            return
        if hashes != pin["sha256"]:
            raise ValueError("Built engine checksums differ from engine-pin.json")
        files.update({name: ROOT / source for source, name in SOURCE_FILES.items()})
        files.update({name: ROOT / name for name in DOCS})
        files["LICENSE.filediver"] = args.engine / "LICENSE"
        files[pin_file.name] = pin_file
        write_zip(args.out, files, source_hash(files))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Release failed: {exc}")
