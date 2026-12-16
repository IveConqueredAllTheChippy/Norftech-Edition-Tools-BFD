"""Search and import from the Norftech sidebar."""

import json
import re
from pathlib import Path
from queue import Empty, SimpleQueue
import shutil
from tempfile import mkdtemp
from textwrap import wrap
from threading import Thread
from time import monotonic

import bpy
from bpy.app.handlers import persistent

from . import engine, identity, search
from .model import ModelImport


SLOW = {"b1d938c07e30c5db"}
BLENDER_IMPORT_NOTICE = "Blender will pause for a few seconds…"
WAITING_NOTICE = "Waiting for the move, rotate, scale or Edit Mode tool to finish…"
SAFE_VIEW_EVENTS = {"MIDDLEMOUSE", "MOUSEMOVE", "WHEELUPMOUSE", "WHEELDOWNMOUSE",
                    "NDOF_MOTION", "TIMER"}


class SearchState:
    game = None
    index = None
    entries = ()
    shown = 0
    total = 0
    folded = frozenset()
    notice = ""
    mods = ()
    changes = {}
    progress = ""
    error = ""
    searched = False
    pending = None
    command = None
    saved_controls = None
    restoring = False
    last_pick = None
    syncing = False
    filters_used = None  # The ticks the list on screen was made with
    keep = None  # The row that stays selected across a change that does not search again

    def refresh(self, context, reindex=True):
        if context is None or context.window_manager is None:
            return
        props = identity.wm_props("search", context.window_manager)
        try:
            game = engine.game_path(preferences(context).game_folder)
        except (engine.EngineError, OSError):
            return
        if self.command:
            self.command.cancel()
        command = engine.Command()
        self.command = command
        self.error = self.notice = ""
        self.last_pick = None
        self.progress = "Reading the game's file list…" if self.index is None else "Searching…"
        cache = engine.cache_root()
        index = self.index if self.game == game else None
        query, kind = props.query, props.kind
        view = dict(
            filters=active_filters(props), group=props.group, sort=props.sort,
            reverse=props.reverse, folded=self.folded,
        )
        self.filters_used = view["filters"]
        reindex = reindex or index is None
        results = SimpleQueue()
        self.pending = results

        def work():
            try:
                current, mods, changes = index, self.mods, self.changes
                if reindex:
                    args = ["index", "--game", game, "--out", cache, "--include-mods"]
                    if current is not None:
                        args.extend(["--known-fingerprint", current.fingerprint])
                    payload = json.loads(command.run(args))
                    response = payload["index"]
                    if response != "unchanged" or current is None:
                        status, _, path = response.partition(" ")
                        index_path = Path(path).resolve(strict=True)
                        if status not in ("built", "reused") or index_path.parent != cache.resolve():
                            raise engine.EngineError("Engine returned an unexpected index path")
                        with index_path.open(encoding="utf-8") as file:
                            current = search.Index(json.load(file))
                    mods = payload["mods"]
                    changes = search.mod_changes(mods)
                browse = current.browse(kind, query, changes=changes, **view)
                results.put((game, current, browse, mods, changes, ""))
            except (OSError, ValueError, RuntimeError, KeyError) as error:
                results.put((game, None, search.Browse([], 0, 0), (), {}, str(error)))

        Thread(target=work, daemon=True).start()
        if not bpy.app.timers.is_registered(search_tick):
            bpy.app.timers.register(search_tick, first_interval=0.01)

    def cancel_search(self):
        if self.command:
            self.command.cancel()
        self.command = self.pending = None
        self.progress = ""

    def clear(self):
        self.cancel_search()
        self.saved_controls = self.game = self.index = None
        self.entries = self.mods = ()
        self.changes = {}
        self.shown = self.total = 0
        self.folded = frozenset()
        self.error = self.progress = self.notice = ""
        self.searched = False


state = SearchState()
active = None


def preferences(context):
    return context.preferences.addons[__package__].preferences


def redraw():
    for wm in bpy.data.window_managers:
        for window in wm.windows:
            for area in window.screen.areas:
                if area.type == "VIEW_3D":
                    area.tag_redraw()


