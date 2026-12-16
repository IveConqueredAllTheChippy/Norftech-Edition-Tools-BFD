"""Tabs, filters, facets, sorts and search over the catalogue rows."""

from collections import Counter
from dataclasses import dataclass, field
import math
import re

from . import query as q

TABS = ("units", "levels", "buildings", "armour", "capes", "vehicles", "no_view")
LABELS = {"units": "Units", "levels": "Levels", "buildings": "Buildings & large", "armour": "Armour",
          "capes": "Capes", "vehicles": "Vehicles", "no_view": "No view", "all": "All",
          "new": "New and changed", "pinned": "Pinned and recent"}
TAB_ORDER = TABS + ("all", "new", "pinned")
LARGE_MIN, LARGE_MAX, LARGE_DEFAULT = 5.0, 200.0, 20.0
FACETS = ("group", "faction", "biome", "size_band", "tris_band", "archive", "named", "lods", "origin", "footprint")
SIZE_BANDS = ((0.5, "under 0.5"), (2, "0.5 to 2"), (10, "2 to 10"), (50, "10 to 50"), (200, "50 to 200"))
TRIS_BANDS = ((1_000, "under 1k"), (10_000, "1k to 10k"), (50_000, "10k to 50k"), (200_000, "50k to 200k"))
_FOOTPRINT = re.compile(r"(?:^|_)(\d+)x(\d+)m(?:_|$)|(?:^|_)(\d+)m(?:_|$)")


def clamp_large(value):
    """The slider's range is 5 to 200 m; a stored value outside it, or not a number, is brought back."""
    try:
        value = float(value)
    except (TypeError, ValueError):
        return LARGE_DEFAULT
    if math.isnan(value):
        return LARGE_DEFAULT
    return min(LARGE_MAX, max(LARGE_MIN, value))


def effective_tab(row, large_from=LARGE_DEFAULT):
    """The catalogue stores each tab at 20 m. Rules 1 to 5 of his order do not depend on the slider;
    between Buildings & large and Units, the slider decides again from the header box (rev3 15.2)."""
    if row.kind == "kit":
        return ""
    if row.tab in ("units", "buildings"):
        # the catalogue prints the extent to 3 decimals, so compare to within half a millimetre
        if "/buildings/" in row.name.lower() or row.header_extent + 0.0005 >= large_from:
            return "buildings"
        return "units"
    return row.tab


def _band(value, bands, last):
    for limit, label in bands:
        if value < limit:
            return label
    return last


def facet_values(row):
    """Every facet value a row carries; a facet that does not apply is absent."""
    parts = [p for p in row.folder.split("/") if p]
    if parts and parts[0] == "content":
        parts = parts[1:]
    first = parts[0] if parts else ""
    out = {"group": row.group, "named": "named" if row.named else "unnamed",
           "size_band": _band(row.size, SIZE_BANDS, "200 and over"),
           "tris_band": _band(row.tris_total, TRIS_BANDS, "200k and over"),
           "lods": str(min(row.lods, 4)) if row.lods < 4 else "4 or more"}
    if first.startswith(("fac_", "env_")):
        out["faction"] = first.split("_", 1)[1]
    if first.startswith("planet_"):
        out["biome"] = first.split("_", 1)[1]
    if row.tab == "levels":
        leaf = row.label.lower()
        out["origin"] = leaf.split("_", 1)[0] if "_" in leaf else leaf
        match = _FOOTPRINT.search(leaf)
        if match:
            out["footprint"] = f"{match.group(1)}x{match.group(2)}m" if match.group(1) else f"{match.group(3)}x{match.group(3)}m"
    out = {k: v for k, v in out.items() if v}
    return out


@dataclass
class State:
    tab: str = "units"
    large_from: float = LARGE_DEFAULT
    search: str = ""
    named_only: bool = False
    hide_no_preview: bool = False
    armour: str = "any"                        # any, only, none
    facets: dict = field(default_factory=dict)  # facet -> set of ticked values
    sort: str = "name"
    sort2: str = "folder"
    descending: bool = False


def _passes_filters(row, state, selected):
    if state.named_only and not row.named:
        return False
    if state.hide_no_preview and selected != "no_view" and (row.tab == "no_view" or row.no_view):
        return False
    if state.armour == "only" and row.tab != "armour":
        return False
    if state.armour == "none" and row.tab == "armour":
        return False
    return True


def _facet_ok(row, facets):
    values = facet_values(row)
    for name, ticked in facets.items():
        if not ticked:
            continue
        if name == "archive":
            if not ticked & set(row.archives):
                return False
        elif values.get(name) not in ticked:
            return False
    return True


