# HD2SDK bone format reference: ed4a05e7e39a.
# Upstream has no licence file. See FORK.md.
# Preserve LOD data and tail, bound names, return the name mapping,
# and serialize to a new buffer.

from dataclasses import dataclass

from .errors import FormatError
from .stream import Stream


@dataclass(frozen=True)
class Model:
    _lod_scalars: bytes
    hashes: tuple[int, ...]
    lod_levels: tuple[int, ...]
    names: tuple[str, ...]
    tail: bytes

    @property
    def lod_scalars(self):
        stream = Stream(self._lod_scalars)
        return tuple(stream.float32() for _ in self.lod_levels)

    @property
    def name_map(self):
        return dict(zip(self.hashes, self.names))

    def to_bytes(self):
        stream = Stream()
        stream.uint32(len(self.names))
        stream.uint32(len(self.lod_levels))
        stream.write(self._lod_scalars)
        for bone_hash in self.hashes:
            stream.uint32(bone_hash)
        for lod in self.lod_levels:
            stream.uint32(lod)
        for name in self.names:
            stream.write(name.encode("utf-8") + b"\0")
        stream.write(self.tail)
        return stream.to_bytes()


def parse(data: bytes) -> Model:
    data = bytes(data)
    stream = Stream(data)
    name_count, lod_count = stream.uint32(), stream.uint32()
    stream.count(lod_count * 8 + name_count * 5, 1)
    lod_scalars = stream.read(lod_count * 4)
    hashes = tuple(stream.uint32() for _ in range(name_count))
    lod_levels = tuple(stream.uint32() for _ in range(lod_count))
    names = []
    start = stream.tell()
    for _ in range(name_count):
        end = data.find(b"\0", start)
        if end == -1:
            raise FormatError(start, "missing bone-name terminator")
        try:
            names.append(data[start:end].decode("utf-8"))
        except UnicodeDecodeError as error:
            raise FormatError(start + error.start, "invalid UTF-8 in bone name") from error
        start = end + 1
    return Model(lod_scalars, hashes, lod_levels, tuple(names), data[start:])
