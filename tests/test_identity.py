"""No file but identity.py writes out a registered name."""

from pathlib import Path
import re
import unittest

ADDON = Path(__file__).resolve().parents[1] / "addon"
# The names that identity.py owns. Custom property keys on Blender data (norftech_sha256 ...) are shared by design.
FORBIDDEN = [
    (re.compile(r'"norftech\.'), "an operator id"),
    (re.compile(r'bpy\.ops\.norftech'), "an operator call"),
    (re.compile(r'\.norftech_(search|grid)\b'), "a window manager property"),
    (re.compile(r'"NORFTECH_(PT|UL|OT)_'), "a panel, list or operator class id"),
    (re.compile(r'bl_category = "'), "a sidebar tab"),
    (re.compile(r'"Norftech"'), "the sidebar tab name"),
]


class IdentityTests(unittest.TestCase):
    def test_registered_names_come_only_from_identity(self):
        for path in sorted(ADDON.rglob("*.py")):
            if path.name == "identity.py":
                continue
            text = path.read_text(encoding="utf-8")
            for pattern, what in FORBIDDEN:
                self.assertIsNone(pattern.search(text), f"{path.name} writes out {what}")

    def test_every_panel_list_and_operator_sets_its_id_from_identity(self):
        for name in ("panel.py", "grid_ui.py", "__init__.py"):
            text = (ADDON / name).read_text(encoding="utf-8")
            for match in re.finditer(r"^class (\w+)\(bpy\.types\.(Panel|UIList|Operator)\):\n((?:    .*\n|\n)*)", text, re.M):
                body = match.group(3)
                self.assertRegex(body, r"bl_idname = identity\.", f"{name}: {match.group(1)} has no identity id")


if __name__ == "__main__":
    unittest.main()
