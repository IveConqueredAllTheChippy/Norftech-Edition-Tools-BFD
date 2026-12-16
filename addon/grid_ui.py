"""The model grid inside Blender: tabs, tree, filters, search, tiles in view, import on click.

The logic lives in `grid/` and has its own tests without Blender. This file only draws it, and starts
the catalogue build and the tile helper.
"""

from functools import cache
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
from tempfile import mkdtemp
import re
import stat
from textwrap import wrap
from threading import Thread
import time

import bpy
import bpy.utils.previews

from . import engine, identity, panel
from .grid import catalogue as cat, helper as ghelper, prefs as gprefs, tiles as gtiles, tree as gtree, view

CATEGORY = identity.CATEGORY
TICK = 0.25
HASH = re.compile(r"[0-9a-f]{16}")
FACET_LABELS = {"group": "Group", "faction": "Faction", "biome": "Biome", "size_band": "Size",
                "tris_band": "Triangles", "archive": "Archive", "named": "Named", "lods": "LODs",
                "origin": "Origin", "footprint": "Footprint"}
SORT_ITEMS = [("name", "Name", ""), ("folder", "Folder", ""), ("triangles", "Triangles", ""),
              ("all_triangles", "All-LOD triangles", ""), ("size", "Model size", ""),
              ("size_mismatch", "Size mismatch", "")]
TILE_HELPER = {"Linux": "sdk-tiles-linux-amd64", "Windows": "sdk-tiles-windows-amd64.exe"}


@cache
def helper_system_error():
    if platform.system() != "Linux":
        return ""
    try:
        runtime = os.confstr("CS_GNU_LIBC_VERSION") or ""
    except (OSError, ValueError):
        runtime = ""
    match = re.match(r"glibc (\d+)\.(\d+)", runtime)
    if match is None or tuple(map(int, match.groups())) < (2, 38):
        return "The tile helper needs glibc 2.38 or newer. Importing still works."
    return ""


