import bpy

from . import engine, identity, panel

if identity.HAS_GRID:
    from . import grid_ui
from .model import import_model


class NORFTECH_Preferences(bpy.types.AddonPreferences):
    bl_idname = __package__

    game_folder: bpy.props.StringProperty(name="Game folder", subtype="DIR_PATH")
    import_all_lods: bpy.props.BoolProperty(
        name="Import all LODs", default=False,
        description="Import lower detail levels into hidden collections",
    )
    grid_prefs: bpy.props.StringProperty(options={"HIDDEN"})        # pinned and recent, as JSON
    grid_large_log: bpy.props.FloatProperty(options={"HIDDEN"}, default=0.375804, min=0.0, max=1.0)

    def draw(self, context):
        self.layout.prop(self, "game_folder")
        self.layout.prop(self, "import_all_lods")
        try:
            engine.game_path(self.game_folder)
            engine.check_engine(preferences=True)
            status = "Engine ready"
        except (OSError, ValueError, KeyError, engine.EngineError) as error:
            status = str(error)
        self.layout.label(text=status)


class NORFTECH_OT_import_unit(bpy.types.Operator):
    bl_idname = identity.op("import_unit")
    bl_label = "Import Helldivers 2 Unit"
    bl_options = {"REGISTER", "UNDO"}

    unit: bpy.props.StringProperty(name="Unit hash")

    def execute(self, context):
        prefs = context.preferences.addons[__package__].preferences
        game = prefs.game_folder
        if not game:
            self.report({"ERROR"}, f"Select the game folder in {identity.TITLE} preferences")
            return {"CANCELLED"}
        try:
            with engine.stage_model(game, self.unit, all_lod_levels=prefs.import_all_lods) as (folder, data):
                warnings = import_model(folder, data)
        except (OSError, ValueError, RuntimeError, KeyError) as error:
            self.report({"ERROR"}, str(error))
            return {"CANCELLED"}
        for warning in warnings:
            self.report({"WARNING"}, warning)
        return {"FINISHED"}


CLASSES = (NORFTECH_Preferences, NORFTECH_OT_import_unit)

def register():
    identity.register_classes((*CLASSES, *panel.CLASSES))
    panel.register()
    if identity.HAS_GRID:
        identity.register_classes(grid_ui.CLASSES)
        grid_ui.register()
    engine.clean_staging()


def unregister():
    if identity.HAS_GRID:
        grid_ui.unregister()
        identity.unregister_classes(grid_ui.CLASSES)
    panel.unregister()
    identity.unregister_classes((*CLASSES, *panel.CLASSES))
