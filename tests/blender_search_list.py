"""Blender assertions launched by test_search_list.py: a finished search fills the list the panel draws."""

from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
from queue import SimpleQueue
import sys
from types import SimpleNamespace

import bpy


addon = Path(__file__).resolve().parents[1] / "addon"
spec = spec_from_file_location("norftech_sdk", addon / "__init__.py", submodule_search_locations=[str(addon)])
package = module_from_spec(spec)
sys.modules[spec.name] = package
spec.loader.exec_module(package)
from norftech_sdk import identity, panel

# The package is not installed as an extension here, so register the parts by hand.
identity.register_classes(panel.CLASSES)
panel.register()
props = identity.wm_props("search", bpy.context.window_manager)
rows = [SimpleNamespace(label=f"unit {i}", hash=f"{i:016x}") for i in range(3)]
entries = [SimpleNamespace(row=row, group="", count=0, folded=False) for row in rows]
browse = SimpleNamespace(entries=entries, shown=3, total=8138)
panel.state.filters_used = panel.active_filters(props)
panel.state.pending = SimpleQueue()
panel.state.pending.put(("/game", None, browse, [], {}, ""))

# The timer that receives the search result must fill the list.
assert panel.search_tick() is None
assert [item.name for item in props.items] == ["unit 0", "unit 1", "unit 2"], list(props.items)
assert panel.state.shown == 3 and panel.state.pending is None

# P8: a second search replaces the rows, and a group header folds through its update callback.
header = SimpleNamespace(row=None, group="Type: gun", count=2, folded=False)
second = SimpleNamespace(entries=[header, entries[0]], shown=1, total=8138)
panel.state.pending = SimpleQueue()
panel.state.pending.put(("/game", None, second, [], {}, ""))
assert panel.search_tick() is None
assert [item.name for item in props.items] == ["Type: gun", "unit 0"], list(props.items)
assert props.items[0].header and props.items[0].count == 2

# P10: every update callback of the search panel runs without raising (no game folder: they stop before the engine).
panel.preferences = lambda context: SimpleNamespace(game_folder="")
props.items[0].folded = True          # update_fold
assert panel.state.folded == frozenset({"Type: gun"}), panel.state.folded
props.query = "rifle"                 # update_search
props.kind = "armour"                 # update_view
props.group = "none"                  # update_group
props.reverse = True                  # update_local
props.selected = 1                    # update_selection (no UI region here: returns)
print("search list ok")
