"""Append shader templates without leaving library paths in the scene."""

import bpy


def load_template(path, name):
    prior_groups = set(bpy.data.node_groups)
    with bpy.data.libraries.load(str(path)) as (_, target):
        target.materials = [name]
    template = target.materials[0]
    appended = set(bpy.data.node_groups) - prior_groups
    copies = {}

    def local_group(tree):
        if tree not in appended:
            return tree
        if tree not in copies:
            copy = copies[tree] = tree.copy()
            localize_children(copy)
        return copies[tree]

    def localize_children(tree):
        for node in tree.nodes:
            if node.type == "GROUP" and node.node_tree is not None:
                node.node_tree = local_group(node.node_tree)

    localize_children(template.node_tree)
    bpy.data.batch_remove(appended)
    return template