def search_tick():
    if state.pending is None:
        return None
    try:
        result = state.pending.get_nowait()
    except Empty:
        return 0.02
    state.game, state.index, browse, state.mods, state.changes, state.error = result
    state.entries, state.shown, state.total = browse.entries, browse.shown, browse.total
    state.progress = ""
    state.searched = not state.error
    state.pending = state.command = None
    props = identity.wm_props("search", bpy.context.window_manager)
    show_results(props)
    if not state.error and active_filters(props) != state.filters_used:
        # A new look at the game folder no longer offers a ticked value: list again without it.
        state.refresh(bpy.context, reindex=False)
    redraw()
    return None


def show_results(props, selection=0, ticks=None):
    state.syncing = True  # Filling the list must not look like the user folding a group.
    try:
        props.items.clear()
        for entry in state.entries:
            item = props.items.add()
            if entry.row is None:
                item.name, item.header, item.count = entry.group, True, entry.count
                item.group, item.folded = entry.group, entry.folded
            else:
                item.name = entry.row.label or entry.row.hash
    finally:
        state.syncing = False
    sync_filters(props, ticks)
    state.last_pick = None
    keep, state.keep = state.keep, None
    if keep is not None:
        selection = next((i for i, entry in enumerate(state.entries) if entry.row is keep), selection)
    props["selected"] = min(selection, max(0, len(state.entries) - 1))


def sync_filters(props, ticks=None):
    """Offer the values of the current view, keeping ticks the user already made."""
    if state.index is None:
        return
    restoring = ticks is not None
    if not restoring:
        ticks = {(item.feature, item.value) for item in props.filter_values if item.checked}
    wanted = [(feature, value, count) for feature in search.FEATURES[props.kind]
              for value, count in state.index.feature_values(props.kind, feature, state.changes)]
    if not restoring and [(item.feature, item.value, item.count) for item in props.filter_values] == wanted:
        return
    state.syncing = True
    try:
        props.filter_values.clear()
        for feature, value, count in wanted:
            item = props.filter_values.add()
            item.feature, item.value, item.count = feature, value, count
            item.checked = (feature, value) in ticks
    finally:
        state.syncing = False


def active_filters(props):
    """The ticks that apply: only values the current view offers (a tick left from another view does not)."""
    offered = None
    if state.index is not None:
        offered = {(feature, value) for feature in search.FEATURES[props.kind]
                   for value, _ in state.index.feature_values(props.kind, feature, state.changes)}
    filters = {}
    for item in props.filter_values:
        if item.checked and item.feature in search.FEATURES[props.kind] and (
                offered is None or (item.feature, item.value) in offered):
            filters.setdefault(item.feature, set()).add(item.value)
    return filters


def update_search(_props, context):
    if not state.restoring:
        state.refresh(context)


def update_view(props, context):
    if props.group not in search.GROUPS[props.kind]:
        props["group"] = 0
    state.folded = frozenset()
    if not state.restoring:
        state.refresh(context)


def update_group(props, context):
    state.folded = frozenset()
    if not state.restoring and not state.syncing:
        state.keep = selected(context)
        state.refresh(context, reindex=False)


def update_local(_props, context):
    """A change that needs no new look at the game folder: filters, group, sort."""
    if not state.restoring and not state.syncing:
        state.keep = selected(context)
        state.refresh(context, reindex=False)


def update_fold(_item, context):
    if state.restoring or state.syncing:
        return
    props = identity.wm_props("search", context.window_manager)
    state.folded = frozenset(item.group for item in props.items if item.header and item.folded)
    state.keep = selected(context)
    state.refresh(context, reindex=False)


def update_selection(props, context):
    if context.area is None or context.region is None or context.region.type != "UI":
        return
    if (active or state.pending is not None or not 0 <= props.selected < len(state.entries)
            or state.entries[props.selected].row is None):
        return
    mouse_target = context.area.as_pointer(), props.selected
    now = monotonic()
    previous = state.last_pick
    state.last_pick = mouse_target, now
    interval = context.preferences.inputs.mouse_double_click_time / 1000
    if previous and previous[0] == mouse_target and now - previous[1] <= interval:
        state.last_pick = None
        identity.run("import_result", "INVOKE_DEFAULT")


