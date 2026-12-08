# Original shader created by @thejudsub on The Helldivers Archive Discord Server
# Shader post can be found here: https://discord.com/channels/1210541115829260328/1222290154409033889

# Modified slightly for use with filediver
# Enhanced by filediver devs with support for:
#   * Camo patterns
#   * Dynamic Decals
#   * Emissive
#   * Transparency

# Shader bundled with filediver with permission from @thejudsub
# Norftech prepares shared node trees, uses manifest dimensions, and copies bake UVs in bulk.

import hashlib
import json
from pathlib import Path

import bpy
import numpy as np

from .shaders import load_template
from .textures import load_packed_texture


LIBRARY = Path(__file__).with_name("shaders") / "armour.blend"
IMAGE_NODES = {
    "id_masks_array": "ID Mask Array Texture",
    "pattern_masks_array": "Pattern Mask Array",
    "decal_sheet": "Decal Texture",
    "material_lut": "Primary Material LUT Texture",
    "pattern_lut": "Pattern LUT Texture",
    "base_data": "Normal Map",
    "customization_camo_tiler_array": "Camo Array",
}
DETAIL = "customization_material_detail_tiler_array"
CAMO = "customization_camo_tiler_array"


def prepare_slots(tree, height):
    tree.nodes["Mix.028"].inputs[2].default_value = 1 - 0.5 / height
    tree.nodes["Mix.028"].inputs[3].default_value = 1 - 1.5 / height
    for slot, name in enumerate(("Mix.023", "Mix.025", "Mix.024", "Mix.027", "Mix.026"), 3):
        node = tree.nodes[name]
        node.inputs[3].default_value = 1 - (slot - 0.5) / height
        node.mute = height < slot - 0.9


def set_tree_images(tree, images, info, empty):
    nodes = tree.nodes
    for i in range(23):
        nodes[f"Primary Material LUT_{i:02d}"].image = images["material_lut"]
        nodes[f"Secondary Material LUT_{i:02d}"].image = empty
    for name in ("pattern_lut", "pattern_lut 02", "pattern_lut 03"):
        nodes[name].image = images.get("pattern_lut")
    for use, name in (("id_masks_array", "ID Mask Array 02"), ("pattern_masks_array", "Pattern Mask Array 02")):
        nodes[name].image = images.get(use)
    for node in nodes:
        if node.type == "TEX_IMAGE":
            if node.name.partition(".")[0] == DETAIL:
                node.image = images[DETAIL]
            elif node.name == "composite_array":
                node.image = images["composite_array"]

    camo = info.get(CAMO)
    nodes[CAMO].image = images[CAMO]
    tiles = camo["height"] / camo["width"] if camo else 1
    nodes["Math.267"].inputs[0].default_value = tiles - 1
    nodes["Vector Math.107"].inputs[1].default_value = (1, 1 / tiles, 0)

    group = nodes["Decal Offsetting"]
    group.node_tree = group.node_tree.copy()
    for i in range(5):
        name = "Image Texture" if i == 0 else f"Image Texture.{i:03d}"
        group.node_tree.nodes[name].image = images.get("decal_sheet")
    decal = info.get("decal_sheet")
    size = group.node_tree.nodes["Decal Texture Size"].inputs
    for axis, dimension in (("X", "width"), ("Y", "height")):
        size[axis].driver_remove("default_value")
        size[axis].default_value = decal[dimension] if decal else 1


