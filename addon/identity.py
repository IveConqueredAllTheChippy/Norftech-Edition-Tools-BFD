"""Every name this add-on registers with Blender comes from here.

Two add-ons built from this tree (the full one and the lite one) must be able to sit in one Blender, and
Blender refuses the same operator, panel, class or property name twice. So no other file writes one of
these names out: operators, panels, lists, property groups, the properties on the window manager, the
sidebar tab and the class names are all made from the values below. The manifest and this file are the
only things that differ between the two packages.
"""

import bpy

HAS_GRID = True
PREFIX = "norftech"        # the operator namespace and the start of property names
CLASS = "NORFTECH"         # the start of class and panel names
CATEGORY = "Norftech"      # the sidebar tab
TITLE = "Norftech SDK"     # what the user sees in messages


def op(name):
    """The id of one of our operators: `<prefix>.<name>`."""
    return f"{PREFIX}.{name}"


def run(name, *args, **kwargs):
    """Call one of our operators through bpy.ops."""
    return getattr(getattr(bpy.ops, PREFIX), name)(*args, **kwargs)


def panel_id(name):
    return f"{CLASS}_PT_{name}"


def list_id(name):
    return f"{CLASS}_UL_{name}"


def operator_class_id(name):
    """How Blender spells an operator's class id in `bpy.context.window_manager.operators`."""
    return f"{CLASS}_OT_{name}".upper()


def wm_property(name):
    """The name of one of our properties on the window manager."""
    return f"{PREFIX}_{name}"


def wm_props(name, window_manager=None):
    """Read one of our property groups from the window manager."""
    return getattr(window_manager or bpy.context.window_manager, wm_property(name))


def set_wm_props(name, group_type):
    setattr(bpy.types.WindowManager, wm_property(name), bpy.props.PointerProperty(type=group_type))


def del_wm_props(name):
    delattr(bpy.types.WindowManager, wm_property(name))


def class_name(cls):
    """A Python class name unique to this package (Blender names property groups by their class name)."""
    base = cls.__name__
    for prefix in ("NORFTECH_", f"{CLASS}_"):
        if base.startswith(prefix):
            base = base[len(prefix):]
            break
    return f"{CLASS}_{base}"


def register_classes(classes):
    for cls in classes:
        cls.__name__ = class_name(cls)
        bpy.utils.register_class(cls)


def unregister_classes(classes):
    for cls in reversed(classes):
        bpy.utils.unregister_class(cls)