class ResultItem(bpy.types.PropertyGroup):
    header: bpy.props.BoolProperty()
    count: bpy.props.IntProperty()
    group: bpy.props.StringProperty()
    folded: bpy.props.BoolProperty(update=update_fold)


class FilterValue(bpy.types.PropertyGroup):
    feature: bpy.props.StringProperty()
    value: bpy.props.StringProperty()
    count: bpy.props.IntProperty()
    checked: bpy.props.BoolProperty(update=update_local)


class SearchProperties(bpy.types.PropertyGroup):
    query: bpy.props.StringProperty(name="Search", update=update_search)
    kind: bpy.props.EnumProperty(name="Filter", items=[
        ("models", "Models", ""), ("armour", "Armour", ""), ("all", "All files", ""),
    ], default="models", update=update_view)
    group: bpy.props.EnumProperty(name="Group by", items=[
        ("none", "None", ""), ("type", "Type", ""), ("name", "Name", ""), ("kit", "Kit kind", ""),
    ], default="none", update=update_group)
    sort: bpy.props.EnumProperty(name="Sort by", items=[
        ("name", "Name", ""), ("hash", "Hash", ""), ("type", "Type", ""),
    ], default="name", update=update_local)
    reverse: bpy.props.BoolProperty(name="Reverse", update=update_local)
    filter_values: bpy.props.CollectionProperty(type=FilterValue)
    show_filters: bpy.props.BoolProperty(name="Filters")
    show_filter_type: bpy.props.BoolProperty()
    show_filter_name: bpy.props.BoolProperty()
    show_filter_patched: bpy.props.BoolProperty()
    show_filter_kit: bpy.props.BoolProperty()
    body: bpy.props.EnumProperty(name="Body", items=[
        ("all", "All", ""), ("stocky", "Stocky", ""), ("slim", "Slim", ""),
    ], default="all")
    helmet: bpy.props.BoolProperty(name="Helmet", default=True)
    cape: bpy.props.BoolProperty(name="Cape", default=False)
    items: bpy.props.CollectionProperty(type=ResultItem)
    selected: bpy.props.IntProperty(update=update_selection)
    show_archives: bpy.props.BoolProperty()
    show_mods: bpy.props.BoolProperty(name="Installed mods")


class NORFTECH_UL_results(bpy.types.UIList):
    bl_idname = identity.list_id("results")
    def draw_item(self, context, layout, data, item, icon, active_data, active_propname, index):
        if item.header:
            layout.prop(item, "folded", text=f"{item.name} ({item.count})", emboss=False,
                        icon="RIGHTARROW" if item.folded else "DOWNARROW_HLT")
        else:
            layout.label(text=item.name)


def selected(context):
    offset = identity.wm_props("search", context.window_manager).selected
    return state.entries[offset].row if 0 <= offset < len(state.entries) else None


def import_selection(context, row):
    if row is None or state.index is None:
        return "", ()
    props = identity.wm_props("search", context.window_manager)
    return state.index.import_selection(row, props.body, props.helmet, props.cape)


