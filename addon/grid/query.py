"""Search text: words, `-word` exclusion and tokens. Each token equals a facet tick."""

from dataclasses import dataclass, field
import re

_SUFFIXES = ("ations", "ation", "ers", "er", "ing", "ies", "ied", "es", "s", "y", "ed")
_NUMBER = re.compile(r"(<=|>=|<|>|=)?\s*(\d+(?:\.\d+)?)$")
TOKENS = ("tab", "group", "folder", "archive", "size", "tris", "new", "unnamed")


def stem(word):
    word = word.lower()
    for suffix in _SUFFIXES:
        if word.endswith(suffix) and len(word) - len(suffix) >= 4:
            return word[: -len(suffix)]
    return word


def words(text):
    return [w for w in re.split(r"[^0-9a-zA-Z]+", text) if w]


def stems(text):
    return {stem(w) for w in words(text)}


@dataclass(frozen=True)
class Compare:
    op: str
    value: float

    def holds(self, number):
        return {"<": number < self.value, "<=": number <= self.value, ">": number > self.value,
                ">=": number >= self.value, "=": number == self.value}[self.op]


@dataclass
class Query:
    words: list = field(default_factory=list)       # must all match
    excluded: list = field(default_factory=list)    # none may match
    tab: str = ""
    group: str = ""
    folder: str = ""
    archive: str = ""
    size: Compare | None = None
    tris: Compare | None = None
    new: bool = False
    unnamed: bool = False
    bad_tokens: list = field(default_factory=list)  # shown to the user; never silently dropped


def _compare(text):
    match = _NUMBER.match(text.strip())
    if not match:
        return None
    return Compare(match.group(1) or "=", float(match.group(2)))


def parse(text):
    """Split the search box. A token with a value the parser can't read is kept in bad_tokens."""
    query = Query()
    for part in text.split():
        if part.startswith("-") and len(part) > 1:
            query.excluded.append(part[1:])
        elif ":" in part and part.split(":", 1)[0].lower() in TOKENS:
            key, value = part.split(":", 1)
            key = key.lower()
            if key in ("size", "tris"):
                compare = _compare(value)
                if compare is None:
                    query.bad_tokens.append(part)
                else:
                    setattr(query, key, compare)
            elif key in ("new", "unnamed"):
                setattr(query, key, True)
            else:
                setattr(query, key, value.lower())
        else:
            query.words.append(part)
    return query
