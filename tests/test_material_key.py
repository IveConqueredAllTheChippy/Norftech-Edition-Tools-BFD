"""The material reuse key includes MATERIAL_FORMAT, in both material builders."""

import ast
import importlib.util
from pathlib import Path
import unittest

ADDON = Path(__file__).resolve().parents[1] / "addon"
spec = importlib.util.spec_from_file_location("material_key_under_test", ADDON / "material_key.py")
material_key = importlib.util.module_from_spec(spec)
spec.loader.exec_module(material_key)


class MaterialKeyTests(unittest.TestCase):
    PAYLOAD = [{"a": 1}, [("albedo", "ff" * 32)]]

    def test_key_is_stable_for_the_same_inputs(self):
        self.assertEqual(material_key.key(self.PAYLOAD), material_key.key(self.PAYLOAD))
        self.assertNotEqual(material_key.key(self.PAYLOAD), material_key.key([{"a": 2}, []]))

    def test_key_changes_when_the_format_is_raised(self):
        before = material_key.key(self.PAYLOAD)
        original = material_key.MATERIAL_FORMAT
        try:
            material_key.MATERIAL_FORMAT = original + 1
            self.assertNotEqual(material_key.key(self.PAYLOAD), before)
        finally:
            material_key.MATERIAL_FORMAT = original

    def test_both_material_builders_take_their_key_from_it(self):
        for name in ("armour.py", "building.py"):
            tree = ast.parse((ADDON / name).read_text(encoding="utf-8"))
            calls = [n for n in ast.walk(tree) if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute)
                     and n.func.attr == "key" and getattr(n.func.value, "id", "") == "material_key"]
            self.assertTrue(calls, f"{name} does not build its key with material_key.key")
            self.assertNotIn("hashlib", (ADDON / name).read_text(encoding="utf-8"),
                             f"{name} still hashes a material key itself")


if __name__ == "__main__":
    unittest.main()
