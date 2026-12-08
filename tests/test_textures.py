"""Run the packed image regression in Blender when available."""

from pathlib import Path
import os
import shutil
import subprocess
import unittest


class BlenderTextureTests(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender"),
                         "Blender is required for the packed image test")
    def test_packed_image_keeps_bytes_without_saving_its_source_path(self):
        blender = os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender")
        script = Path(__file__).with_name("blender_textures.py")
        result = subprocess.run(
            [blender, "-b", "--factory-startup", "--python-exit-code", "1", "--python", str(script)],
            capture_output=True, text=True, timeout=60,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
