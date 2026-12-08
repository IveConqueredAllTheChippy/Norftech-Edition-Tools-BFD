import bpy

from . import engine, panel
from .model import import_model


class NORFTECH_Preferences(bpy.types.AddonPreferences):
    bl_idname = __package__

    game_folder: bpy.props.StringProperty(name="Game folder", subtype="DIR_PATH")

    def draw(self, context):
        self.layout.prop(self, "game_folder")
        try:
            engine.game_path(self.game_folder)
            engine.check_engine(preferences=True)
            status = "Engine ready"
        except (OSError, ValueError, KeyError, engine.EngineError) as error:
            status = str(error)
        self.layout.label(text=status)


class NORFTECH_OT_import_unit(bpy.types.Operator):
    bl_idname = "norftech.import_unit"
    bl_label = "Import Helldivers 2 Unit"
    bl_options = {"REGISTER", "UNDO"}

    unit: bpy.props.StringProperty(name="Unit hash")

    def execute(self, context):
        game = context.preferences.addons[__package__].preferences.game_folder
        if not game:
            self.report({"ERROR"}, "Select the game folder in Norftech SDK preferences")
            return {"CANCELLED"}
        try:
            with engine.stage_model(game, self.unit) as (folder, data):
                warnings = import_model(folder, data)
        except (OSError, ValueError, RuntimeError, KeyError) as error:
            self.report({"ERROR"}, str(error))
            return {"CANCELLED"}
        for warning in warnings:
            self.report({"WARNING"}, warning)
        return {"FINISHED"}


CLASSES = (NORFTECH_Preferences, NORFTECH_OT_import_unit)

def register():
    for cls in (*CLASSES, *panel.CLASSES):
        bpy.utils.register_class(cls)
    panel.register()
    engine.clean_staging()


def unregister():
    panel.unregister()
    for cls in reversed((*CLASSES, *panel.CLASSES)):
        bpy.utils.unregister_class(cls)
