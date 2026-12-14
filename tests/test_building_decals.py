"""Run the building decal layer regression in Blender when available."""

from pathlib import Path
import os
import shutil
import subprocess
import unittest


class BuildingDecalTests(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender"),
                         "Blender is required for the building decal test")
    def test_unknown_decal_layer_is_chosen_per_model(self):
        blender = os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender")
        script = Path(__file__).with_name("blender_building_decals.py")
        result = subprocess.run(
            [blender, "-b", "--factory-startup", "--python-exit-code", "1", "--python", str(script)],
            capture_output=True, text=True, timeout=120,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
