"""Run the glTF output group guard regression in Blender when available."""

from pathlib import Path
import os
import shutil
import subprocess
import unittest


class GltfGuardTests(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender"),
                         "Blender is required for the glTF guard test")
    def test_old_output_group_no_longer_fails_the_import(self):
        blender = os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender")
        script = Path(__file__).with_name("blender_gltf_guard.py")
        result = subprocess.run(
            [blender, "-b", "--factory-startup", "--python-exit-code", "1", "--python", str(script)],
            capture_output=True, text=True, timeout=120,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
