# HD2SDK state machine format reference: ed4a05e7e39a.
# Upstream has no licence file. See FORK.md.
# Preserve layout and absent masks, read layers without modifying them,
# and report bounded parsing failures as typed errors.

from dataclasses import dataclass
from math import isfinite
import struct

from .errors import FormatError
from .stream import Stream

HEADER = struct.Struct("<19I")
RAGDOLL_SIZE = 56
OFFSET_FIELDS = tuple(range(2, 19, 2))


@dataclass(frozen=True)
class Section:
    offset: int
    end: int


@dataclass
class Model:
    _data: bytes
    header: tuple[int, ...]
    sections: tuple[Section | None, ...]
    animation_ids: tuple[int, ...]
    _masks: tuple[tuple[int, int], ...]
    ragdolls: tuple[int, ...]
    _weights: dict
    _removed: set

    def weight_offset(self, mask, bone):
        if not 0 <= mask < len(self._masks):
            raise IndexError("Blend mask index is out of range")
        start, count = self._masks[mask]
        if not 0 <= bone < count:
            raise IndexError("Blend mask bone index is out of range")
        return start + bone * 4

    def set_blend_mask_weight(self, mask, bone, value):
        offset = self.weight_offset(mask, bone)
        try:
            packed = struct.pack("<f", value)
        except (OverflowError, TypeError, ValueError, struct.error) as error:
            raise FormatError(offset, "blend mask weight must be a finite float32") from error
        if not isfinite(struct.unpack("<f", packed)[0]):
            raise FormatError(offset, "blend mask weight must be a finite float32")
        self._weights[offset] = packed

    def remove_ragdoll(self, bone_index):
        for index, bone in enumerate(self.ragdolls):
            if bone == bone_index and index not in self._removed:
                self._removed.add(index)
                return

    def to_bytes(self):
        if not self._weights and not self._removed:
            return self._data
        output = bytearray(self._data)
        for offset, value in self._weights.items():
            output[offset:offset + 4] = value
        if self._removed:
            header = list(self.header)
            header[17] -= len(self._removed)
            start = header[18]
            # The parser requires ordered sections, with ragdolls last.
            HEADER.pack_into(output, 0, *header)
            records = b"".join(
                output[offset:offset + RAGDOLL_SIZE]
                for index, offset in enumerate(range(start, start + len(self.ragdolls) * RAGDOLL_SIZE, RAGDOLL_SIZE))
                if index not in self._removed
            )
            output[start:start + len(self.ragdolls) * RAGDOLL_SIZE] = records
        return bytes(output)


def _stream(data, section):
    return Stream(data[section.offset:section.end], origin=section.offset)


def _children(stream, section, count):
    stream.count(count, 4)
    first = stream.tell() + 4 * count
    offsets = [stream.uint32() for _ in range(count)]
    ends = offsets[1:] + [section.end - section.offset]
    for offset, end in zip(offsets, ends):
        if not first <= offset < end <= section.end - section.offset:
            raise FormatError(section.offset + offset, "overlapping or out-of-range section")
        yield Section(section.offset + offset, section.offset + end)


def _animation_ids(data, section, count):
    if section is None:
        return ()
    layers = _stream(data, section)
    if layers.uint32() != count:
        raise FormatError(section.offset, "layer counts differ")
    result = {}
    for layer in _children(layers, section, count):
        states = _stream(data, layer)
        states.seek(8)
        for state in _children(states, layer, states.uint32()):
            anim = _stream(data, state)
            anim.seek(12)
            num, offset = anim.uint32(), anim.uint32()
            anim.seek(112)
            if num and offset < anim.tell():
                raise FormatError(state.offset + 16, "animation IDs overlap state header")
            anim.seek(offset)
            anim.count(num, 8)
            for _ in range(num):
                result[anim.uint64()] = None
    return tuple(result)


def _masks(data, section, count):
    if section is None:
        return ()
    masks = _stream(data, section)
    if masks.uint32() != count:
        raise FormatError(section.offset, "blend mask counts differ")
    result = []
    for mask in _children(masks, section, count):
        stream = _stream(data, mask)
        n = stream.uint32()
        stream.count(n, 4)
        result.append((mask.offset + 4, n))
    return tuple(result)


def _validate_opaque(data, sections, header):
    layers, events, variables, masks, unknown0, unknown1, unknown2, unknown3, ragdolls = sections
    # HD2SDK load/save (ed4a05e7e39a, stingray/state_machine.py:29–32,
    # 128–131) preserves these as opaque data. The 4- and 8-byte strides
    # are inferred lower bounds from corpus section spans and header counts.
    for section, count, size in ((events, header[3], 4), (variables, header[5], 8),
                                 (unknown1, header[11], 1), (unknown2, header[13], 1)):
        if section is not None:
            _stream(data, section).count(count, size)
    if unknown0 is not None and header[9]:
        stream = _stream(data, unknown0)
        stream.count(stream.uint32(), 16)
    if unknown3 is not None and header[15]:
        stream = _stream(data, unknown3)
        for part in _children(stream, unknown3, stream.uint32()):
            entry = _stream(data, part)
            entry.uint64()
            runs = tuple((entry.uint16(), entry.uint16()) for _ in range(2))
            for count, offset in runs:
                if count:
                    if offset < 16:
                        raise FormatError(part.offset + offset, "unknown run overlaps its header")
                    entry.seek(offset)
                    entry.count(count, 4)


def parse(data: bytes) -> Model:
    data = bytes(data)
    if len(data) < HEADER.size:
        raise FormatError(0, "incomplete state machine header")
    header = HEADER.unpack_from(data)
    limit = len(data)
    sections = []
    for field in reversed(OFFSET_FIELDS):
        count, offset = header[field - 1:field + 1]
        if not offset:
            if count:
                raise FormatError(field * 4, "nonempty section has no offset")
            sections.append(None)
            continue
        if not HEADER.size <= offset <= limit:
            raise FormatError(field * 4, "section offset outside the ordered layout")
        sections.append(Section(offset, limit))
        limit = offset
    sections = tuple(reversed(sections))
    if not any(sections[3:]):
        raise FormatError(32, "no section marks the end of the pre-mask data")
    _validate_opaque(data, sections, header)
    animation_ids = _animation_ids(data, sections[0], header[1])
    masks = _masks(data, sections[3], header[7])
    ragdolls = ()
    if sections[-1] is not None:
        stream = _stream(data, sections[-1])
        stream.count(header[17], RAGDOLL_SIZE)
        bones = []
        for index in range(header[17]):
            bones.append(stream.uint32())
            stream.seek((index + 1) * RAGDOLL_SIZE)
        ragdolls = tuple(bones)
    return Model(data, header, sections, animation_ids, masks, ragdolls, {}, set())
