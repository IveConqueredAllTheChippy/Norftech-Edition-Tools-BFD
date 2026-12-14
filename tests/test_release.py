import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


TOOLS = Path(__file__).resolve().parents[1] / "tools"


class ReleaseTests(unittest.TestCase):
    def test_engine_errors_leave_no_zip(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tools = root / "tools"
            tools.mkdir()
            script = tools / "release.py"
            shutil.copyfile(TOOLS / script.name, script)
            for name in ("__init__.py", "armour.py", "blender_manifest.toml", "engine.py", "building.py",
                         "gltf_guard.py", "model.py", "panel.py", "search.py", "textures.py", "shaders.py",
                         "shaders/armour.blend", "shaders/building.blend"):
                path = root / "addon" / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b'version = "9.9.9"\n' if name.endswith(".toml") else b"")
            pin = {"engine_tree_sha256": "0" * 64, "go": "go0", "sha256": {}}
            (root / "engine-pin.json").write_text(json.dumps(pin), encoding="utf-8")
            engine = root / "engine"
            out = root / "dist"
            out.mkdir()
            archive = out / "norftech-sdk-9.9.9.zip"
            command = [sys.executable, str(script), "--out", str(out)]

            def check_failure(message, stale_removed=True):
                archive.write_bytes(b"stale archive")
                result = subprocess.run(command, capture_output=True, text=True, env={**os.environ, "NORFTECH_GOPROXY_DIR": str(root)})
                self.assertEqual(result.returncode, 1, result.stderr)
                self.assertIn(message, result.stderr)
                self.assertNotIn("Traceback", result.stderr)
                self.assertEqual(archive.exists(), not stale_removed)  # no version, no name to remove

            with self.subTest("no engine folder"):
                check_failure("The engine folder was not found")

            engine.mkdir()
            (engine / "main.go").write_text("package main\n", encoding="utf-8")
            with self.subTest("engine differs from the pin"):
                check_failure("The engine folder differs from engine-pin.json")

            manifest = root / "addon" / "blender_manifest.toml"
            manifest.rename(root / "manifest.saved")
            with self.subTest("no manifest"):
                check_failure("Could not read the add-on's version", stale_removed=False)
            (root / "manifest.saved").rename(manifest)

            (root / "addon" / "extra.py").write_bytes(b"")
            with self.subTest("add-on files differ from the list"):
                check_failure("Add-on files differ from the release list: addon/extra.py")

    def test_compiled_files_do_not_stop_the_build(self):
        sys.path.insert(0, str(TOOLS))
        try:
            import release
        finally:
            sys.path.remove(str(TOOLS))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name in release.SOURCE_FILES:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b"")
            cache = root / "addon" / "__pycache__"
            cache.mkdir()
            (cache / "search.cpython-313.pyc").write_bytes(b"")
            release.check_source(root)
