"""The compacted folder tree inside a tab (rev3 section 4) and the Unnamed folder (rev3 section 9)."""

from collections import Counter, defaultdict
from dataclasses import dataclass, field

FOLD_BELOW = 5
SPLIT_ABOVE = 200
NEAR_SHARE = 0.6
UNNAMED = "Unnamed"


@dataclass
class Node:
    label: str
    path: tuple
    rows: list = field(default_factory=list)       # shown directly in this folder
    children: list = field(default_factory=list)
    total: int = 0                                  # rows here and below
    note: str = ""                                  # "Probably near ..." for an Unnamed group

    def chain(self, path):
        """The nodes from this one (left out) down to the node at `path`, or None if there is none.

        A compacted folder ("fac_helldivers / armor") is one node whose path is the whole way down, so a
        step is a child whose path starts the target path, not a child named by one path part."""
        path = tuple(path)
        out, node = [], self
        while node.path != path:
            step = next((c for c in node.children if len(c.path) > len(node.path) and path[:len(c.path)] == c.path), None)
            if step is None:
                return None
            out.append(step)
            node = step
        return out

    def find(self, path):
        chain = self.chain(path)
        if chain is None:
            return None
        return chain[-1] if chain else self


def _parts(folder):
    parts = [p for p in folder.split("/") if p]
    if parts and parts[0] == "content":
        parts = parts[1:]
    return parts


def _insert(root, parts, row):
    node = root
    for p in parts:
        node = node.setdefault(p, {})
    node.setdefault("", []).append(row)


def _build(trie, label, path):
    node = Node(label, path)
    node.rows = list(trie.get("", []))
    for name in sorted(k for k in trie if k != ""):
        child = _build(trie[name], name, path + (name,))
        node.children.append(child)
    node.total = len(node.rows) + sum(c.total for c in node.children)
    return node


DEEP_FROM = 3       # folders deeper than this fold up more readily, to keep a model near its tab
DEEP_BELOW = 120


def _fold(node, depth=0):
    for child in node.children:
        _fold(child, depth + 1)
    kept = []
    for child in node.children:
        limit = FOLD_BELOW if depth + 1 < DEEP_FROM else DEEP_BELOW
        if child.total < limit and len(node.rows) + child.total <= SPLIT_ABOVE:
            node.rows.extend(_collect(child))
        else:
            kept.append(child)
    node.children = kept


def _collect(node):
    rows = list(node.rows)
    for c in node.children:
        rows.extend(_collect(c))
    return rows


def _join(node):
    """A folder with one sub-folder and no units of its own merges into it."""
    for i, child in enumerate(node.children):
        while len(child.children) == 1 and not child.rows:
            only = child.children[0]
            child = Node(child.label + " / " + only.label, only.path, only.rows, only.children, only.total)
        _join(child)
        node.children[i] = child


def _key(row, words):
    parts = row.label.lower().split("_")
    return "_".join(parts[:words]) if len(parts) > words else "other"


def _split_rows(rows):
    """Split by the first word of the name; a group still over the limit is re-keyed with one more
    word (cy, then cy_city), all in one level. If the names do not divide them, by size band."""
    keys = {id(r): _key(r, 1) for r in rows}
    for words in (2, 3):
        counts = defaultdict(int)
        for r in rows:
            counts[keys[id(r)]] += 1
        for r in rows:
            if counts[keys[id(r)]] > SPLIT_ABOVE:
                keys[id(r)] = _key(r, words)
    groups = defaultdict(list)
    for r in rows:
        groups[keys[id(r)]].append(r)
    if len(groups) < 2 or max(len(g) for g in groups.values()) == len(rows):
        groups = defaultdict(list)
        for r in rows:
            groups["small" if r.size < 2 else "medium" if r.size < 20 else "large"].append(r)
    return groups


def _split_big(node):
    for child in node.children:
        _split_big(child)
    if len(node.rows) <= SPLIT_ABOVE:
        return
    groups = _split_rows(node.rows)
    node.rows = []
    for word in sorted(groups):
        node.children.append(Node(word, node.path + (word,), groups[word], [], len(groups[word])))


def _near(rows_by_archive, named_all):
    """For each archive: the folder most of its named units sit in, if it is at least 60 %."""
    near = {}
    folders = defaultdict(Counter)
    for row in named_all:
        if not row.named:
            continue
        for a in row.archives:
            folders[a][row.folder] += 1
    for archive in rows_by_archive:
        counts = folders.get(archive)
        if counts:
            folder, n = counts.most_common(1)[0]
            share = n / sum(counts.values())
            if share >= NEAR_SHARE:
                near[archive] = (folder, share)
    return near


def build(rows, all_rows=None):
    """The tree for the rows of one tab. `all_rows` (the whole catalogue) tells where an archive lives."""
    named = [r for r in rows if r.named]
    unnamed = [r for r in rows if not r.named]
    root = {}
    for row in named:
        _insert(root, _parts(row.folder), row)
    top = _build(root, "", ())
    _join(top)
    _fold(top)
    _join(top)
    _split_big(top)
    top.total = len(named)
    if unnamed:
        by_archive = defaultdict(list)
        for row in unnamed:
            by_archive[row.archives[0] if row.archives else "none"].append(row)
        near = _near(by_archive, all_rows if all_rows is not None else named)
        folder = Node(UNNAMED, (UNNAMED,), [], [], len(unnamed))
        for archive in by_archive:
            members = by_archive[archive]
            node = Node(archive, (UNNAMED, archive), members, [], len(members))
            if archive in near:
                path, share = near[archive]
                node.note = f"Probably near: {path} ({share:.0%})"
            folder.children.append(node)
        # a guess first, then the larger groups: the places most likely to help come first
        folder.children.sort(key=lambda n: (0 if n.note else 1, -n.total, n.label))
        top.children.append(folder)
        top.total += len(unnamed)
    return top


def depth_and_sizes(node):
    """For the report: nodes, deepest path, and the item counts of shown folders."""
    sizes, deepest, nodes = [], 0, 0
    stack = [(node, 0)]
    while stack:
        n, d = stack.pop()
        nodes += 1
        deepest = max(deepest, d)
        if n.rows:
            sizes.append(len(n.rows))
        stack.extend((c, d + 1) for c in n.children)
    return nodes, deepest, sorted(sizes)


def clicks_to(root, row):
    """Folders to open from the tab to reach a row (for aim 2: at most three clicks)."""
    stack = [(root, 0)]
    while stack:
        n, d = stack.pop()
        if any(r.hash == row.hash for r in n.rows):
            return d
        stack.extend((c, d + 1) for c in n.children)
    return None
