"""Read and search the format 2 index without Blender or the import engine."""

from collections import Counter, defaultdict
from dataclasses import dataclass, replace
import re


HASH = re.compile(r"(?:0x)?([0-9a-f]{16})")
ZERO = "0" * 16
STAND_IN = re.compile(r"[0-9a-f]{1,8}")
KIT_ORDER = ("Armor", "Helmet", "Cape")
KIT_LABELS = {"Armor": "Armour", "Helmet": "Helmet", "Cape": "Cape"}
NAMED, HASH_ONLY, NUMBER_ONLY = "Named", "Hash only", "Number only"
PATCHED, STOCK = "Changed by a patch", "Stock"
FEATURES = {"models": ("type", "name", "patched"), "all": ("type", "name", "patched"),
            "armour": ("kit", "name")}
FEATURE_LABELS = {"type": "Type", "name": "Name", "patched": "Patched", "kit": "Kit kind"}
GROUPS = {"models": ("none", "type", "name"), "all": ("none", "type", "name"),
          "armour": ("none", "kit")}
SORTS = ("name", "hash", "type")


@dataclass(frozen=True)
class Row:
    hash: str
    kind: str
    path: str
    label: str
    archives: tuple
    kit: dict | None = None

    @property
    def kit_kind(self):
        kind = self.kit.get("type", "Unknown")
        return KIT_LABELS.get(kind, kind)

    def units(self, body, *, cape=True):
        if self.kit is None:
            return self.hash if self.kind == "unit" else ""
        return ",".join(dict.fromkeys(
            piece["unit"] for piece in self.kit["pieces"] if piece["unit"] != ZERO and
            (body == "all" or piece["body"] in (body, "any")) and
            (cape or piece.get("slot") != "cape")
        ))


@dataclass(frozen=True)
class Entry:
    """One line of the list: a row, or the header of a group (row is None)."""
    row: Row | None
    group: str = ""
    count: int = 0
    folded: bool = False


@dataclass(frozen=True)
class Browse:
    entries: list
    shown: int
    total: int