class Session:
    """Everything the grid keeps between redraws. One per Blender session."""

    def __init__(self):
        self.reset()
        self.prefs = gprefs.Prefs()

    def reset(self):
        self.game = None
        self.rows = []
        self.by_hash = {}
        self.build = ""
        self.status = ""           # what the grid is doing, or why it cannot
        self.loading = False
        self.error = ""
        self.state = view.State()
        self.sched = gtiles.Scheduler()
        self.helper = None
        self.helper_note = ""
        self.helper_checked = False
        self.helper_path = None
        self.pcoll = None
        self.cache_dir = None
        self.paths = {}            # tab -> folder path, remembered per tab
        self.offsets = {}          # tab -> first row shown
        self.direction = 1
        self.dirty = True
        self.listed = []
        self.tree = None
        self.counts = {}
        self.facet_open = None
        self.last_import = ""
        self.thread = None
        self.result = None

    # --- loading ---------------------------------------------------------------------------
    def load_file(self, csv_path, cache_dir, game=None):
        """Use a catalogue file that is already on disk (also what the tests and screenshots use)."""
        self.rows = cat.load(csv_path)
        self.by_hash = {r.hash: r for r in self.rows}
        self.build = Path(csv_path).stem.removeprefix("catalogue-")
        self.cache_dir = Path(cache_dir)
        self.game = game
        self.dirty = True
        self.status = ""

    def start_loading(self, game):
        if self.loading:
            return
        self.loading = True
        self.error = ""
        self.status = "Reading the game's model list…"

        def work():
            try:
                engine.check_engine(make_executable=True)
                answer = engine.Command().run(["index", "--game", game, "--out", engine.cache_root()])
                fingerprint = Path(answer.split(" ", 1)[1].strip()).stem
                if not re.fullmatch(r"[0-9a-f]{64}", fingerprint):
                    raise engine.EngineError("The engine returned an unexpected index.")
                build = fingerprint[:16]
                folder = Path(bpy.utils.extension_path_user(__package__, path="catalogues", create=True))
                csv_path = folder / f"catalogue-{build}.csv"
                json_path = folder / f"catalogue-{build}.json"
                if not cat.valid(csv_path, json_path):
                    scratch = Path(mkdtemp(prefix="catalogue-", dir=folder))
                    try:
                        engine.Command().run(["catalogue", "--game", game, "--out", scratch, "--build-id", build])
                        if not cat.valid(scratch / csv_path.name, scratch / json_path.name):
                            raise engine.EngineError("The engine wrote an unexpected model list.")
                        os.replace(scratch / csv_path.name, csv_path)
                        os.replace(scratch / json_path.name, json_path)
                    finally:
                        shutil.rmtree(scratch, ignore_errors=True)
                cache = Path(bpy.utils.extension_path_user(__package__, path=f"tiles/{build}", create=True))
                self.result = (csv_path, cache, game)
            except Exception as error:   # a thread that dies leaves the panel on "Reading…" for good
                self.result = error

        self.thread = Thread(target=work, daemon=True)
        self.thread.start()

    def poll_loading(self):
        if self.result is None:
            return
        result, self.result = self.result, None
        self.loading = False
        if isinstance(result, Exception):
            self.error, self.status = str(result), ""
            return
        try:
            self.load_file(*result)
        except (OSError, ValueError, KeyError) as error:
            self.error = f"The model list could not be read: {error}"

    # --- the tile helper -------------------------------------------------------------------
    def tiles_path(self):
        """The helper's path if it is installed and matches the pin; the answer is kept for the session, so a
        missing or mismatched helper is not looked up (and hashed) on every redraw."""
        if not self.helper_checked:
            self.helper_checked, self.helper_path = True, self._find_tiles()
        return self.helper_path

    def _find_tiles(self):
        name = TILE_HELPER.get(platform.system())
        path = engine.ADDON / "bin" / name if name else None
        if path is None or not path.is_file():
            return None
        pin = json.loads((engine.ADDON / "engine-pin.json").read_text(encoding="utf-8"))
        expected = pin.get("tiles_sha256", {}).get(platform.system().lower())
        if not expected:
            return None
        with path.open("rb") as binary:
            if hashlib.file_digest(binary, "sha256").hexdigest() != expected:
                return None
        if platform.system() == "Linux":      # an installed extension does not keep the executable bit
            path.chmod(path.stat().st_mode | stat.S_IXUSR)
        return path

    def ensure_helper(self):
        if self.helper is not None or self.cache_dir is None or self.game is None:
            return self.helper
        path = self.tiles_path()
        if path is None:
            self.helper_note = "The tile helper is not installed, so tiles show sizes only. Importing still works."
            return None
        self.helper_note = helper_system_error()
        if self.helper_note:
            return None
        self.helper = ghelper.HelperClient([str(path), "serve", "--stdio", "--data", str(Path(self.game) / "data"),
                                            "--cache", str(self.cache_dir)])
        return self.helper

    def stop_helper(self):
        if self.helper is not None:
            self.helper.stop()
            self.helper = None

    def load_picture(self, h, png):
        """A picture is loaded only from inside the tile folder and only under its own hash."""
        if self.pcoll is None or not HASH.fullmatch(h) or self.cache_dir is None:
            return False
        path = (self.cache_dir / png).resolve()
        if not path.is_relative_to(self.cache_dir.resolve()) or path.name != f"{h}.png" or not path.is_file():
            return False
        if h in self.pcoll:
            self.pcoll[h].reload()
        else:
            self.pcoll.load(h, str(path), "IMAGE")
        return True

    # --- what is listed --------------------------------------------------------------------
    def refresh(self):
        if not self.dirty:
            return
        self.dirty = False
        recent, pinned = self.prefs.recent, self.prefs.pinned
        self.listed = view.select(self.rows, self.state, pinned, recent)
        self.counts = view.tab_counts(self.rows, self.state, pinned, recent)
        self.tree = gtree.build(self.listed, all_rows=self.rows)
        path = self.paths.get(self.state.tab, ())
        while path and self.tree.find(path) is None:
            path = path[:-1]
        self.paths[self.state.tab] = path

    def node(self):
        self.refresh()
        return self.tree.find(self.paths.get(self.state.tab, ())) or self.tree

    def shown_rows(self):
        """The rows of the folder open now; with a search, all matches across folders."""
        self.refresh()
        if self.state.search.strip():
            return self.listed
        node = self.node()
        order = {r.hash: i for i, r in enumerate(self.listed)}
        return sorted(node.rows, key=lambda r: order.get(r.hash, 0))

    def mark(self):
        self.dirty = True


session = Session()


def props(context=None):
    return identity.wm_props("grid", (context or bpy.context).window_manager)


