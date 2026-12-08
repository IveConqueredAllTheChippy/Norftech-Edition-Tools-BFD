package datalib

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

func TypeSizeFromTypelib(data []byte, hash DLHash) (int, bool) {
	if data == nil {
		data = typelib
	}
	const headerSize = 36
	const descSize = 36
	if len(data) < headerSize || string(data[:4]) != "LTLD" {
		return 0, false
	}
	types := int64(binary.LittleEndian.Uint32(data[8:]))
	enums := int64(binary.LittleEndian.Uint32(data[12:]))
	descs := headerSize + 4*(types+enums)
	if descs+descSize*types > int64(len(data)) {
		return 0, false
	}
	for i := int64(0); i < types; i++ {
		if DLHash(binary.LittleEndian.Uint32(data[headerSize+4*i:])) == hash {
			return int(binary.LittleEndian.Uint32(data[descs+descSize*i+12:])), true
		}
	}
	return 0, false
}

func tableArrayReader(r *bytes.Reader, base int64, arr DLArray, stride int) (*io.SectionReader, error) {
	if arr.Offset < 0 || arr.Count == 0 {
		return io.NewSectionReader(r, 0, 0), nil
	}
	if base < 0 || base > r.Size() || arr.Offset > r.Size()-base {
		return nil, fmt.Errorf("array offset outside customization table")
	}
	start := base + arr.Offset
	if arr.Count > uint64(r.Size()-start)/uint64(stride) {
		return nil, fmt.Errorf("array does not fit in customization table")
	}
	return io.NewSectionReader(r, start, int64(arr.Count)*int64(stride)), nil
}

func readTableArray[T any](r *bytes.Reader, base int64, arr DLArray) ([]T, error) {
	var item T
	size := binary.Size(item)
	data, err := tableArrayReader(r, base, arr, size)
	if err != nil {
		return nil, err
	}
	items := make([]T, data.Size()/int64(size))
	return items, binary.Read(data, binary.LittleEndian, items)
}
