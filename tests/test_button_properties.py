"""G-11: every property a button sets is SKIP_SAVE, so Blender does not fill an unset one with the last call's value.

A breadcrumb button sets only `depth`; without SKIP_SAVE it ran with the `child` of the last folder click. Blender
applies remembered values only to real clicks (not to calls from a script without a window), so the check is made
on the declarations."""

import ast
from pathlib import Path
import unittest

ADDON = Path(__file__).resolve().parents[1] / "addon"


def operator_properties(path, class_filter):
    source = path.read_text(encoding="utf-8")
    for node in ast.parse(source).body:
        if isinstance(node, ast.ClassDef) and class_filter(node.name):
            for item in node.body:
                if isinstance(item, ast.AnnAssign) and isinstance(item.annotation, ast.Call):   # Blender's annotation style
                    yield node.name, item.target.id, ast.get_source_segment(source, item.annotation)


class ButtonPropertyTests(unittest.TestCase):
    def test_every_grid_operator_property_is_skip_save(self):
        found = list(operator_properties(ADDON / "grid_ui.py", lambda n: n.startswith("NORFTECH_OT_grid_")))
        self.assertGreaterEqual(len(found), 9)
        for cls, name, call in found:
            self.assertIn("SKIP_SAVE", call, f"{cls}.{name} would remember its last value")

    def test_the_import_operator_the_grid_calls_is_skip_save_too(self):
        found = list(operator_properties(ADDON / "panel.py", lambda n: n == "NORFTECH_OT_import_result"))
        self.assertEqual({name for _, name, _ in found}, {"unit", "archives"})
        for cls, name, call in found:
            self.assertIn("SKIP_SAVE", call, f"{cls}.{name} would remember its last value")


if __name__ == "__main__":
    unittest.main()