def sync_state(p):
    """Copy the panel's controls into the session's State (the logic's input)."""
    s = session.state
    s.tab, s.search = p.tab, p.search
    s.large_from = view.clamp_large(5.0 * 40.0 ** p.large_log)
    s.named_only, s.hide_no_preview, s.armour = p.named_only, p.hide_no_preview, p.armour
    s.sort, s.sort2, s.descending = p.sort, p.sort2, p.descending


def changed(self, context):
    sync_state(self)
    session.mark()
    save_prefs(context)
    redraw()


def save_prefs(context):
    try:
        preferences = context.preferences.addons[__package__].preferences
        preferences.grid_prefs = session.prefs.to_json()
        preferences.grid_large_log = props(context).large_log
    except (KeyError, AttributeError):
        pass


def redraw():
    for window in bpy.context.window_manager.windows:
        for area in window.screen.areas:
            if area.type == "VIEW_3D":
                area.tag_redraw()


def tab_items(self, context):
    return [(t, view.LABELS[t], "") for t in view.TAB_ORDER]


class GridProps(bpy.types.PropertyGroup):
    tab: bpy.props.EnumProperty(name="Tab", items=tab_items, update=changed)
    search: bpy.props.StringProperty(name="Search", update=changed, options={"TEXTEDIT_UPDATE"},
                                     description="Words, -word to leave one out, and tab: group: folder: archive: size: tris: new: unnamed:")
    large_log: bpy.props.FloatProperty(name="Large from", min=0.0, max=1.0, default=0.375804, update=changed, subtype="FACTOR",
                                       description="Models at least this many metres across (box in the unit file) are in Buildings & large. 5 to 200 m")
    named_only: bpy.props.BoolProperty(name="Named only", update=changed)
    hide_no_preview: bpy.props.BoolProperty(name="Hide no preview", update=changed)
    armour: bpy.props.EnumProperty(name="Armour pieces", update=changed, items=[
        ("any", "Any", ""), ("only", "Only", ""), ("none", "None", "")])
    sort: bpy.props.EnumProperty(name="Sort", items=SORT_ITEMS, default="name", update=changed)
    sort2: bpy.props.EnumProperty(name="Then", items=SORT_ITEMS, default="folder", update=changed)
    descending: bpy.props.BoolProperty(name="Descending", update=changed)
    columns: bpy.props.IntProperty(name="Columns", min=2, max=10, default=5, update=changed)
    page_rows: bpy.props.IntProperty(name="Rows", min=1, max=12, default=4, update=changed)


def large_value(p):
    return view.clamp_large(5.0 * 40.0 ** p.large_log)


# --- operators -----------------------------------------------------------------------------
class NORFTECH_OT_grid_open(bpy.types.Operator):
    bl_idname = identity.op("grid_open")
    bl_label = "Open the model grid"
    bl_description = "Read the game's model list and open the grid"

    def execute(self, context):
        preferences = context.preferences.addons[__package__].preferences
        try:
            game = str(engine.game_path(preferences.game_folder))
        except (OSError, engine.EngineError) as error:
            self.report({"ERROR"}, str(error))
            return {"CANCELLED"}
        session.prefs = gprefs.Prefs.from_json(preferences.grid_prefs)
        props(context).large_log = min(1.0, max(0.0, preferences.grid_large_log))
        sync_state(props(context))
        if session.pcoll is None:
            session.pcoll = bpy.utils.previews.new()
        session.start_loading(game)
        redraw()
        return {"FINISHED"}


class NORFTECH_OT_grid_tab(bpy.types.Operator):
    bl_idname = identity.op("grid_tab")
    bl_label = "Tab"
    bl_description = "Show this tab"
    tab: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})

    def execute(self, context):
        if self.tab in view.TAB_ORDER:
            props(context).tab = self.tab
        return {"FINISHED"}


class NORFTECH_OT_grid_folder(bpy.types.Operator):
    bl_idname = identity.op("grid_folder")
    bl_label = "Open folder"
    bl_description = "Open this folder; the breadcrumb goes back up"
    depth: bpy.props.IntProperty(options={"HIDDEN", "SKIP_SAVE"})        # breadcrumb: keep this many folders (0: the tab)
    child: bpy.props.IntProperty(default=-1, options={"HIDDEN", "SKIP_SAVE"})   # open the child with this index

    def execute(self, context):
        tab = session.state.tab
        path = session.paths.get(tab, ())
        if self.child >= 0:
            node = session.node()
            if self.child < len(node.children):
                path = node.children[self.child].path
        else:
            chain = session.tree.chain(path) or []
            path = chain[self.depth - 1].path if 0 < self.depth <= len(chain) else ()
        session.paths[tab] = path
        session.offsets[tab] = 0
        redraw()
        return {"FINISHED"}


