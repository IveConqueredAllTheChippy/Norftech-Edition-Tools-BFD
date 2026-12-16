"""Which tiles to ask the helper for, and what a tile face shows."""

from collections import deque
from dataclasses import dataclass, field

BATCH = 24
QUEUE_LIMIT = 2000
ERROR_WORDS = {
    "blank": "The picture came out blank.",
    "black": "The picture came out black.",
    "frame-filling": "The model fills the whole frame.",
    "panic": "The tile helper failed on this model.",
    "timeout": "Drawing took too long.",
    "no-gl43": "This computer's graphics driver cannot draw tiles (OpenGL 4.3 is needed).",
    "no-build": "The game folder could not be read.",
    "no-cache": "The tile folder could not be written.",
}
PARTIAL_BADGE = "Picture differs from the import"
FLAG_BADGES = {"import_all_hidden": "Importing gives nothing visible", "import_fault": "Importing this model is known to fail"}


@dataclass
class Info:
    """What is known of one tile: none, pending, drawn or error."""
    state: str = "none"
    png: str = ""
    error: str = ""
    slow: bool = False
    asked: bool = False  # the user clicked a slow placeholder
    partial: bool = False  # the picture is not exactly the meshes the import shows


def drawable(row):
    """A tile can be asked for only where the probe found a view; kits wait for the assembled tiles."""
    return row.kind == "unit" and row.tab != "no_view" and not row.no_view and not (row.flags & {"no_body", "not_readable"})


def import_selection(row):
    """What a tile click imports: the unit, and for an armour piece its look archive alone (spec 17). The engine
    takes another colour ramp with an archive than without, and each archive gives its own look; the tile is drawn
    from the same archive, so the picture and the import agree."""
    if row.tab == "armour" and row.look_archive:
        return row.hash, (row.look_archive,)
    return row.hash, ()


def error_text(word):
    """Fixed words only: a word the helper sends that we do not know is shown as a generic failure."""
    if word.startswith("no-view:"):
        return "No picture can be drawn: " + word[len("no-view:"):][:120]
    return ERROR_WORDS.get(word, "The tile could not be drawn.")


@dataclass
class Plan:
    render: list = field(default_factory=list)
    cancel: list = field(default_factory=list)


class Scheduler:
    """In-view tiles first, then the next screen in the scroll direction; what scrolled away is cancelled."""

    def __init__(self):
        self.info = {}
        self.pending = []
        self.background = deque()

    def get(self, h):
        return self.info.setdefault(h, Info())

    def plan(self, rows, first, last, direction=1):
        """`rows` is the listed order; rows[first:last] are in view."""
        n = max(1, last - first)
        view = rows[first:last]
        ahead = rows[last:last + n] if direction >= 0 else rows[max(0, first - n):first]
        if direction < 0:
            ahead = list(reversed(ahead))
        wanted, near = [], set()
        for row in list(view) + list(ahead):
            near.add(row.hash)
            info = self.get(row.hash)
            if not drawable(row) or info.state in ("pending", "drawn", "error"):
                continue
            if info.slow and not info.asked:
                continue
            wanted.append(row.hash)
        cancel = [h for h in self.pending if h not in near and self.get(h).state == "pending"
                  and not self.info[h].asked]
        room = max(0, QUEUE_LIMIT - len(self.pending))
        fresh = [h for h in wanted if h not in self.pending][:min(room, BATCH * 4)]
        for h in fresh:
            self.info[h].state = "pending"
        self.pending = list(self.pending) + fresh
        return Plan(render=fresh, cancel=cancel)

    def forget(self, units):
        """These requests were cancelled: nothing is pending for them any more."""
        for h in units:
            info = self.get(h)
            if info.state == "pending":
                info.state = "none"
            if h in self.pending:
                self.pending.remove(h)

    def click_slow(self, h):
        info = self.get(h)
        info.asked = True
        if info.state in ("none",):
            info.state = "pending"
            self.pending.append(h)
            return [h]
        return []

    def make_tiles(self, rows):
        """Queue a selection behind what is in view; returns how many were new."""
        have = set(self.background)
        added = 0
        for row in rows:
            info = self.get(row.hash)
            if drawable(row) and info.state == "none" and row.hash not in have:
                self.background.append(row.hash)
                have.add(row.hash)
                added += 1
        over = max(0, len(self.background) - QUEUE_LIMIT)
        for _ in range(over):
            self.background.pop()
        return added - over

    def next_background(self, count=BATCH):
        out = []
        while self.background and len(out) < count:
            h = self.background.popleft()
            if self.get(h).state == "none":
                self.info[h].state = "pending"
                self.pending.append(h)
                out.append(h)
        return out

    def done(self, tile):
        """Apply one reply of the helper: {hash, png, error, slow}."""
        h = tile.get("hash", "")
        info = self.get(h)
        if h in self.pending:
            self.pending.remove(h)
        info.slow = bool(tile.get("slow")) or info.slow
        error = tile.get("error", "")
        if tile.get("slow") and not tile.get("png") and not error:
            info.state = "none"      # slow: the helper did not draw it; it waits for a click
            info.slow = True
            return
        if error:
            info.state, info.error, info.png = "error", error, ""
            if error == "timeout":
                info.slow = True
        else:
            info.state, info.png, info.error = "drawn", tile.get("png", ""), ""
            info.partial = bool(tile.get("partial"))


@dataclass
class Face:
    kind: str            # picture, placeholder
    title: str
    lines: list
    png: str = ""
    badge: str = ""
    red: bool = False
    archive_count: int = 0


def face(row, info):
    result = _face(row, info)
    if row.tab == "armour" and len(row.archives) > 1:
        result.archive_count = len(row.archives)
    return result


def _face(row, info):
    """What the tile shows (spec 4, item 5): never a promise the click does not keep."""
    size = f"{row.size:.1f}" if row.size else "?"
    lines = [f"{size} · {row.triangles:,} triangles"]
    badge = next((FLAG_BADGES[f] for f in sorted(row.flags) if f in FLAG_BADGES), "")
    cannot_import = row.tab == "no_view" or bool(row.flags & {"not_readable"})
    if row.kind == "kit":
        return Face("placeholder", row.label, lines + ["Assembled tiles come in a later release."])
    if info.state == "drawn":
        return Face("picture", row.label, lines, info.png, badge or (PARTIAL_BADGE if info.partial else ""))
    if info.state == "error":
        return Face("placeholder", row.label, [error_text(info.error)], badge=badge, red=cannot_import)
    if row.tab == "no_view" or row.no_view:
        return Face("placeholder", row.label, [row.no_view or row.reason or "No picture can be drawn."], badge=badge, red=cannot_import)
    if info.slow and not info.asked:
        return Face("placeholder", row.label, lines + ["Large: drawn when you click."], badge=badge)
    return Face("placeholder", row.label, lines + ["Drawing…" if info.state == "pending" else ""], badge=badge)
