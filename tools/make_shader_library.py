"""Run in Blender 4.5 with -- SOURCE.blend OUTPUT.blend [armour|building]."""

import sys

import bpy


def prepare_links(tree):
    source = tree.nodes["Group Input"]
    links = [
        (0, "Mix.018", 0), (0, "Mix.019", 0), (1, "Mix.030", 0),
        (2, "Separate XYZ.025", 0), (3, "Math.238", 0), (4, "Separate XYZ.059", 0),
        (5, "Vector Math.075", 1), (6, "Math.195", 1),
        (10, "Vector Math.021", 1), (10, "Separate XYZ.051", 0),
        (10, "Separate XYZ.022", 0), (10, "Separate XYZ.028", 0),
        (11, "Math.003", 1), (11, "Combine XYZ.023", 0),
        *[("detail_tile_factor_mult", node, 0) for node in ("Math.044", "Math.079", "Math.019", "Math.152")],
        ("fd_transparency_enabled", "Mix.081", 0),
    ]
    for output, node, slot in links:
        tree.links.new(source.outputs[output], tree.nodes[node].inputs[slot])


def main(source, destination, family="armour"):
    name = {"armour": "HD2 Shader", "building": "HD2 Building"}[family]
    bpy.ops.wm.read_factory_settings(use_empty=True)
    with bpy.data.libraries.load(source) as (_, target):
        target.materials = [name]
    material = target.materials[0]
    if family == "armour":
        tree = material.node_tree.nodes["HD2 Shader Template"].node_tree
        prepare_links(tree)
    for image in list(bpy.data.images):
        bpy.data.images.remove(image, do_unlink=True)
    bpy.data.libraries.write(destination, {material}, fake_user=True, compress=True)
    bpy.ops.wm.open_mainfile(filepath=destination, use_scripts=False)
    if any((bpy.data.images, bpy.data.objects, bpy.data.texts, bpy.data.libraries)):
        raise RuntimeError("Shader library has images, objects, text or external libraries")
    if list(bpy.utils.blend_paths()):
        raise RuntimeError("Shader library has stored file paths")


if __name__ == "__main__":
    main(*sys.argv[sys.argv.index("--") + 1:])