class NORFTECH_OT_grid_scroll(bpy.types.Operator):
    bl_idname = identity.op("grid_scroll")
    bl_label = "Scroll"
    bl_description = "Show the previous or next page of models"
    rows: bpy.props.IntProperty(options={"HIDDEN", "SKIP_SAVE"})

    def execute(self, context):
        p = props(context)
        tab = session.state.tab
        total = len(session.shown_rows())
        old = session.offsets.get(tab, 0)
        columns = grid_columns(p, context)
        new = max(0, min(old + self.rows * columns, max(0, total - 1)))
        session.offsets[tab] = new - new % columns
        session.direction = 1 if new >= old else -1
        redraw()
        return {"FINISHED"}


class NORFTECH_OT_grid_pin(bpy.types.Operator):
    bl_idname = identity.op("grid_pin")
    bl_label = "Pin"
    bl_description = "Pin or unpin this model"
    unit: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})

    def execute(self, context):
        if HASH.fullmatch(self.unit):
            session.prefs.toggle_pin(self.unit)
            save_prefs(context)
            session.mark()
            redraw()
        return {"FINISHED"}


class NORFTECH_OT_grid_import(bpy.types.Operator):
    bl_idname = identity.op("grid_import")
    bl_label = "Import"
    bl_description = "Import this model; a large model is drawn first"
    unit: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})

    archive_count: bpy.props.IntProperty(options={"HIDDEN", "SKIP_SAVE"})

    @classmethod
    def description(cls, context, properties):
        count = properties.archive_count
        if count > 1:
            return (f"Found in {count} archives, which can give it different looks. "
                    "This imports one of them. To get a kit's own look, import the kit from the search panel.")
        return cls.bl_description

    def invoke(self, context, event):
        row = session.by_hash.get(self.unit)
        if row is None or not HASH.fullmatch(self.unit):
            return {"CANCELLED"}
        info = session.sched.get(self.unit)
        if info.slow and info.state != "drawn" and not info.asked:
            self.draw_slow(info)                      # first click draws the tile, the next imports
            return {"FINISHED"}
        if row.kind != "unit":
            self.report({"INFO"}, "Armour kits are imported from the search panel.")
            return {"CANCELLED"}
        unit, archives = gtiles.import_selection(row)
        result = identity.run("import_result", "INVOKE_DEFAULT", unit=unit, archives=",".join(archives))
        if "CANCELLED" not in result:
            session.prefs.imported(self.unit)
            session.last_import = self.unit
            save_prefs(context)
            session.mark()
        return {"FINISHED"}

    def draw_slow(self, info):
        requested = session.sched.click_slow(self.unit)
        helper = session.ensure_helper()
        if helper is not None and requested:
            try:
                helper.render(requested, click=True)
            except ghelper.HelperError:
                pass


class NORFTECH_OT_grid_facet(bpy.types.Operator):
    bl_idname = identity.op("grid_facet")
    bl_label = "Facet"
    bl_description = "Open this filter's values, or tick one"
    facet: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})
    value: bpy.props.StringProperty(options={"HIDDEN", "SKIP_SAVE"})
    mode: bpy.props.EnumProperty(items=[("toggle", "", ""), ("open", "", ""), ("clear", "", "")], options={"HIDDEN", "SKIP_SAVE"})

    def execute(self, context):
        s = session.state
        if self.mode == "clear":
            s.facets = {}
        elif self.mode == "open":
            session.facet_open = None if session.facet_open == self.facet else self.facet
        elif self.facet in view.FACETS:
            ticked = s.facets.setdefault(self.facet, set())
            ticked.symmetric_difference_update({self.value})
            if not ticked:
                del s.facets[self.facet]
        session.mark()
        redraw()
        return {"FINISHED"}


