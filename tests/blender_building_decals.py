"""Blender assertions launched by test_building_decals.py. Synthetic scene; no game data.

When the engine could not read a building shader it reports the decal UV set as "unknown". Models with a
second UV layer then use it, and a material shared with a one-layer model is split so each gets its own choice.
"""

from pathlib import Path
import sys
import tempfile

import bpy

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from addon import building  # noqa: E402


def mesh_object(name, layers, material):
    mesh = bpy.data.meshes.new(name)
    mesh.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    for layer in layers:
        mesh.uv_layers.new(name=layer)
    mesh.materials.append(material)
    obj = bpy.data.objects.new(name, mesh)
    bpy.context.scene.collection.objects.link(obj)
    return obj


def uv_layer_of(obj):
    material = obj.material_slots[0].material
    return material.node_tree.nodes["UV Map"].uv_map


def run(setting, layer_sets, *, decal_only=False, with_orphan=False):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    old = bpy.data.materials.new("placeholder")
    old["sdk_material"] = 0
    objs = [mesh_object(f"m{i}", layers, old) for i, layers in enumerate(layer_sets)]
    if with_orphan:
        orphan = bpy.data.meshes.new("mesh without object")
        orphan.materials.append(old)
    settings = {"filediver_decal_uvmap": setting, "filediver_decal_only": decal_only}
    recipes = [{"settings": settings, "textures": []}]
    with tempfile.TemporaryDirectory() as folder:
        for _ in building.apply_building([old], recipes, Path(folder)):
            pass
    if with_orphan:
        assert orphan.materials[0].node_tree.nodes["UV Map"].uv_map == "UVMap"
    return objs


# Unknown, a model with two layers and one with a single layer share one material: each gets its own choice.
two, one = run("unknown", [["UVMap", "UVMap.001"], ["UVMap"]])
assert uv_layer_of(two) == "UVMap.001", uv_layer_of(two)
assert uv_layer_of(one) == "UVMap", uv_layer_of(one)
assert two.material_slots[0].material is not one.material_slots[0].material
assert "placeholder" not in bpy.data.materials

# Unknown, every model has two layers: one shared material, on the second layer.
a, b = run("unknown", [["UVMap", "UVMap.001"], ["UVMap", "UVMap.001"]])
assert uv_layer_of(a) == uv_layer_of(b) == "UVMap.001"
assert a.material_slots[0].material is b.material_slots[0].material

# A mesh without an object keeps a layer-0 material when the visible mesh uses layer 1.
(visible,) = run("unknown", [["UVMap", "UVMap.001"]], with_orphan=True)
assert uv_layer_of(visible) == "UVMap.001"

# Unknown, only one layer: the main layer.
(only,) = run("unknown", [["UVMap"]])
assert uv_layer_of(only) == "UVMap"

# Decal-only keeps the first layer even when a second exists.
two, one = run("unknown", [["UVMap", "UVMap.001"], ["UVMap"]], decal_only=True)
assert uv_layer_of(two) == uv_layer_of(one) == "UVMap"
assert two.material_slots[0].material is one.material_slots[0].material

# A known layer takes precedence over the fallback.
x, y = run(1, [["UVMap", "UVMap.001"], ["UVMap"]], decal_only=True)
assert uv_layer_of(x) == uv_layer_of(y) == "UVMap.001"
assert x.material_slots[0].material is y.material_slots[0].material
print("building decal assertions passed")