def apply_armour(materials, recipes, folder):
    if not recipes:
        return
    materials_by_recipe = {item.get("norftech_recipe"): item for item in bpy.data.materials
                           if item.get("norftech_recipe")}
    known_images = {(item.get("norftech_sha256"), item.colorspace_settings.name): item
                    for item in bpy.data.images if item.get("norftech_sha256")
                    and item.alpha_mode == "CHANNEL_PACKED"}
    template = None
    arrays = ("id_masks_array", "pattern_masks_array")
    prepared = {}
    trees = {}
    loaded = {}
    blank_images = {}
    try:
        for old in materials:
            index = old.get("sdk_material")
            if index not in recipes:
                continue
            recipe = recipes[index]
            signature_data = [recipe["settings"], sorted(
                (item["use"], item["sha256"], item["width"], item["height"], item["layers"])
                for item in recipe["textures"]
            )]
            signature = hashlib.sha256(json.dumps(signature_data, sort_keys=True).encode()).hexdigest()
            reused = materials_by_recipe.get(signature)
            if reused is not None:
                old.user_remap(reused)
                bpy.data.materials.remove(old)
                yield
                continue
            if template is None:
                template = load_template(LIBRARY, "HD2 Shader")
                base = template.node_tree.nodes["HD2 Shader Template"].node_tree
                empty = bpy.data.images.new("Unused secondary LUT", 23, 1, alpha=True, float_buffer=True)
                empty.colorspace_settings.name = "Non-Color"
                empty.alpha_mode = "CHANNEL_PACKED"
                empty.pixels.foreach_set(np.zeros(23 * 4, dtype=np.float32))
                empty.pack()
            info = {texture["use"]: texture for texture in recipe["textures"]}
            images = {}
            for use in (*IMAGE_NODES, DETAIL, "composite_array"):
                if use not in info:
                    continue
                texture = info[use]
                colour = "sRGB" if use == "decal_sheet" else "Non-Color"
                key = texture["sha256"], colour
                if key not in loaded:
                    image = known_images.get(key)
                    if image is None:
                        image = load_packed_texture(folder / texture["file"], colour, key[0])
                        known_images[key] = image
                    loaded[key] = image
                images[use] = loaded[key]
            for use, colour in ((CAMO, "Non-Color"), ("decal_sheet", "sRGB"),
                                ("pattern_masks_array", "Non-Color")):
                if use in images:
                    continue
                if colour not in blank_images:
                    blank = bpy.data.images.new(f"Unused armour texture ({colour})", 1, 1, alpha=True)
                    blank.colorspace_settings.name = colour
                    blank.alpha_mode = "CHANNEL_PACKED"
                    blank.pixels.foreach_set(np.zeros(4, dtype=np.float32))
                    blank.pack()
                    blank_images[colour] = blank
                images[use] = blank_images[colour]

            material = template.copy()
            material.name = "HD2 Armour " + old.name
            nodes = material.node_tree.nodes
            group = nodes["HD2 Shader Template"]
            height = info["material_lut"]["height"]
            tree_signature = (height, tuple(sorted((use, image.name) for use, image in images.items())))
            if tree_signature not in trees:
                if height not in prepared:
                    prepared[height] = base.copy()
                    prepare_slots(prepared[height], height)
                tree = prepared[height].copy()
                set_tree_images(tree, images, info, empty)
                trees[tree_signature] = tree
            group.node_tree = trees[tree_signature]

            for use, name in IMAGE_NODES.items():
                if name in nodes:
                    nodes[name].image = images.get(use)
            nodes["Secondary Material LUT Texture"].image = empty
            for use, name in zip(arrays, ("ID Mask UV", "Pattern Mask UV")):
                texture = info.get(use)
                nodes[name].inputs[0].default_value = float(
                    texture is not None and (texture["layers"] > 1 or texture["height"] >= 2 * texture["width"])
                )
            for setting, values in recipe["settings"].items():
                if setting not in group.inputs or values == "unused":
                    continue
                if setting == "decal_id":
                    group.inputs["use_dynamic_decals"].default_value = 1
                group.inputs[setting].default_value = values[0] if isinstance(values, list) else values
            material["sdk_material"] = index
            material["needsBakeUVs"] = True
            material["norftech_recipe"] = signature
            materials_by_recipe[signature] = material
            old.user_remap(material)
            bpy.data.materials.remove(old)
            yield
    finally:
        if template is not None:
            bpy.data.materials.remove(template)
        for tree in prepared.values():
            if tree.users == 0:
                bpy.data.node_groups.remove(tree)


def add_bake_uvs(mesh):
    if "UVs for Baking" in mesh.uv_layers:
        return True
    if "UVMap" not in mesh.uv_layers:
        return False
    original = mesh.uv_layers["UVMap"].uv
    values = np.empty(2 * len(original), dtype=np.float32)
    original.foreach_get("vector", values)
    wrap = (values < 0) | (values > 1)
    np.remainder(values, 1, out=values, where=wrap)
    bake = mesh.uv_layers.new(name="UVs for Baking")
    if bake is None:
        return False
    bake.uv.foreach_set("vector", values)
    mesh.update()
    return True
