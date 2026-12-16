"""Two add-ons built from this tree, with different identity files, register in one Blender (spec P4)."""

from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
import re
import shutil
import sys
import tempfile

import bpy

root = Path(__file__).resolve().parents[1] / "addon"


def load(name, folder):
    spec = spec_from_file_location(name, folder / "__init__.py", submodule_search_locations=[str(folder)])
    module = module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


# The lite package: the same files with another identity (and, in the real build, another manifest).
lite_dir = Path(tempfile.mkdtemp(prefix="lite-")) / "norftech_sdk_lite"
shutil.copytree(root, lite_dir, ignore=shutil.ignore_patterns("__pycache__"))
text = (lite_dir / "identity.py").read_text()
text = (text.replace('PREFIX = "norftech" ', 'PREFIX = "norftech_lite" ').replace('CLASS = "NORFTECH" ', 'CLASS = "NORFTECHLITE" ')
        .replace('CATEGORY = "Norftech" ', 'CATEGORY = "Norftech Lite" ').replace('TITLE = "Norftech SDK" ', 'TITLE = "Norftech SDK Lite" '))
assert "norftech_lite" in text and "NORFTECHLITE" in text and "Norftech Lite" in text
(lite_dir / "identity.py").write_text(text)
only_identity_differs = [p.name for p in root.glob("*.py") if p.read_text() != (lite_dir / p.name).read_text()]
assert only_identity_differs == ["identity.py"], only_identity_differs

full = load("norftech_sdk", root)
lite = load("norftech_sdk_lite", lite_dir)
from norftech_sdk import grid_ui as full_grid, identity as full_id, panel as full_panel
from norftech_sdk_lite import grid_ui as lite_grid, identity as lite_id, panel as lite_panel

# register the parts by hand (not installed as extensions here), full first, then lite
for ident, panel, grid in ((full_id, full_panel, full_grid), (lite_id, lite_panel, lite_grid)):
    ident.register_classes((*panel.CLASSES, *grid.CLASSES))
    panel.register()
    grid.register()

wm = bpy.context.window_manager
for ident in (full_id, lite_id):
    for name in ("search", "grid"):
        assert hasattr(wm, ident.wm_property(name)), (ident.PREFIX, name)
    assert hasattr(getattr(bpy.ops, ident.PREFIX), "grid_tab")
    assert hasattr(bpy.types, ident.panel_id("grid")), ident.panel_id("grid")
    assert hasattr(bpy.types, ident.panel_id("search")), ident.panel_id("search")

# each one works on its own state
full_id.run("grid_tab", tab="armour")
lite_id.run("grid_tab", tab="levels")
assert full_grid.props().tab == "armour" and lite_grid.props().tab == "levels"
assert full_grid.session is not lite_grid.session

# disabling either leaves the other working
lite_grid.unregister()
lite_panel.unregister()
lite_id.unregister_classes((*lite_panel.CLASSES, *lite_grid.CLASSES))
assert not hasattr(wm, lite_id.wm_property("grid")) and not hasattr(bpy.types, lite_id.panel_id("grid"))
full_id.run("grid_tab", tab="vehicles")
assert full_grid.props().tab == "vehicles"
full_grid.unregister()
full_panel.unregister()
full_id.unregister_classes((*full_panel.CLASSES, *full_grid.CLASSES))
print("side by side checks passed")
