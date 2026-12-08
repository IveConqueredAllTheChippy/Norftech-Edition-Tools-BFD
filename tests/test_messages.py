"""Run the import-stopped message checks in Blender when available."""

from pathlib import Path
import os
import shutil
import subprocess
import unittest


class BlenderMessageTests(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender"),
                         "Blender is required for the import message test")
    def test_stopped_imports_end_with_our_own_message_and_wait_for_running_operations(self):
        blender = os.environ.get("NORFTECH_TEST_BLENDER") or shutil.which("blender")
        script = Path(__file__).with_name("blender_messages.py")
        result = subprocess.run(
            [blender, "-b", "--factory-startup", "--python-exit-code", "1", "--python", str(script)],
            capture_output=True, text=True, timeout=60,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("messages ok", result.stdout)
