"""Blender assertions launched by test_gltf_guard.py. Uses a synthetic GLB (one triangle, an occlusion
texture) made here; no game data."""

from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
from tempfile import TemporaryDirectory
import json
import struct
import zlib

import bpy

spec = spec_from_file_location("gltf_guard", Path(__file__).resolve().parents[1] / "addon/gltf_guard.py")
guard = module_from_spec(spec)
spec.loader.exec_module(guard)


def png():
    raw = b"".join(b"\x00" + bytes([200, 200, 200, 255]) * 2 for _ in range(2))

    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 2, 2, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def glb():
    parts = [struct.pack("<9f", 0, 0, 0, 1, 0, 0, 0, 1, 0), struct.pack("<6f", 0, 0, 1, 0, 0, 1),
             struct.pack("<3H", 0, 1, 2), png()]
    blob, views = b"", []
    for part in parts:
        views.append({"buffer": 0, "byteOffset": len(blob), "byteLength": len(part)})
        blob += part + b"\x00" * (-len(part) % 4)
    doc = {"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
           "meshes": [{"primitives": [{"attributes": {"POSITION": 0, "TEXCOORD_0": 1}, "indices": 2, "material": 0}]}],
           "materials": [{"name": "occ", "occlusionTexture": {"index": 0}}],
           "textures": [{"source": 0}], "images": [{"bufferView": 3, "mimeType": "image/png"}],
           "accessors": [{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3",
                          "min": [0, 0, 0], "max": [1, 1, 0]},
                         {"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
                         {"bufferView": 2, "componentType": 5123, "count": 3, "type": "SCALAR"}],
           "bufferViews": views, "buffers": [{"byteLength": len(blob)}]}
    text = json.dumps(doc).encode()
    text += b" " * (-len(text) % 4)
    return (struct.pack("<4sII", b"glTF", 2, 28 + len(text) + len(blob)) + struct.pack("<I4s", len(text), b"JSON")
            + text + struct.pack("<I4s", len(blob), b"BIN\x00") + blob)


def old_group():
    group = bpy.data.node_groups.new(guard.GROUP_NAME, "ShaderNodeTree")
    group.interface.new_socket("Occlusion", in_out="INPUT", socket_type="NodeSocketFloat")
    group.nodes.new("NodeGroupInput")
    return group


def inputs(group):
    return [item.name for item in group.interface.items_tree if item.item_type == "SOCKET" and item.in_out == "INPUT"]


with TemporaryDirectory(prefix="norftech-guard-") as directory:
    path = Path(directory) / "model.glb"
    path.write_bytes(glb())

    # Nothing to do without an existing group.
    bpy.ops.wm.read_factory_settings(use_empty=True)
    assert guard.repair_gltf_output_group() == ""
    assert guard.GROUP_NAME not in bpy.data.node_groups

    # The mechanism: an old group makes the import fail without the guard ...
    bpy.ops.wm.read_factory_settings(use_empty=True)
    old_group()
    try:
        bpy.ops.import_scene.gltf(filepath=str(path))
    except Exception:
        pass
    else:
        # Blender 4.5 imports fine with the stale group; the break appeared later.
        if bpy.app.version >= (5, 0, 0):
            raise AssertionError("expected the old group to break the import (Blender changed?)")
        print("precondition skipped on Blender", bpy.app.version_string)

    # ... and passes with it, adding only inputs and leaving the rest alone.
    bpy.ops.wm.read_factory_settings(use_empty=True)
    group = old_group()
    nodes_before = len(group.nodes)
    note = guard.repair_gltf_output_group()
    newer = bpy.app.version >= (5, 0, 0)  # only these versions' reference group has the input
    assert note.startswith("Added missing inputs"), note
    assert not newer or "Iridescence Factor" in note, note
    assert inputs(group)[0] == "Occlusion" and (not newer or "Iridescence Factor" in inputs(group))
    assert len(group.nodes) == nodes_before and len(group.links) == 0
    assert [g.name for g in bpy.data.node_groups] == [guard.GROUP_NAME], "reference group left behind"
    assert bpy.ops.import_scene.gltf(filepath=str(path)) == {"FINISHED"}
    assert guard.repair_gltf_output_group() == "", "second call must do nothing"
print("gltf guard assertions passed")
