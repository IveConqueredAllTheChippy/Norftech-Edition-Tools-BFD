import ast
from pathlib import Path
import struct
import time
import tracemalloc
import unittest

from formats import bones, state_machine
from formats.errors import FormatError
from formats.stream import Stream


def static_constant(node, names):
    if isinstance(node, ast.Constant):
        return True
    if isinstance(node, ast.Name):
        return node.id in names
    if isinstance(node, ast.Tuple):
        return all(static_constant(item, names) for item in node.elts)
    if isinstance(node, ast.Call):
        name = ast.unparse(node.func)
        if name == "MappingProxyType" and len(node.args) == 1 and isinstance(node.args[0], ast.Dict):
            return all(static_constant(item, names) for item in (*node.args[0].keys, *node.args[0].values))
        return (name in {"struct.Struct", "tuple", "range"} and not node.keywords
                and all(static_constant(arg, names) for arg in node.args))
    return False


class FormatSourceTest(unittest.TestCase):
    def test_o8(self):
        folder = Path(__file__).resolve().parents[1]
        paths = sorted((folder / "formats").glob("*.py"))
        self.assertTrue(paths, "No SDK format files found")
        for path in paths:
            with self.subTest(file=path.name):
                tree = ast.parse(path.read_text(), filename=path.name)
                for node in ast.walk(tree):
                    if isinstance(node, (ast.Import, ast.ImportFrom)):
                        names = [alias.name for alias in node.names]
                        if isinstance(node, ast.ImportFrom):
                            names.append(node.module or "")
                        self.assertFalse({"bpy", "mathutils"} & {name.split(".")[0] for name in names})
                    if isinstance(node, ast.Call):
                        self.assertNotEqual(ast.unparse(node.func).split(".")[-1], "print")
                    if isinstance(node, ast.ExceptHandler):
                        self.assertIsNotNone(node.type, f"Bare except at line {node.lineno}")
                    self.assertNotIsInstance(node, ast.Global)
                names = set()
                for statement in tree.body:
                    if isinstance(statement, (ast.Assign, ast.AnnAssign)):
                        self.assertTrue(static_constant(statement.value, names),
                                        f"Mutable module assignment at line {statement.lineno}")
                        targets = statement.targets if isinstance(statement, ast.Assign) else [statement.target]
                        for target in targets:
                            self.assertIsInstance(target, ast.Name)
                            names.add(target.id)
                    elif isinstance(statement, ast.Expr):
                        self.assertTrue(static_constant(statement.value, names))
                    else:
                        self.assertIsInstance(statement, (ast.Import, ast.ImportFrom,
                                                          ast.ClassDef, ast.FunctionDef))


class StreamTest(unittest.TestCase):
    def test_bounds(self):
        cases = (
            lambda: Stream(b"").seek(0xffffffff),
            lambda: Stream(b"").count(0xffffffff, 4),
            lambda: Stream(b"abcd").read(-2),
            lambda: Stream(b"").uint32(),
            lambda: Stream(b"a").uint32(),
        )
        for case in cases:
            tracemalloc.start()
            start = time.monotonic()
            try:
                with self.assertRaises(FormatError):
                    case()
                self.assertLess(time.monotonic() - start, 1)
                self.assertLess(tracemalloc.get_traced_memory()[1], 64 * 1024 * 1024)
            finally:
                tracemalloc.stop()

    def test_scalars_and_bounded_write_seek(self):
        output = Stream()
        with self.assertRaises(FormatError):
            output.seek(2)
        self.assertEqual(output.tell(), 0)
        self.assertEqual(output.to_bytes(), b"")
        output.uint16(0)
        output.uint32(0x12345678)
        output.vec3((1.0, -0.5, 2.0))
        self.assertEqual(output.to_bytes()[:6], b"\0\0\x78\x56\x34\x12")
        source = Stream(output.to_bytes())
        source.seek(2)
        self.assertEqual(source.uint32(), 0x12345678)
        self.assertEqual(source.vec3(), (1.0, -0.5, 2.0))
        self.assertEqual(source.read(), b"")
        output.seek(0)
        output.uint16(9)
        output.seek(len(output.to_bytes()))
        output.uint16(10)
        self.assertEqual(output.to_bytes(), struct.pack("<HIfffH", 9, 0x12345678, 1.0, -0.5, 2.0, 10))


class AssetTest(unittest.TestCase):
    def test_blend_mask_weights_must_be_finite_float32(self):
        header = [0] * 19
        header[7:9] = [1, state_machine.HEADER.size]
        data = state_machine.HEADER.pack(*header) + struct.pack("<IIIf", 1, 8, 1, 0.25)
        model = state_machine.parse(data)
        for value in (float("nan"), float("inf"), -float("inf"), 1e39, "0.5"):
            with self.subTest(value=value), self.assertRaises(FormatError):
                model.set_blend_mask_weight(0, 0, value)
            self.assertEqual(model.to_bytes(), data)
        model.set_blend_mask_weight(0, 0, 0.5)
        edited = data[:-4] + struct.pack("<f", 0.5)
        self.assertEqual(model.to_bytes(), edited)
        with self.assertRaises(FormatError):
            model.set_blend_mask_weight(0, 0, float("nan"))
        self.assertEqual(model.to_bytes(), edited)

    def test_ragdoll_count_and_tail(self):
        header = [0] * 19
        header[17:19] = [2, 80]
        item = struct.pack("<I", 7) + bytes(52)
        data = state_machine.HEADER.pack(*header) + b"gap!" + item * 2 + b"tail"
        model = state_machine.parse(data)
        self.assertEqual(model.to_bytes(), data)
        model.remove_ragdoll(7)
        header[17] = 1
        expected = state_machine.HEADER.pack(*header) + b"gap!" + item + b"tail"
        self.assertEqual(model.to_bytes(), expected)
        self.assertEqual(state_machine.parse(expected).ragdolls, (7,))

    def test_bones_lod_and_tail(self):
        data = struct.pack("<IIfII", 1, 1, 1.0, 234, 17) + b"bone\0tail"
        model = bones.parse(data)
        self.assertEqual(model.to_bytes(), data)
        self.assertEqual(model.name_map, {234: "bone"})
        self.assertEqual(model.lod_levels, (17,))
        self.assertEqual(model.lod_scalars, (1.0,))
        self.assertEqual(model.tail, b"tail")
        with self.assertRaises(FormatError):
            bones.parse(data[:-5])


if __name__ == "__main__":
    unittest.main()