class RunningImport:
    def __init__(self, game, unit, fingerprint, archives=(), *, all_lod_levels=False):
        self.process = engine.Command()
        self.result = SimpleQueue()
        self.scratch = Path(mkdtemp(prefix="norftech-", dir=engine.staging_root()))
        self.importer = None
        self.ready = None
        self.progress = "Loading model…"
        self.error = ""
        self.finished = False
        self.cancelled = False

        def work():
            try:
                args = engine.export_args(game, unit, self.scratch, fingerprint, archives,
                                          all_lod_levels=all_lod_levels)
                response = engine.bridge.export(args, self.process)
                self.result.put(engine.read_manifest(self.scratch, response))
            except (OSError, ValueError, RuntimeError, KeyError) as error:
                self.result.put(error)

        self.thread = Thread(target=work, daemon=True)
        self.thread.start()

    def advance(self):
        try:
            if self.importer is None:
                if self.ready is None:
                    try:
                        self.ready = self.result.get_nowait()
                    except Empty:
                        return
                if isinstance(self.ready, Exception):
                    raise self.ready
                if other_modal_running():
                    # Blender's glTF importer cannot change modes while a transform or another
                    # modal operator runs, so wait until it has ended.
                    self.progress = WAITING_NOTICE
                    return
                result, self.ready = self.ready, None
                self.importer = ModelImport(*result)
                self.progress = BLENDER_IMPORT_NOTICE
                return
            if self.importer.advance():
                self.progress = self.importer.progress
            else:
                self.finished = True
                shutil.rmtree(self.scratch, ignore_errors=True)
        except (OSError, ValueError, RuntimeError, KeyError, ReferenceError) as error:
            self.error = str(error)
            self.cleanup()

    def stop(self):
        self.cancelled = True
        self.process.cancel()
        engine.bridge.stop()
        self.thread.join()
        self.cleanup()

    def cleanup(self):
        if self.importer is not None and not self.finished:
            self.importer.cancel()
        shutil.rmtree(self.scratch, ignore_errors=True)
        self.finished = True


def is_transform(bl_idname):
    """Blender reports a running operator's id as TRANSFORM_OT_translate, not transform.translate."""
    return bl_idname.upper().replace(".", "_OT_").startswith("TRANSFORM_OT_")


def holds_import(running_ids, mode):
    """Must the Blender-side import wait, given the ids of the modal operators running and the active object's mode?

    The glTF importer switches modes, and our own code puts the active object back into Object Mode.
    Blender refuses (or crashes) while a transform runs, or while an Edit Mode tool (a loop cut, say)
    runs on the user's object. An operator that merely stays on (turning the view, an add-on's)
    must not hold the import in Object Mode, since some never end.
    """
    others = [name for name in running_ids if name.upper().replace(".", "_OT_") != identity.operator_class_id("import_result")]
    return any(is_transform(name) for name in others) or (bool(others) and mode != "OBJECT")


def other_modal_running():
    """Is something running that must finish before the import can change modes?"""
    running = [operator.bl_idname for window in bpy.context.window_manager.windows
               for operator in window.modal_operators]
    active = bpy.context.object
    return holds_import(running, active.mode if active is not None else "OBJECT")


def import_tick():
    if active is None or active.finished:
        return None
    previous = active.progress
    active.advance()
    if active.finished or active.progress != previous:
        redraw()
    if active.finished:
        return None
    return 0.12 if active.progress == BLENDER_IMPORT_NOTICE else 0.03