class NORFTECH_OT_grid_make_tiles(bpy.types.Operator):
    bl_idname = identity.op("grid_make_tiles")
    bl_label = "Make tiles for…"
    bl_description = "Queue tiles behind what is in view"
    scope: bpy.props.EnumProperty(items=[("view", "This view", "Every model the current tab and filters list"),
                                         ("folder", "This folder", "The folder open now"),
                                         ("search", "This search", "Every match of the search box"),
                                         ("archives", "Ticked archives", "Every model of the archives ticked in the Archive filter")],
                                  options={"HIDDEN", "SKIP_SAVE"})

    def execute(self, context):
        rows = {"view": session.listed, "folder": session.node().rows if session.tree else [],
                "search": session.listed if session.state.search.strip() else [],
                "archives": [r for r in session.rows if set(r.archives) & session.state.facets.get("archive", set())]}[self.scope]
        added = session.sched.make_tiles(rows)
        self.report({"INFO"}, f"{added} tiles queued.")
        return {"FINISHED"}


class NORFTECH_OT_grid_stop_helper(bpy.types.Operator):
    bl_idname = identity.op("grid_stop_helper")
    bl_label = "Stop tile helper"
    bl_description = "Stop the program that draws tiles; it starts again when tiles are needed"

    def execute(self, context):
        session.stop_helper()
        return {"FINISHED"}


# --- drawing -------------------------------------------------------------------------------
TILE_MIN_WIDTH = 108
GRID_HORIZONTAL_PADDING = 34


def grid_width(region, context):
    return region.width / context.preferences.system.ui_scale - GRID_HORIZONTAL_PADDING


def wrapped(lines, columns, limit=5):
    """Tile text, wrapped to the tile's width so a reason is never cut off."""
    region = bpy.context.region
    width = max(14, int((grid_width(region, bpy.context) if region else 660) / max(1, columns) / 7.2))
    out = []
    for line in lines:
        out.extend(wrap(line, width) or [""])
    return out[:limit]


