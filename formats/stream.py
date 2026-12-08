"""Bounded little-endian streams for the carried asset formats."""

import struct

from .errors import FormatError


class Stream:
    def __init__(self, data: bytes | None = None, *, origin: int = 0):
        self._data = memoryview(data) if data is not None else bytearray()
        self._origin = origin
        self._position = 0

    def IsReading(self):
        return isinstance(self._data, memoryview)

    def tell(self):
        return self._position

    def seek(self, position):
        if not 0 <= position <= len(self._data):
            raise FormatError(self._origin + self._position, f"invalid seek to {position}")
        self._position = position

    def count(self, n, size):
        if n < 0 or size <= 0 or n > (len(self._data) - self._position) // size:
            raise FormatError(self._origin + self._position, f"{n} items of {size} bytes do not fit")

    def read(self, n=-1):
        if not self.IsReading():
            raise FormatError(self._origin + self._position, "stream is write-only")
        if n == -1:
            n = len(self._data) - self._position
        self.count(n, 1)
        start = self._position
        self._position += n
        return self._data[start:self._position].tobytes()

    def write(self, data):
        if self.IsReading():
            raise FormatError(self._origin + self._position, "stream is read-only")
        end = self._position + len(data)
        self._data[self._position:end] = data
        self._position = end

    def to_bytes(self):
        return bytes(self._data)

    def _scalar(self, fmt, value):
        if self.IsReading():
            size = struct.calcsize(fmt)
            self.count(1, size)
            result = struct.unpack_from(fmt, self._data, self._position)[0]
            self._position += size
            return result
        try:
            self.write(struct.pack(fmt, value))
        except (TypeError, OverflowError, struct.error) as error:
            raise FormatError(self._origin + self._position, "scalar out of range") from error
        return value

    def uint16(self, value=0):
        return self._scalar("<H", value)

    def uint32(self, value=0):
        return self._scalar("<I", value)

    def uint64(self, value=0):
        return self._scalar("<Q", value)

    def float32(self, value=0):
        return self._scalar("<f", value)

    def vec2(self, value=(0, 0)):
        return tuple(map(self.float32, value))

    def vec3(self, value=(0, 0, 0)):
        return tuple(map(self.float32, value))

    def vec4(self, value=(0, 0, 0, 0)):
        return tuple(map(self.float32, value))