class Index:
    def __init__(self, doc):
        if doc["format"] != 2:
            raise ValueError("Unsupported index format")
        self._values = {}
        self.fingerprint = doc["fingerprint"]
        self.type_hashes = dict(zip(doc["types"], doc["type_hashes"]))
        self.dropped = doc["dropped"]["armour_kits"]
        self.failed_tables = doc["failed_tables"]
        self.embedded = False
        files = []
        for hash_, type_id, _, archive_ids in doc["files"]:
            kind = doc["types"][type_id]
            path = doc["names"].get(hash_, "")
            label = path.rsplit("/", 1)[-1] if path else hash_
            archives = tuple(doc["archives"][item] for item in archive_ids)
            files.append(Row(hash_, kind, path, label, archives))
        shared_labels = Counter(row.label.casefold() for row in files if row.kind == "unit" and row.path)
        for i, row in enumerate(files):
            if row.kind != "unit" or not row.path or shared_labels[row.label.casefold()] < 2:
                continue
            folders = row.path.split("/")[:-1]
            parent = next((part for part in reversed(folders) if part.casefold() != row.label.casefold()), "")
            if parent:
                files[i] = replace(row, label=f"{row.label} ({parent})")

        kits = []
        for group in doc["groups"]:
            if group["kind"] == "armour_set":
                kits.extend(group["kits"])
                self.embedded |= group["source"] == "embedded"
        self.embedded |= self.dropped > 0
        counts = Counter((kit.get("type", "Unknown"), kit["name"]) for kit in kits)
        armour = []
        order = {kind: i for i, kind in enumerate(KIT_ORDER)}
        for kit in sorted(kits, key=lambda kit: order.get(kit.get("type"), len(order))):
            name = kit["name"]
            kind = kit.get("type", "Unknown")
            label = f"{KIT_LABELS.get(kind, kind)} · {name}"
            if counts[kind, name] > 1:
                label += f" ({kit['id']})"
            units = Row(kit["archive"], "armour", "", label, (kit["archive"],), kit)
            armour.append(units)
        self.kits = {row.kit["id"]: row for row in armour if "id" in row.kit}
        self.rows = {"all": files, "models": [row for row in files if row.kind == "unit"],
                     "armour": armour}

    def helmet_for(self, row):
        return self.kits.get(row.kit.get("helmet")) if row.kit is not None else None

    def import_selection(self, row, body, helmet, cape):
        if row.kit is None:
            return row.units(body), ()
        kind = row.kit.get("type", "Armor")
        if kind == "Cape":
            return "", ()
        units = row.units(body if kind == "Armor" else "all", cape=cape)
        if not units:
            return "", ()
        archives = row.archives
        match = self.helmet_for(row) if helmet and kind == "Armor" else None
        if match and (parts := match.units("all", cape=cape)):
            units = ",".join(dict.fromkeys(f"{units},{parts}".split(",")))
            archives = tuple(dict.fromkeys((*archives, *match.archives)))
        return units, archives

    def query(self, query, kind):
        """Every row of the view that matches the search text, in index order."""
        terms = [(word, HASH.fullmatch(word)) for word in query.casefold().split()]
        return [row for row in self.rows[kind] if matches(row, terms)]

    def named(self, row):
        if row.kit is not None:
            # The engine writes a kit's id as lower-case hex when the game's strings have no name
            # for it (datalibrary/armor_sets.go, getNameIfContained). That counts as no name.
            name = str(row.kit["name"]).strip()
            return bool(name) and not name.isdigit() and not STAND_IN.fullmatch(name)
        return bool(row.path)

    def feature_value(self, row, feature, changes):
        if feature == "type":
            return row.kind
        if feature == "name":
            if self.named(row):
                return NAMED
            return NUMBER_ONLY if row.kit is not None else HASH_ONLY
        if feature == "patched":
            return PATCHED if (row.hash, self.type_hashes.get(row.kind, row.kind)) in changes else STOCK
        return row.kit_kind

    def feature_values(self, kind, feature, changes):
        """The values a filter can offer for a view, with their row counts, in display order."""
        key = (kind, feature)
        cached = self._values.get(key)
        if cached is not None and cached[0] is changes:
            return cached[1]
        counts = Counter(self.feature_value(row, feature, changes) for row in self.rows[kind])
        order = {"name": (NAMED, HASH_ONLY, NUMBER_ONLY), "patched": (PATCHED, STOCK),
                 "kit": tuple(KIT_LABELS[kind] for kind in KIT_ORDER)}.get(feature)
        if order is None:
            values = sorted(counts, key=str.casefold)
        else:
            values = sorted(counts, key=lambda value: (order.index(value) if value in order else len(order), value))
        result = [(value, counts[value]) for value in values]
        self._values[key] = changes, result
        return result

    def sort_key(self, row, sort):
        named = self.named(row)
        if row.kit is not None:
            order = KIT_ORDER.index(row.kit.get("type")) if row.kit.get("type") in KIT_ORDER else len(KIT_ORDER)
            by_name = (not named, str(row.kit["name"]).casefold(), order, row.kit.get("id", 0))
            by_hash = (row.hash, row.kit.get("id", 0))
            by_type = (order, *by_name)
        else:
            by_name = (not named, row.label.casefold() if named else "", row.hash, row.kind)
            by_hash = (row.hash, row.kind)
            by_type = (row.kind, *by_name)
        return {"name": by_name, "hash": by_hash, "type": by_type}[sort]

    def browse(self, kind, query="", filters=None, group="none", sort="name", reverse=False,
               changes=None, folded=()):
        """Search, filter, sort and group a view without a row limit.

        filters maps a feature to the set of ticked values. Inside one feature a row
        passes with any ticked value; it must pass every feature that has a tick.
        """
        changes = {} if changes is None else changes
        active = {feature: set(values) for feature, values in (filters or {}).items() if values}
        unknown = (active.keys() | ({group} - {"none"})) - set(FEATURES[kind])
        if unknown:
            raise ValueError("Unknown filter or group: " + ", ".join(sorted(unknown)))
        if sort not in SORTS:
            raise ValueError("Unknown sort")
        rows = self.query(query, kind)
        for feature, values in active.items():
            rows = [row for row in rows if self.feature_value(row, feature, changes) in values]
        shown = len(rows)
        rows.sort(key=lambda row: self.sort_key(row, sort), reverse=reverse)
        if group == "none":
            return Browse([Entry(row) for row in rows], shown, len(self.rows[kind]))
        buckets = defaultdict(list)
        for row in rows:
            buckets[self.feature_value(row, group, changes)].append(row)
        entries = []
        for value, _ in self.feature_values(kind, group, changes):
            if value not in buckets:
                continue
            is_folded = value in folded
            entries.append(Entry(None, value, len(buckets[value]), is_folded))
            if not is_folded:
                entries.extend(Entry(row, value) for row in buckets[value])
        return Browse(entries, shown, len(self.rows[kind]))


def matches(row, terms):
    if row.kit is None:
        text = f"{row.path}\n{row.label}\n{row.kind}".casefold()
    else:
        text = f"{row.kit['name']}\n{row.kit_kind}".casefold()
    for word, hash_match in terms:
        if hash_match:
            value = hash_match[1]
            if value != row.hash and value not in row.archives:
                return False
        elif word not in text and not (row.kit is not None and str(row.kit.get("id", "")).startswith(word)):
            return False
    return True


def mod_changes(mods):
    changed = defaultdict(list)
    for patch in mods:
        for file in patch["files"]:
            key = file["name"], file["type"]
            changed[key].append(patch["patch"])
    return changed