def grid_columns(p, context):
    regions = context.area.regions if context.area else ()
    sidebar = next((region for region in regions if region.type == "UI"), None)
    if sidebar is None:
        return p.columns
    return min(p.columns, max(1, int(grid_width(sidebar, context) // TILE_MIN_WIDTH)))


def draw_tile(layout, row, columns):
    info = session.sched.get(row.hash)
    face = gtiles.face(row, info)
    box = layout.box()
    col = box.column(align=True)
    icon = 0
    if face.kind == "picture" and session.pcoll is not None and row.hash in session.pcoll:
        icon = session.pcoll[row.hash].icon_id
    if icon:
        col.template_icon(icon_value=icon, scale=4.0)
    else:
        col.alert = face.red
        for line in wrapped(face.lines, columns):
            col.label(text=line)
        col.alert = False
    if face.archive_count:
        region = bpy.context.region
        if region and grid_width(region, bpy.context) / columns < TILE_MIN_WIDTH:
            col.label(text="", icon="FILE_ARCHIVE")
            col.label(text=str(face.archive_count))
        else:
            col.label(text=f"{face.archive_count} archives")
    if face.badge:
        col.alert = True
        for line in wrapped([face.badge], columns, limit=2):
            col.label(text=line, icon="ERROR")
        col.alert = False
    for label in wrapped([face.title], columns, limit=3):
        col.label(text=label)
    line = col.row(align=True)
    line.enabled = "not_readable" not in row.flags
    op = line.operator(identity.op("grid_import"), text="Import", icon="IMPORT")
    if row.kind == "unit":
        op.unit = row.hash
        op.archive_count = face.archive_count
    star = line.operator(identity.op("grid_pin"), text="", icon="SOLO_ON" if row.hash in session.prefs.pinned else "SOLO_OFF")
    star.unit = row.hash if row.kind == "unit" else ""
    box.separator(factor=0.1)


def draw_filters(layout, p):
    box = layout.box()
    row = box.row(align=True)
    row.prop(p, "named_only", toggle=True)
    row.prop(p, "hide_no_preview", toggle=True)
    row = box.row(align=True)
    row.prop(p, "armour", expand=True)
    row = box.row(align=True)
    row.prop(p, "sort", text="")
    row.prop(p, "sort2", text="then")
    row.prop(p, "descending", text="", icon="SORT_DESC" if p.descending else "SORT_ASC")
    applicable = [f for f in view.FACETS if f not in ("origin", "footprint") or p.tab == "levels"]
    flow = box.grid_flow(columns=3, even_columns=True, align=True)
    for f in applicable:
        op = flow.operator(identity.op("grid_facet"), text=FACET_LABELS[f], depress=(f in session.state.facets))
        op.facet, op.mode = f, "open"
    if session.facet_open:
        counts = view.facet_counts(session.rows, session.state, session.facet_open, session.prefs.pinned, session.prefs.recent)
        ticked = session.state.facets.get(session.facet_open, set())
        col = box.column(align=True)
        for value, n in counts.most_common(14):
            op = col.operator(identity.op("grid_facet"), text=f"{value} ({n})", icon="CHECKBOX_HLT" if value in ticked else "CHECKBOX_DEHLT")
            op.facet, op.value, op.mode = session.facet_open, value, "toggle"
    if session.state.facets:
        op = box.operator(identity.op("grid_facet"), text="Clear facets", icon="X")
        op.mode = "clear"



def draw_tabs(layout, p):
    region = bpy.context.region
    columns = 2 if region is not None and region.width >= 520 else 1   # a count must never be cut off
    flow = layout.grid_flow(columns=columns, even_columns=True, align=True)
    for t in view.TAB_ORDER:
        op = flow.operator(identity.op("grid_tab"), text=f"{view.LABELS[t]}  {session.counts.get(t, 0):,}", depress=(t == p.tab))
        op.tab = t


def draw_breadcrumb(layout):
    if session.state.search.strip():
        layout.label(text=f"{len(session.listed):,} matches across folders")
        return
    tab = session.state.tab
    path = session.paths.get(tab, ())
    row = layout.row(align=True)
    op = row.operator(identity.op("grid_folder"), text=view.LABELS[tab], emboss=bool(path))
    op.depth = 0
    chain = session.tree.chain(path) or []
    for i, node in enumerate(chain, 1):
        op = row.operator(identity.op("grid_folder"), text=node.label, emboss=i < len(chain))
        op.depth = i
    node = session.node()
    flow = layout.grid_flow(columns=2, even_columns=True, align=True)
    for i, child in enumerate(node.children):
        label = f"{child.label[:30]} ({child.total})" + (f" · {child.note}" if child.note else "")
        op = flow.operator(identity.op("grid_folder"), text=label[:60], icon="FILE_FOLDER")
        op.child = i
    if path and path[0] == gtree.UNNAMED and node.note:
        layout.label(text=node.note, icon="INFO")


def draw_grid(layout, p, rows):
    tab = session.state.tab
    offset = session.offsets.get(tab, 0)
    columns = grid_columns(p, bpy.context)
    per_page = columns * p.page_rows
    offset = min(offset, max(0, len(rows) - 1))
    offset -= offset % columns
    page = rows[offset: offset + per_page]
    head = layout.row(align=True)
    head.label(text=f"{offset + 1 if rows else 0}–{offset + len(page)} of {len(rows):,}")
    up = head.operator(identity.op("grid_scroll"), text="", icon="TRIA_UP")
    up.rows = -p.page_rows
    down = head.operator(identity.op("grid_scroll"), text="", icon="TRIA_DOWN")
    down.rows = p.page_rows
    make = layout.row(align=True)
    make.label(text="Make tiles for")
    for scope, label in (("view", "View"), ("folder", "Folder"), ("search", "Search"), ("archives", "Archives")):
        make.operator(identity.op("grid_make_tiles"), text=label).scope = scope
    schedule(rows, offset, offset + per_page)
    flow = layout.grid_flow(columns=columns, even_columns=True, even_rows=False, row_major=True)
    for row in page:
        draw_tile(flow, row, columns)
    if not rows:
        layout.label(text="Nothing in this view.")


def schedule(rows, first, last):
    """The grid asks for what is on screen; the helper answers through the timer."""
    helper = session.ensure_helper()
    if helper is None or session.cache_dir is None:
        return
    plan = session.sched.plan(rows, first, last, session.direction)
    try:
        if plan.cancel:
            session.sched.forget(helper.cancel_units(plan.cancel) or plan.cancel)
        if plan.render:
            helper.render(plan.render)
    except ghelper.HelperError:
        session.sched.forget(plan.render)


def draw_siblings(layout, p):
    row = session.by_hash.get(session.last_import)
    if row is None:
        return
    near = gprefs.siblings(session.rows, row)
    if not near:
        return
    box = layout.box()
    box.label(text=f"More in {row.folder.rsplit('/', 1)[-1] or 'this folder'}")
    flow = box.grid_flow(columns=p.columns, even_columns=True, align=True)
    for r in near[: p.columns * 2]:
        flow.operator(identity.op("grid_import"), text=r.label[:16]).unit = r.hash


class NORFTECH_PT_grid(bpy.types.Panel):
    bl_idname = identity.panel_id("grid")
    bl_label = "Model Grid"
    bl_space_type = "VIEW_3D"
    bl_region_type = "UI"
    bl_category = CATEGORY
    bl_order = 0                      # above the search panel

    def draw(self, context):
        layout = self.layout
        p = props(context)
        if session.loading:
            layout.label(text=session.status or "Loading…")
            return
        if not session.rows:
            layout.operator(identity.op("grid_open"), icon="FILE_REFRESH")
            if session.error:
                panel.draw_wrapped(layout, context, session.error)
            return
        session.refresh()
        draw_tabs(layout, p)
        layout.prop(p, "search", icon="VIEWZOOM", text="")
        if session.state.tab == "buildings":
            row = layout.row(align=True)
            row.prop(p, "large_log", text="Large from", slider=True)
            row.label(text=f"{large_value(p):.0f} m")


class NORFTECH_PT_grid_filters(bpy.types.Panel):
    bl_idname = identity.panel_id("grid_filters")
    bl_label = "Filters and sort"
    bl_space_type = "VIEW_3D"
    bl_region_type = "UI"
    bl_category = CATEGORY
    bl_parent_id = identity.panel_id("grid")
    bl_options = {"DEFAULT_CLOSED"}

    @classmethod
    def poll(cls, context):
        return bool(session.rows) and not session.loading

    def draw(self, context):
        session.refresh()
        draw_filters(self.layout, props(context))


class NORFTECH_PT_grid_list(bpy.types.Panel):
    bl_idname = identity.panel_id("grid_list")
    bl_label = "Models"
    bl_space_type = "VIEW_3D"
    bl_region_type = "UI"
    bl_category = CATEGORY
    bl_order = 1

    @classmethod
    def poll(cls, context):
        return bool(session.rows) and not session.loading

    def draw(self, context):
        layout = self.layout
        p = props(context)
        session.refresh()
        draw_breadcrumb(layout)
        draw_grid(layout, p, session.shown_rows())
        draw_siblings(layout, p)
        if session.helper is not None:
            layout.operator(identity.op("grid_stop_helper"), icon="CANCEL")
        if session.helper_note:
            panel.draw_wrapped(layout, context, session.helper_note)
        elif session.helper is not None and session.helper.last_error:
            panel.draw_wrapped(layout, context, session.helper.last_error)


def tick():
    """Collect the helper's replies and load the pictures, a few at a time."""
    try:
        was_loading = session.loading
        session.poll_loading()
        if was_loading and not session.loading:
            redraw()          # the list arrived (or failed): the panel shows it now
        helper = session.helper
        if helper is not None:
            arrived, cancelled = helper.take()
            session.sched.forget(cancelled)
            for tile in arrived:
                session.sched.done(tile)
                if not tile.get("error") and tile.get("png"):
                    session.load_picture(tile.get("hash", ""), tile.get("png", ""))
            if arrived or cancelled:
                redraw()
            elif session.sched.background and not helper.inflight:
                batch = session.sched.next_background()
                if batch:
                    try:
                        helper.render(batch)
                    except ghelper.HelperError:
                        session.sched.forget(batch)
        elif session.loading:
            redraw()
    except Exception as error:       # a timer must never die; the grid shows the note instead
        session.helper_note = f"Grid error: {type(error).__name__}"
    return TICK


CLASSES = (GridProps, NORFTECH_OT_grid_open, NORFTECH_OT_grid_tab, NORFTECH_OT_grid_folder, NORFTECH_OT_grid_scroll,
           NORFTECH_OT_grid_pin, NORFTECH_OT_grid_import, NORFTECH_OT_grid_facet, NORFTECH_OT_grid_make_tiles,
           NORFTECH_OT_grid_stop_helper, NORFTECH_PT_grid, NORFTECH_PT_grid_filters, NORFTECH_PT_grid_list)


def register():
    identity.set_wm_props("grid", GridProps)
    bpy.app.timers.register(tick, first_interval=TICK, persistent=False)


def unregister():
    if bpy.app.timers.is_registered(tick):
        bpy.app.timers.unregister(tick)
    session.stop_helper()
    if session.pcoll is not None:
        bpy.utils.previews.remove(session.pcoll)
    session.reset()
    identity.del_wm_props("grid")
