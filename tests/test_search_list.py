"""Run the search-list check in Blender when available."""

from pathlib import Path
import os
import shutil
import subprocess
import unittest


class BlenderSearchListTests(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender"),
                         "Blender is required for the search list test")
    def test_a_finished_search_fills_the_list_rows(self):
        blender = os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender")
        script = Path(__file__).with_name("blender_search_list.py")
        result = subprocess.run(
            [blender, "-b", "--factory-startup", "--python-exit-code", "1", "--python", str(script)],
            capture_output=True, text=True, timeout=60,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("search list ok", result.stdout)
        # P9: nothing went to the console as an error, which is where a failing timer or callback shows.
        self.assertNotIn("Traceback", result.stdout + result.stderr)
