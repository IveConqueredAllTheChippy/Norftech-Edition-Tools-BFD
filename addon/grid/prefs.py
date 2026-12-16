"""Pinned and recent models, kept in the user's Blender preferences as one small JSON string."""

import json

from .catalogue import HASH

MAX_RECENT = 50
MAX_PINNED = 2000


class Prefs:
    def __init__(self, pinned=(), recent=()):
        self.pinned = list(pinned)
        self.recent = list(recent)

    @classmethod
    def from_json(cls, text):
        """Bad input gives empty lists: preferences are never worth a crash, and a hash becomes a path."""
        try:
            doc = json.loads(text) if text else {}
        except (TypeError, ValueError):
            return cls()
        if not isinstance(doc, dict):
            return cls()

        def clean(items, limit):
            out = []
            for h in items if isinstance(items, list) else []:
                if isinstance(h, str) and HASH.fullmatch(h) and h not in out:
                    out.append(h)
            return out[:limit]

        return cls(clean(doc.get("pinned"), MAX_PINNED), clean(doc.get("recent"), MAX_RECENT))

    def to_json(self):
        return json.dumps({"pinned": self.pinned, "recent": self.recent}, separators=(",", ":"))

    def toggle_pin(self, h):
        if h in self.pinned:
            self.pinned.remove(h)
        else:
            self.pinned.insert(0, h)
            del self.pinned[MAX_PINNED:]

    def imported(self, h):
        if h in self.recent:
            self.recent.remove(h)
        self.recent.insert(0, h)
        del self.recent[MAX_RECENT:]


def siblings(rows, row, limit=24):
    """After an import: the other models in the same folder, by name."""
    if not row.folder:
        return []
    near = [r for r in rows if r.folder == row.folder and r.hash != row.hash and r.kind == "unit"]
    near.sort(key=lambda r: (r.label.casefold(), r.hash))
    return near[:limit]
