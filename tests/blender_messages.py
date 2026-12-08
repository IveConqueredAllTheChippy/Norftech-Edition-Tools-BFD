"""Blender assertions launched by test_messages.py: the add-on's own words when an import stops, and the wait for a running operation."""

from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
import sys
from types import SimpleNamespace

import bpy


addon = Path(__file__).resolve().parents[1] / "addon"
spec = spec_from_file_location("norftech_sdk", addon / "__init__.py", submodule_search_locations=[str(addon)])
package = module_from_spec(spec)
sys.modules[spec.name] = package
spec.loader.exec_module(package)
from norftech_sdk import model, panel

BLENDERS_WORDS = "StructRNA of type Material has been removed"


def importer(steps):
    result = model.ModelImport.__new__(model.ModelImport)
    result.created = {name: set() for name in model.COLLECTIONS}
    result.progress = ""
    result.steps = steps
    return result


def purged_during_a_step():
    yield "Preparing materials…"
    raise ReferenceError(BLENDERS_WORDS)


# Purging unused data in another window ends the import in our words.
running = importer(purged_during_a_step())
assert running.advance()
try:
    running.advance()
except ReferenceError as error:
    assert BLENDERS_WORDS not in str(error), error
    assert str(error).startswith("Import stopped:"), error
else:
    raise AssertionError("The purged material must stop the import")

# The same words reach the panel when the running import fails like that.
failing = panel.RunningImport.__new__(panel.RunningImport)
failing.importer = importer(purged_during_a_step())
failing.result = None
failing.progress = failing.error = ""
failing.finished = False
failing.scratch = Path("/nonexistent-norftech-scratch")
failing.advance()
failing.advance()
assert failing.error.startswith("Import stopped:") and BLENDERS_WORDS not in failing.error, failing.error
assert failing.finished

# An undo that stops an import leaves a message in the panel.
stopped = []
fake = SimpleNamespace(finished=False, importer=object(), stop=lambda: stopped.append(True))
panel.state.notice = ""
panel.active = fake
panel.stop_import_before_undo()
assert stopped == [True]
assert panel.state.notice == "Import stopped: the scene was changed while it ran.", panel.state.notice
panel.active = None
panel.state.notice = ""
panel.stop_import_before_undo()  # Nothing is running: no message.
assert panel.state.notice == ""
# A transform (or any other modal operator) holds the import back, and the model waits for it.
from queue import SimpleQueue

assert "modal_operators" in bpy.types.Window.bl_rna.properties, "the guard needs Window.modal_operators"
for idname, waits in (("TRANSFORM_OT_translate", True), ("transform.rotate", True), ("TRANSFORM_OT_resize", True),
                      ("NORFTECH_OT_IMPORT_RESULT", False), ("VIEW3D_OT_rotate", False),
                      ("VIEW3D_OT_view_orbit", False), ("SOMEADDON_OT_always_on", False)):
    assert panel.is_transform(idname) is waits, idname
ours = "NORFTECH_OT_IMPORT_RESULT"
for ids, mode, waits in (
    ([ours, "TRANSFORM_OT_translate"], "OBJECT", True), (["transform.rotate"], "OBJECT", True),
    ([ours], "OBJECT", False), ([ours, "SOMEADDON_OT_always_on"], "OBJECT", False),
    ([ours, "VIEW3D_OT_rotate"], "OBJECT", False),
    ([ours, "MESH_OT_loopcut_slide"], "EDIT", True),       # a loop cut on the user's object in Edit Mode
    ([ours], "EDIT", False),                                # Edit Mode with no tool running imports
    ([ours, "SOMEADDON_OT_always_on"], "EDIT", True),
    ([ours, "MESH_OT_loopcut_slide"], "OBJECT", False),
):
    assert panel.holds_import(ids, mode) is waits, (ids, mode)
assert panel.other_modal_running() is False  # nothing runs in a background Blender
built = []
real_model_import, real_check = panel.ModelImport, panel.other_modal_running
panel.ModelImport = lambda folder, data: built.append((folder, data)) or "imported"
try:
    waiting = panel.RunningImport.__new__(panel.RunningImport)
    waiting.importer = None
    waiting.ready = None
    waiting.result = SimpleQueue()
    waiting.result.put(("folder", {}))
    waiting.progress = waiting.error = ""
    waiting.finished = False
    panel.other_modal_running = lambda: True
    waiting.advance()
    waiting.advance()
    assert not built and waiting.importer is None and waiting.progress == panel.WAITING_NOTICE
    assert not waiting.error and not waiting.finished
    panel.other_modal_running = lambda: False
    waiting.advance()
    assert built == [("folder", {})] and waiting.importer == "imported" and waiting.ready is None
finally:
    panel.ModelImport, panel.other_modal_running = real_model_import, real_check
print("messages ok")
