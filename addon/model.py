"""Import a validated staging directory on Blender's main thread."""

from contextlib import closing, suppress
import hashlib

import bpy

from . import armour, building, engine, gltf_guard


COLLECTIONS = ("objects", "collections", "meshes", "curves", "armatures", "cameras",
               "lights", "actions", "materials", "node_groups", "images")


class ModelImport:
    def __init__(self, folder, data):
        self.created = {name: set() for name in COLLECTIONS}
        self.without_bake_uvs = 0
        self.missing_textures = bool(data.get("missing_textures"))
        self.table_warnings = [str(line) for line in data.get("warnings", [])[:5]]
        self.progress = ""
        self.steps = self.build(folder, data)

    def build(self, folder, data):
        if bpy.context.object and bpy.context.object.mode != "OBJECT":
            bpy.ops.object.mode_set(mode="OBJECT")
        note = gltf_guard.repair_gltf_output_group()
        if note:
            print(f"[Norftech BFD] {note}")
        existing_objects = set(bpy.data.objects)
        imported = bpy.ops.import_scene.gltf(
            filepath=str(folder / "model.glb"), disable_bone_shape=True,
        )
        if imported != {"FINISHED"}:
            raise engine.EngineError("Blender could not import the exported GLB")
        imported_objects = set(bpy.data.objects) - existing_objects
        if data.get("all_lod_levels"):
            group_detail_levels(bpy.context, imported_objects)
        for obj in bpy.context.selected_objects:
            obj.select_set(False)
        view_layer = bpy.context.view_layer
        view_layer.objects.active = None
        for obj in sorted(imported_objects, key=lambda obj: obj.name):
            if obj.type == "ARMATURE":
                obj.data.display_type = "STICK"
                bones = obj.data.collections.new("Imported bones")
                for bone in obj.data.bones:
                    for previous in bone.collections[:]:
                        previous.unassign(bone)
                    bones.assign(bone)
                bones.is_visible = False
            elif obj.type == "LIGHT":
                obj.data.cutoff_distance = 0.5
                obj.data.use_custom_distance = False
                if obj.data.type == "SPOT":
                    obj.scale *= 0.1
            if obj.get("default_hidden"):
                obj.hide_set(True)
                obj.hide_render = True
            elif obj.type == "MESH" and obj.visible_get():
                obj.select_set(True)
                if view_layer.objects.active is None:
                    view_layer.objects.active = obj
        yield "Preparing materials…"

        hashes = {file["name"]: file["sha256"] for file in data["files"]}
        recipes = {
            entry["index"]: {**entry, "textures": [
                {**texture, "sha256": hashes[texture["file"]]} for texture in entry["textures"]
            ]}
            for entry in data.get("materials", [])
        }
        materials = self.created["materials"] & set(bpy.data.materials)
        total = sum(mat.get("sdk_material") in recipes for mat in materials)
        originals = [(mat, mat.get("sdk_material")) for mat in materials]
        position = 0
        for family, apply in (("armour", armour.apply_armour), ("building", building.apply_building)):
            family_recipes = {key: recipe for key, recipe in recipes.items()
                              if recipe.get("family", "armour") == family}
            family_materials = [mat for mat, index in originals if index in family_recipes]
            with closing(apply(family_materials, family_recipes, folder)) as steps:
                for _ in steps:
                    position += 1
                    yield f"Building materials ({position} of {total})…"
        for mesh in self.created["meshes"] & set(bpy.data.meshes):
            if any(material and material.get("needsBakeUVs") for material in mesh.materials):
                if not armour.add_bake_uvs(mesh):
                    self.without_bake_uvs += 1
                yield "Preparing bake UVs…"

        all_images = set(bpy.data.images)
        images = {image_key(image): image for image in all_images - self.created["images"]
                  if image.get("norftech_sha256")}
        for image in all_images & self.created["images"]:
            if image.users == 0:
                bpy.data.images.remove(image)
            elif image.packed_file is not None:
                if not image.get("norftech_sha256"):
                    image["norftech_sha256"] = hashlib.sha256(image.packed_file.data).hexdigest()
                key = image_key(image)
                if (existing := images.get(key)) is not None:
                    image.user_remap(existing)
                    bpy.data.images.remove(image)
                else:
                    images[key] = image
            yield "Finishing import…"
        while True:
            unused = [tree for tree in self.created["node_groups"] & set(bpy.data.node_groups)
                      if tree.users == 0]
            if not unused:
                break
            for tree in unused:
                bpy.data.node_groups.remove(tree)

    def warnings(self):
        yield from self.table_warnings
        if self.missing_textures:
            yield "This game build lacks a picture this model needs. Its colours will be off."
        if self.without_bake_uvs:
            yield f"Could not add bake UVs to {self.without_bake_uvs} mesh(es)"

    def advance(self):
        before = {name: set(getattr(bpy.data, name)) for name in COLLECTIONS}
        if not self.created["objects"] <= before["objects"]:
            raise ReferenceError("Import stopped: an imported object was deleted while it ran.")
        try:
            try:
                self.progress = next(self.steps, "")
            except ReferenceError as error:
                # Blender's own text ("StructRNA of type Material has been removed") names no cause.
                raise ReferenceError(
                    "Import stopped: something the import was using was removed while it ran "
                    "(for example by purging unused data)."
                ) from error
            return bool(self.progress)
        finally:
            # Only track IDs created during our own steps. Another Blender
            # window may edit the scene between timer callbacks.
            for name, previous in before.items():
                self.created[name].update(set(getattr(bpy.data, name)) - previous)

    def cancel(self):
        with suppress(ReferenceError):
            self.steps.close()
        bpy.data.batch_remove({
            item for name in COLLECTIONS
            for item in self.created[name] & set(getattr(bpy.data, name))
        })

def group_detail_levels(context, objects):
    """Keep the imported rig in place and group only its mesh objects by level."""
    by_level = {}
    for obj in objects:
        if obj.type == "MESH":
            level = obj.get("sdk_lod", 0)
            by_level.setdefault(level, []).append(obj)
    if not by_level:
        return
    parent = context.view_layer.active_layer_collection.collection
    imported = bpy.data.collections.new("Model LODs")
    parent.children.link(imported)
    hidden = []
    for level, meshes in sorted(by_level.items()):
        collection = bpy.data.collections.new(f"LOD{level}")
        imported.children.link(collection)
        if level > 0:
            collection.hide_render = True
            hidden.append(collection.name)
        for obj in meshes:
            previous = tuple(obj.users_collection)
            collection.objects.link(obj)
            for original in previous:
                original.objects.unlink(obj)
    context.view_layer.update()
    layers = context.view_layer.active_layer_collection.children[imported.name]
    for name in hidden:
        layers.children[name].hide_viewport = True


def image_key(image):
    return image["norftech_sha256"], image.colorspace_settings.name, image.alpha_mode


def import_model(folder, data):
    importer = ModelImport(folder, data)
    try:
        while importer.advance():
            pass
    except Exception:
        importer.cancel()
        raise
    return tuple(importer.warnings())
