"""Keep Blender's glTF importer from failing on an old shared node group (BFD 0.3.1)."""

import bpy

GROUP_NAME = "glTF Material Output"


def repair_gltf_output_group():
    """Add inputs Blender's glTF importer needs to an existing "glTF Material Output" group.

    The importer reuses a group of that name without checking its inputs, so a group made by an older
    Blender or importer makes the import fail. Only missing inputs are added; nothing is removed,
    renamed or connected. Returns a short note for the console, or "" when nothing was needed.
    """
    group = bpy.data.node_groups.get(GROUP_NAME)
    if group is None:
        return ""
    try:
        from io_scene_gltf2.blender.com import material_helpers
    except ImportError:
        return "glTF import guard skipped: Blender's glTF importer helper was not found."
    try:
        reference = material_helpers.create_settings_group("BFD reference group")
    except Exception as error:
        return f"glTF import guard skipped: {error}"
    try:
        present = {item.name for item in group.interface.items_tree if item.item_type == "SOCKET" and item.in_out == "INPUT"}
        added = []
        for item in reference.interface.items_tree:
            if item.item_type != "SOCKET" or item.in_out != "INPUT" or item.name in present:
                continue
            socket = group.interface.new_socket(item.name, in_out="INPUT", socket_type=item.socket_type)
            if hasattr(item, "default_value") and hasattr(socket, "default_value"):
                socket.default_value = item.default_value
            added.append(item.name)
        return ("Added missing inputs to the existing 'glTF Material Output' group: " + ", ".join(added)) if added else ""
    finally:
        bpy.data.node_groups.remove(reference)