class NORFTECH_OT_import_result(bpy.types.Operator):
    bl_idname = identity.op("import_result")
    bl_label = "Import"
    bl_options = {"UNDO"}

    # The model grid imports by hash through this same operator, so it keeps the guards,
    # the progress line and the Cancel button of the search panel.
    unit: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})
    archives: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})   # comma-separated, for an armour piece

    def archive_list(self):
        """The archives named by the caller, or None if any is not a 16-digit hash."""
        items = tuple(item for item in self.archives.split(",") if item)
        if len(items) > 64 or not all(re.fullmatch(r"[0-9a-f]{16}", item) for item in items):
            return None
        return items

    def invoke(self, context, event):
        if self.unit:
            if (active or state.pending is not None or not re.fullmatch(r"[0-9a-f]{16}", self.unit)
                    or self.archive_list() is None):
                return {"CANCELLED"}
            if self.unit in SLOW:
                return context.window_manager.invoke_confirm(
                    self, event, title="Import ICBM silo?",
                    message="This model takes about 20 seconds to export.", confirm_text="Import",
                )
            return self.execute(context)
        row = selected(context)
        if active or state.pending is not None or not import_selection(context, row)[0]:
            return {"CANCELLED"}
        if row.hash in SLOW:
            return context.window_manager.invoke_confirm(
                self, event, title="Import ICBM silo?",
                message="This model takes about 20 seconds to export.", confirm_text="Import",
            )
        return self.execute(context)

    def execute(self, context):
        global active
        if self.unit:
            if (active is not None or state.pending is not None or not re.fullmatch(r"[0-9a-f]{16}", self.unit)
                    or self.archive_list() is None):
                return {"CANCELLED"}
            unit, archives, row = self.unit, self.archive_list(), None
        else:
            row = selected(context)
            if active is not None or row is None or state.index is None or state.pending is not None:
                return {"CANCELLED"}
            unit, archives = import_selection(context, row)
        if not unit:
            return {"CANCELLED"}
        try:
            game = engine.game_path(preferences(context).game_folder)
            if row is not None and game != state.game:
                raise engine.EngineError("The game folder has changed. Search again.")
            state.notice = ""
            fingerprint = state.index.fingerprint if state.index is not None and state.game == game else None
            active = RunningImport(game, unit, fingerprint, archives,
                                   all_lod_levels=preferences(context).import_all_lods)
        except (OSError, RuntimeError) as error:
            self.report({"ERROR"}, str(error))
            return {"CANCELLED"}
        context.window_manager.modal_handler_add(self)
        self.import_area = context.area
        self.modal_timer = context.window_manager.event_timer_add(0.1, window=context.window)
        bpy.app.timers.register(import_tick, first_interval=0.01)
        redraw()
        return {"RUNNING_MODAL"}

    def modal(self, context, event):
        global active
        if active is None or active.finished or event.type == "ESC":
            context.window_manager.event_timer_remove(self.modal_timer)
            if active is None:
                return {"CANCELLED"}
            running, active = active, None
            if not running.finished:
                if running.importer is None and running.ready is not None:
                    state.notice = "Import cancelled while it waited for the move, rotate, scale or Edit Mode tool to finish."
                running.stop()
                redraw()
                return {"CANCELLED"}
            if running.cancelled:
                redraw()
                return {"CANCELLED"}
            if running.error:
                state.notice = running.error
                self.report({"ERROR"}, running.error)
                redraw()
                return {"CANCELLED"}
            if running.importer:
                for warning in running.importer.warnings():
                    self.report({"WARNING"}, warning)
            redraw()
            return {"FINISHED"}
        if active.importer is None or event.type in SAFE_VIEW_EVENTS:
            return {"PASS_THROUGH"}
        if (event.type == "LEFTMOUSE" and self.import_area in context.window.screen.areas[:]
                and self.import_area.type == "VIEW_3D" and any(
                    region.type == "UI" and region.active_panel_category == identity.CATEGORY
                    and region.x <= event.mouse_x < region.x + region.width
                    and region.y <= event.mouse_y < region.y + region.height
                    for region in self.import_area.regions
                )):
            return {"PASS_THROUGH"}
        return {"RUNNING_MODAL"}


class NORFTECH_OT_clear_filters(bpy.types.Operator):
    bl_idname = identity.op("clear_filters")
    bl_label = "Clear filters"
    bl_description = "Untick every filter. The search text stays"

    def execute(self, context):
        props = identity.wm_props("search", context.window_manager)
        state.syncing = True
        try:
            for item in props.filter_values:
                item.checked = False
        finally:
            state.syncing = False
        state.keep = selected(context)
        state.refresh(context, reindex=False)
        return {"FINISHED"}


class NORFTECH_OT_cancel_import(bpy.types.Operator):
    bl_idname = identity.op("cancel_import")
    bl_label = "Cancel"

    def execute(self, context):
        if active is not None and not active.finished:
            active.stop()
        redraw()
        return {"FINISHED"}


def draw_wrapped(layout, context, text, *, path=False):
    width = max(16, round(context.region.width / (7 * context.preferences.system.ui_scale)) - 6)
    if path:
        *directories, basename = text.split("/")
        line = ""
        for segment in [*(directory + "/" for directory in directories), basename]:
            if line and len(line) + len(segment) > width:
                layout.label(text=line)
                line = ""
            line += segment
        if line:
            layout.label(text=line)
    else:
        for line in wrap(text, width=width, break_on_hyphens=False):
            layout.label(text=line)


