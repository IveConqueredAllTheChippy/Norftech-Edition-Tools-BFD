"""Read the engine's catalogue (`catalogue-<build>.csv`) into rows."""

import csv
import json
from dataclasses import dataclass
import re

HASH = re.compile(r"[0-9a-f]{16}|kit-[0-9a-f]{8}")
MAX_ROWS = 200_000


@dataclass(frozen=True)
class Row:
    hash: str
    kind: str
    name: str
    size: float
    side2: float
    side3: float
    tris_total: int
    tris_visible: int
    detail: float
    meshes: int
    unknown_meshes: int
    lods: int
    folder: str
    tab: str
    flags: frozenset
    reason: str
    archives: tuple
    first_seen: str
    changed: str
    header_extent: float
    no_view: str
    shown_meshes: str
    tris_shown: int
    group: str
    import_meshes: tuple = ()   # the meshes the import shows (labels); the tile draws these
    look_archive: str = ""      # the archive whose look the tile and the import use for a piece found in several

    @property
    def label(self):
        return self.name.rsplit("/", 1)[-1] if self.name else self.hash

    @property
    def named(self):
        return bool(self.name)

    @property
    def triangles(self):
        """What the tile shows: his selection where the probe has one, else the import's count."""
        return self.tris_shown if self.tris_shown else self.tris_visible


def _num(text, cast, default=0):
    try:
        return cast(text) if text != "" else default
    except ValueError:
        return default


def read_rows(lines):
    """Parse the CSV text lines. A row with a bad hash is dropped: a hash becomes a path later."""
    rows = []
    for record in csv.DictReader(lines):
        if len(rows) >= MAX_ROWS:
            break
        h = record.get("hash", "")
        if not HASH.fullmatch(h):
            continue
        rows.append(Row(
            hash=h, kind=record.get("kind", "unit"), name=record.get("name", ""),
            size=_num(record.get("size", ""), float), side2=_num(record.get("side2", ""), float),
            side3=_num(record.get("side3", ""), float),
            tris_total=_num(record.get("tris_total", ""), int), tris_visible=_num(record.get("tris_visible", ""), int),
            detail=_num(record.get("detail", ""), float), meshes=_num(record.get("meshes", ""), int),
            unknown_meshes=_num(record.get("meshes_unknown_name", ""), int), lods=_num(record.get("lods", ""), int),
            folder=record.get("folder", ""), tab=record.get("tab", ""),
            flags=frozenset(f for f in record.get("flags", "").split(";") if f),
            reason=record.get("reason", ""),
            archives=tuple(sorted(a for a in record.get("archives", "").split(";") if a)),
            first_seen=record.get("first_seen", ""), changed=record.get("changed", ""),
            header_extent=_num(record.get("header_extent", ""), float), no_view=record.get("no_view", ""),
            shown_meshes=record.get("shown_meshes", ""), tris_shown=_num(record.get("tris_shown", ""), int),
            group=record.get("group", ""),
            import_meshes=tuple(m for m in record.get("import_meshes", "").split(";") if m),
            look_archive=record.get("look_archive", ""),
        ))
    return rows


def load(path):
    with open(path, newline="", encoding="utf-8") as f:
        return read_rows(f)


FORMAT = 8   # the catalogue format this add-on reads (the engine writes it in the json beside the csv)


def valid(csv_path, json_path):
    """A catalogue on disk is reused only if it is whole and in the format this add-on reads: the json beside
    it names the format and the number of rows, and the csv holds exactly that many."""
    try:
        meta = json.loads(open(json_path, encoding="utf-8").read())
        if meta.get("format") != FORMAT or not isinstance(meta.get("rows"), int):
            return False
        return len(load(csv_path)) == meta["rows"]
    except Exception:   # anything unreadable is a catalogue to rebuild, never a crash
        return False
