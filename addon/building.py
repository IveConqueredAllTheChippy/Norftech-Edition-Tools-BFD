"""Building shader adapted from Filediver contributors, BSD-3-Clause."""

import hashlib
import json
from pathlib import Path

import bpy

from .shaders import load_template
from .textures import load_packed_texture


LIBRARY = Path(__file__).with_name("shaders") / "building.blend"
IMAGE_SLOTS = {
    "NAC": ("Image Texture", "Non-Color"),
    "texture_lut": ("Image Texture.001", "sRGB"),
    "decal_sheet": ("Image Texture.002", "sRGB"),
}
SURFACE_SLOTS = {"surface_data_array": "Image Texture.001", "Detail_Data": "Image Texture.002"}


def decal_layer_groups(old, settings):
    """Which UV layer the decals use, per object slot, when the engine could not read the shader.

    Decal-only materials use the first UV set. Other materials use a second set when present.
    A material shared by models with different choices gets one copy per choice.
    Returns {None: None} when the engine knew the layer.
    """
    if settings.get("filediver_decal_uvmap") != "unknown":
        return {None: None}
    decal_only = settings.get("filediver_decal_only", False)
    groups = {}
    for obj in bpy.data.objects:
        if obj.type != "MESH":
            continue
        for index, slot in enumerate(obj.material_slots):
            if slot.material == old:
                layer = 0 if decal_only or len(obj.data.uv_layers) < 2 else 1
                groups.setdefault(layer, []).append((obj, index))
    groups.setdefault(0, [])
    return groups


def apply_building(materials, recipes, folder):
    if not materials:
        return
    cached = {mat.get("norftech_building"): mat for mat in bpy.data.materials
              if mat.get("norftech_building")}
    images = {(image.get("norftech_sha256"), image.colorspace_settings.name): image
              for image in bpy.data.images if image.get("norftech_sha256")
              and image.alpha_mode == "CHANNEL_PACKED"}
    template = None
    try:
        for old in materials:
            recipe = recipes[old["sdk_material"]]
            settings = recipe["settings"]
            signature = hashlib.sha256(json.dumps([
                settings, [(item["use"], item["sha256"]) for item in recipe["textures"]]
            ], sort_keys=True).encode()).hexdigest()
            # Switch layer-1 slots first. Layer 0 also receives users without an object slot.
            for layer, slots in sorted(decal_layer_groups(old, settings).items(), reverse=True):
                if layer == 0 and not old.users:
                    continue
                key = signature if layer is None else f"{signature}:{layer}"
                material = cached.get(key)
                if material is None:
                    if template is None:
                        template = load_template(LIBRARY, "HD2 Building")
                    material = template.copy()
                    material.use_fake_user = False
                    material.name = "HD2 Building " + old.name
                    material["norftech_building"] = key
                    cached[key] = material
                    apply_settings(material, recipe, folder, images, layer)
                if layer != 1:
                    old.user_remap(material)
                else:
                    for obj, index in slots:
                        obj.material_slots[index].material = material
            bpy.data.materials.remove(old)
            yield
    finally:
        if template is not None:
            bpy.data.materials.remove(template)


def bind_surfaces(root, images):
    # Some branches of the shader share the same surface group.
    copies = {}

    def remap(tree):
        if tree in copies:
            return copies[tree]
        if tree.name.partition(".")[0] == "building_material":
            copy = tree.copy()
            for slot, image in images.items():
                copy.nodes[slot].image = image
        else:
            replacements = {}
            for node in tree.nodes:
                if node.type == "GROUP":
                    child = remap(node.node_tree)
                    if child != node.node_tree:
                        replacements[node.name] = child
            copy = tree
            if replacements:
                copy = tree.copy()
                for name, group in replacements.items():
                    copy.nodes[name].node_tree = group
        copies[tree] = copy
        return copy

    for node in root.nodes:
        if node.type == "GROUP":
            node.node_tree = remap(node.node_tree)


def transparent_decal(images):
    key = None, "sRGB"
    if key not in images:
        image = bpy.data.images.new("Unused building decal", 1, 1, alpha=True)
        image.alpha_mode = "CHANNEL_PACKED"
        image.pixels[:] = (0.0, 0.0, 0.0, 0.0)
        image.pack()
        images[key] = image
    return images[key]


def apply_settings(material, recipe, folder, images, decal_layer=None):
    nodes = material.node_tree.nodes
    surfaces = {}
    for texture in recipe["textures"]:
        use = texture["use"]
        if use in SURFACE_SLOTS:
            colour = "Non-Color"
        else:
            slot, colour = IMAGE_SLOTS[use]
            target = nodes[slot]
        key = texture["sha256"], colour
        image = images.get(key)
        if image is None:
            image = load_packed_texture(folder / texture["file"], colour, key[0])
            images[key] = image
        if use in SURFACE_SLOTS:
            surfaces[SURFACE_SLOTS[use]] = image
        else:
            target.image = image

    if surfaces:
        bind_surfaces(material.node_tree, surfaces)
    nodes["Image Texture.001"].interpolation = "Closest"
    decal = nodes["Image Texture.002"]
    decal.extension = "CLIP"
    if decal.image is None:
        decal.image = transparent_decal(images)
    group = nodes["Group.002"]
    settings = recipe["settings"]
    for name, value in settings.items():
        if name not in group.inputs or value == "unused":
            continue
        if "roughness_build_up" in name:
            group.inputs[name].default_value = value[:3]
            group.inputs[name + " w"].default_value = value[3]
        else:
            group.inputs[name].default_value = value[0] if isinstance(value, list) and len(value) == 1 else value
    uv_map = decal_layer if decal_layer is not None else int(settings.get("filediver_decal_uvmap", 0))
    nodes["UV Map"].uv_map = f"UVMap.{uv_map:03d}" if uv_map else "UVMap"