class NORFTECH_PT_search(bpy.types.Panel):
    bl_idname = identity.panel_id("search")
    bl_label = "Asset Search"
    bl_space_type = "VIEW_3D"
    bl_region_type = "UI"
    bl_category = identity.CATEGORY

    def draw(self, context):
        layout = self.layout
        prefs = preferences(context)
        try:
            game = engine.game_path(prefs.game_folder)
        except (OSError, engine.EngineError):
            layout.label(text="Game folder")
            layout.prop(prefs, "game_folder", text="")
            return
        props = identity.wm_props("search", context.window_manager)
        locked = active is not None and not active.finished and active.importer is not None
        inputs = layout.column()
        inputs.enabled = not locked
        inputs.prop(props, "query")
        inputs.prop(props, "kind", expand=True)
        inputs.prop(prefs, "import_all_lods")
        if state.game == game and state.index:
            self.draw_view(inputs, props)
        if state.progress or state.error or state.notice:
            draw_wrapped(layout, context, state.progress or state.error or state.notice)
        if active and not active.finished:
            draw_wrapped(layout, context, active.progress)
            layout.operator(identity.op("cancel_import"))
        results = layout.column()
        results.enabled = not locked
        if state.game == game:
            if state.index and state.index.failed_tables:
                results.label(text="Some metadata tables could not be read.", icon="ERROR")
            if props.kind == "armour" and state.index and state.index.embedded:
                draw_wrapped(results, context, "This list comes from the SDK and may not match your game build.")
                if state.index.dropped:
                    results.label(text=f"{state.index.dropped} not shown.")
            if state.index and not state.pending:
                results.label(text=f"Showing {state.shown} of {state.total}"
                              + (f" · {', '.join(self.active_filters(props))}" if self.active_filters(props) else ""))
            if state.entries:
                results.template_list(identity.list_id("results"), "", props, "items", props, "selected", rows=8)
                self.draw_details(results, context, props)
            elif state.searched:
                results.label(text="Nothing found.")
            results.prop(props, "show_mods", icon="TRIA_DOWN" if props.show_mods else "TRIA_RIGHT",
                        emboss=False)
            if props.show_mods:
                for mod in state.mods:
                    results.label(text=f"{mod['patch']} · {mod.get('error') or str(len(mod['files'])) + ' files'}")

    @staticmethod
    def active_filters(props):
        filters = active_filters(props)
        return [f"{search.FEATURE_LABELS[feature]}: {len(values)}" for feature, values in filters.items()]

    def draw_view(self, layout, props):
        layout.prop(props, "show_filters", icon="TRIA_DOWN" if props.show_filters else "TRIA_RIGHT",
                    emboss=False, text="Filters" + (" (on)" if active_filters(props) else ""))
        if props.show_filters:
            box = layout.box()
            for feature in search.FEATURES[props.kind]:
                values = [item for item in props.filter_values if item.feature == feature]
                ticked = sum(item.checked for item in values)
                opened = getattr(props, f"show_filter_{feature}")
                box.prop(props, f"show_filter_{feature}", emboss=False,
                         icon="TRIA_DOWN" if opened else "TRIA_RIGHT",
                         text=search.FEATURE_LABELS[feature] + (f" ({ticked})" if ticked else ""))
                if opened:
                    column = box.column(align=True)
                    for item in values:
                        column.prop(item, "checked", text=f"{item.value} ({item.count})")
            box.operator(identity.op("clear_filters"))
        row = layout.row(align=True)
        row.label(text="Group")
        for value in search.GROUPS[props.kind]:
            row.prop_enum(props, "group", value)
        row = layout.row(align=True)
        row.label(text="Sort")
        for value in search.SORTS:
            row.prop_enum(props, "sort", value)
        row.prop(props, "reverse", text="", icon="SORT_DESC")

    def draw_details(self, layout, context, props):
        row = selected(context)
        if row is None:
            return
        detail = layout.box()
        if row.path:
            draw_wrapped(detail, context, row.path, path=True)
        if row.kit:
            detail.label(text=f"{row.kit_kind} {row.kit['id']}")
        else:
            detail.label(text=f"{row.hash} · {row.kind}")
        type_hash = state.index.type_hashes.get(row.kind, row.kind)
        patches = state.changes.get((row.hash, type_hash), ())
        if row.kit:
            if row.kit.get("type", "Armor") == "Armor":
                detail.prop(props, "body")
                if state.index.helmet_for(row):
                    detail.prop(props, "helmet")
                else:
                    detail.label(text="No matching helmet found.")
                detail.prop(props, "cape")
            unit_type = state.index.type_hashes.get("unit", "")
            patches = sorted({patch for unit in row.units("all").split(",")
                              for patch in state.changes.get((unit, unit_type), ())})
        for patch in patches:
            detail.label(text=f"Changed by {patch}")
        unit, _ = import_selection(context, row)
        button = detail.row()
        button.enabled = bool(unit and not active and state.pending is None)
        button.operator(identity.op("import_result"))
        if not unit:
            if row.kit and row.kit.get("type") == "Cape":
                reason = "Capes can't be imported yet."
            elif row.kit:
                reason = "This armour has no pieces for that body."
            else:
                reason = "Only models and armour can be imported."
            draw_wrapped(detail, context, reason)
        if len(row.archives) > 2:
            detail.prop(props, "show_archives", text=f"Archives ({len(row.archives)})", emboss=False,
                        icon="TRIA_DOWN" if props.show_archives else "TRIA_RIGHT")
            if not props.show_archives:
                return
        for archive in row.archives:
            detail.label(text=f"Archive {archive}")