def merged_facets(state, query):
    """A token in the search box is the same as a facet tick: both go through the one facet table."""
    facets = {k: set(v) for k, v in state.facets.items()}
    if query.group:
        facets.setdefault("group", set()).add(query.group)
    if query.archive:
        facets.setdefault("archive", set()).add(query.archive)
    return facets


def _tier(row, wanted):
    """0: every word is in the name's last part, 1: in the path, 2: needs the hash. None: no match."""
    last, path = q.stems(row.label), q.stems(row.name)
    tier = 0
    for word in [part for w in wanted for part in (q.words(w) or [w])]:   # "mineral_sample" is two words
        s = q.stem(word)
        if s in last or any(l.startswith(s) for l in last):
            continue
        if s in path or any(p.startswith(s) for p in path):
            tier = max(tier, 1)
        elif len(word) >= 4 and re.fullmatch(r"[0-9a-fA-F]+", word) and word.lower() in row.hash:
            tier = max(tier, 2)
        else:
            return None
    return tier


def _excluded(row, bad):
    if not bad:
        return False
    here = q.stems(row.name) if row.name else set()
    return any(q.stem(part) in here for w in bad for part in q.words(w))


def _sort_key(row, key):
    if key == "name":
        return (row.label.casefold(), row.name.casefold(), row.hash)
    if key == "folder":
        return (row.folder.casefold(), row.label.casefold(), row.hash)
    if key == "triangles":
        return (row.triangles, row.hash)
    if key == "all_triangles":
        return (row.tris_total, row.hash)
    if key == "size":
        return (row.size, row.hash)
    if key == "size_mismatch":
        if row.size <= 0 or row.header_extent <= 0:
            return (0.0, row.hash)
        return (abs(math.log(row.header_extent / row.size)), row.hash)
    raise ValueError(key)


def ordered(rows, first, second, descending=False):
    rows = sorted(rows, key=lambda r: _sort_key(r, second))
    rows = sorted(rows, key=lambda r: _sort_key(r, first)[:-1] if first != second else (), reverse=descending)
    return rows


def select(rows, state, pinned=(), recent=()):
    """The rows the grid lists for `state`, with the tab's count of search matches."""
    query = q.parse(state.search)
    facets = merged_facets(state, query)
    tab = query.tab if query.tab in TAB_ORDER else state.tab
    large = clamp_large(state.large_from)
    pinned_set, recent_set = set(pinned), set(recent)
    out, tiers = [], {}
    for row in rows:
        etab = effective_tab(row, large)
        if tab == "pinned":
            if row.hash not in pinned_set and row.hash not in recent_set:
                continue
        elif tab == "new":
            if not row.changed:
                continue
        elif tab != "all" and etab != tab:
            continue
        if not _passes_filters(row, state, tab) or not _facet_ok(row, facets):
            continue
        if query.folder and query.folder not in row.folder.lower():
            continue
        if query.size and not query.size.holds(row.size):
            continue
        if query.tris and not query.tris.holds(row.tris_total):
            continue
        if query.new and not row.changed:
            continue
        if query.unnamed and row.named:
            continue
        if _excluded(row, query.excluded):
            continue
        if query.words:
            tier = _tier(row, query.words)
            if tier is None:
                continue
            tiers[row.hash] = tier
        out.append(row)
    out = ordered(out, state.sort, state.sort2, state.descending)
    if tab == "pinned":
        rank = {h: i for i, h in enumerate(pinned)}
        out.sort(key=lambda r: (0 if r.hash in rank else 1, rank.get(r.hash, 0)))
    if tiers:
        out.sort(key=lambda r: tiers[r.hash])
    return out


def tab_counts(rows, state, pinned=(), recent=()):
    """Each tab's count with the search and filters applied (so the counts answer the box)."""
    counts = {}
    for tab in TAB_ORDER:
        s = State(**{**state.__dict__, "tab": tab})
        s.search = " ".join(p for p in state.search.split() if not p.lower().startswith("tab:"))
        counts[tab] = len(select(rows, s, pinned, recent))
    return counts


def facet_counts(rows, state, facet, pinned=(), recent=()):
    """How many rows each value of `facet` would give if ticked, other ticks kept."""
    s = State(**{**state.__dict__, "facets": {k: v for k, v in state.facets.items() if k != facet}})
    seen = Counter()
    for row in select(rows, s, pinned, recent):
        if facet == "archive":
            for a in row.archives:
                seen[a] += 1
        else:
            value = facet_values(row).get(facet)
            if value:
                seen[value] += 1
    return seen
