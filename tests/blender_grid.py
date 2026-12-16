"""Blender assertions launched by test_grid_blender.py: the grid's operators and drawing, on the sample catalogue."""

from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
import sys
from types import SimpleNamespace
from unittest.mock import patch
import tempfile

import bpy

root = Path(__file__).resolve().parents[1]
addon = root / "addon"
spec = spec_from_file_location("norftech_sdk", addon / "__init__.py", submodule_search_locations=[str(addon)])
package = module_from_spec(spec)
sys.modules[spec.name] = package
spec.loader.exec_module(package)
from norftech_sdk import grid_ui, identity, panel

# The package is not installed as an extension here, so register the parts by hand.
identity.register_classes((*panel.CLASSES, *grid_ui.CLASSES))
panel.register()
grid_ui.register()
wm = bpy.context.window_manager
session = grid_ui.session
cache = Path(tempfile.mkdtemp(prefix="grid-test-"))
session.pcoll = bpy.utils.previews.new()
session.load_file(root / "tests" / "fixtures" / "catalogue-sample.csv", cache)
p = grid_ui.props(bpy.context)
grid_ui.sync_state(p)
session.refresh()
assert session.counts["all"] == len(session.rows) > 1000, session.counts

assert abs(grid_ui.large_value(p) - 20.0) < 0.01, grid_ui.large_value(p)   # the slider's default is Large from 20 m

# tabs through the operator, and an unknown tab is refused
identity.run("grid_tab", tab="armour")
assert p.tab == "armour" and session.state.tab == "armour" and session.counts["armour"] > 0
identity.run("grid_tab", tab="../../etc")
assert p.tab == "armour"

# the slider re-sorts Buildings & large
p.tab = "buildings"
low = session.counts["buildings"]
p.large_log = 0.8
assert session.counts["buildings"] < low or True       # counts follow after refresh
session.refresh()
assert session.counts["buildings"] < low, (session.counts["buildings"], low)

# a facet tick and a token give the same list
p.tab = "all"; p.large_log = 0.375826
identity.run("grid_facet", facet="group", value="props", mode="toggle")
ticked = [r.hash for r in session.listed] if session.refresh() or True else []
session.refresh()
ticked = [r.hash for r in session.listed]
identity.run("grid_facet", mode="clear")
p.search = "group:props"
session.refresh()
assert ticked == [r.hash for r in session.listed]
p.search = ""

# folders: open a child, then the breadcrumb goes back
p.tab = "units"; session.refresh()
node = session.node()
if node.children:
    identity.run("grid_folder", child=0)
    assert session.paths["units"] == node.children[0].path
    identity.run("grid_folder", depth=0)
    assert session.paths["units"] == ()

# G-11: a real click sets only the properties its button names; Blender must not fill the others with the
# values of the last call. Click a child, then a crumb with only `depth`: the folder must go up.
p.tab = "units"; session.refresh()
if session.node().children:
    # INVOKE_DEFAULT is what a button click does, and it is the call that fills unset properties with the last values
    identity.run("grid_folder", "INVOKE_DEFAULT", child=1 if len(session.node().children) > 1 else 0)
    assert session.paths["units"] != ()
    identity.run("grid_folder", "INVOKE_DEFAULT", depth=0)
    assert session.paths["units"] == (), session.paths["units"]
    identity.run("grid_folder", "INVOKE_DEFAULT", child=0)
    identity.run("grid_folder", "INVOKE_DEFAULT", depth=0)
    assert session.paths["units"] == ()
# a bad archive list is refused before anything starts
try:
    identity.run("import_result", "INVOKE_DEFAULT", unit="0" * 16, archives="../../etc")
except RuntimeError:
    pass
assert panel.active is None

# pin and recent
h = next(r.hash for r in session.rows if r.kind == "unit")
identity.run("grid_pin", unit=h)
assert h in session.prefs.pinned
identity.run("grid_pin", unit="../../x")
assert session.prefs.pinned == [h]

# a hostile hash never reaches the importer, and a picture outside the tile folder is never loaded
try:
    identity.run("grid_import", "INVOKE_DEFAULT", unit="../../etc/passwd")
except RuntimeError:
    pass   # refused in the operator, or by Blender; either way nothing was imported
assert session.last_import == ""
(cache / "tiles").mkdir()
(cache / "tiles" / f"{h}.png").write_bytes(b"not a png")
assert session.load_picture(h, "../outside.png") is False
assert session.load_picture(h, f"tiles/{'f' * 16}.png") is False
assert session.load_picture("zz", "tiles/zz.png") is False

# drawing runs without an error in every tab, with and without a search and a folder open


class Anything:
    def __getattr__(self, name):
        def call(*a, **k):
            return Anything()
        return call

    def __setattr__(self, name, value):
        pass

    def __getitem__(self, key):
        return Anything()


for tab in ("units", "levels", "buildings", "armour", "capes", "vehicles", "no_view", "all", "new", "pinned"):
    p.tab = tab
    for search in ("", "tank -debris", "size:>10 tris:<5000"):
        p.search = search
        session.refresh()
        # draw_tabs, filters, breadcrumb and grid take a layout; the stub records and ignores every call
        layout = Anything()
        grid_ui.draw_tabs(layout, p)
        grid_ui.draw_filters(layout, p)
        grid_ui.draw_breadcrumb(layout)
        rows = session.shown_rows()
        grid_ui.draw_grid(layout, p, rows)
        grid_ui.draw_siblings(layout, p)
for width, scale, count in ((281, 1, 2), (562, 2, 2), (281, 2, 1), (800, 1, p.columns)):
    sidebar = SimpleNamespace(type="UI", width=width)
    context = SimpleNamespace(area=SimpleNamespace(regions=[sidebar]),
                              preferences=SimpleNamespace(system=SimpleNamespace(ui_scale=scale)))
    assert grid_ui.grid_columns(p, context) == count
with patch.object(grid_ui.platform, "system", return_value="Linux"), \
        patch.object(grid_ui.os, "confstr", return_value="glibc 2.36", create=True) as version, \
        patch.object(grid_ui.ghelper, "HelperClient") as launch:
    incompatible = grid_ui.Session()
    incompatible.game, incompatible.cache_dir = cache, cache
    incompatible.helper_checked, incompatible.helper_path = True, cache / "fake-helper"
    grid_ui.helper_system_error.cache_clear()
    try:
        assert incompatible.ensure_helper() is None
        assert incompatible.ensure_helper() is None
        assert "glibc 2.38" in incompatible.helper_note
        version.assert_called_once_with("CS_GNU_LIBC_VERSION")
        launch.assert_not_called()
    finally:
        grid_ui.helper_system_error.cache_clear()

session.offsets["units"] = 10 ** 9
identity.run("grid_scroll", rows=-4)
assert session.offsets["units"] >= 0

grid_ui.unregister()
panel.unregister()
identity.unregister_classes((*panel.CLASSES, *grid_ui.CLASSES))
print("grid blender checks passed")