@persistent
def stop_import_before_undo(*_):
    if active is not None and not active.finished and active.importer is not None:
        active.stop()
        state.notice = "Import stopped: the scene was changed while it ran."
        redraw()


def stop_imports_and_search():
    global active
    if bpy.app.timers.is_registered(import_tick):
        bpy.app.timers.unregister(import_tick)
    if bpy.app.timers.is_registered(search_tick):
        bpy.app.timers.unregister(search_tick)
    if active is not None:
        active.stop()
        active = None
    engine.bridge.stop()
    state.cancel_search()


SEARCH_CONTROLS = ("query", "kind", "group", "sort", "reverse", "body", "helmet", "cape", "show_archives",
                   "show_mods", "show_filters", "show_filter_type", "show_filter_name",
                   "show_filter_patched", "show_filter_kit")


@persistent
def save_search_on_load(*_):
    wm = bpy.context.window_manager
    if wm is not None:
        props = identity.wm_props("search", wm)
        ticks = {(item.feature, item.value) for item in props.filter_values if item.checked}
        state.saved_controls = ({name: getattr(props, name) for name in SEARCH_CONTROLS},
                                props.selected, ticks)
    stop_imports_and_search()


@persistent
def restore_search_on_load(*_):
    wm = bpy.context.window_manager
    saved, state.saved_controls = state.saved_controls, None
    if wm is None or saved is None:
        return
    controls, selection, ticks = saved
    props = identity.wm_props("search", wm)
    state.restoring = True
    try:
        for name, value in controls.items():
            setattr(props, name, value)
        show_results(props, selection, ticks)
    finally:
        state.restoring = False


CLASSES = (ResultItem, FilterValue, SearchProperties, NORFTECH_UL_results, NORFTECH_OT_import_result,
           NORFTECH_OT_clear_filters, NORFTECH_OT_cancel_import, NORFTECH_PT_search)


def register():
    identity.set_wm_props("search", SearchProperties)
    bpy.app.handlers.load_pre.append(save_search_on_load)
    bpy.app.handlers.load_post.append(restore_search_on_load)
    bpy.app.handlers.undo_pre.append(stop_import_before_undo)
    bpy.app.handlers.redo_pre.append(stop_import_before_undo)


def unregister():
    stop_imports_and_search()
    state.clear()
    bpy.app.handlers.load_pre.remove(save_search_on_load)
    bpy.app.handlers.load_post.remove(restore_search_on_load)
    bpy.app.handlers.undo_pre.remove(stop_import_before_undo)
    bpy.app.handlers.redo_pre.remove(stop_import_before_undo)
    identity.del_wm_props("search")
