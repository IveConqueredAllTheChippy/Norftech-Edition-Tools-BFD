package datalib

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/xypwn/filediver/stingray"
)

// ParseMountComponentsFromData extracts the mount rows of a plaintext entity table.
// Nil inputs select the corresponding embedded table and library.
func ParseMountComponentsFromData(data, library []byte) (map[stingray.Hash]MountComponent, error) {
	return readComponentRows(data, library, "MountComponent", func(row []byte) (MountComponent, error) {
		var mount MountComponent
		if len(row) != binary.Size(mount) {
			return mount, fmt.Errorf("unsupported mount row size %d", len(row))
		}
		_, err := binary.Decode(row, binary.LittleEndian, &mount)
		return mount, err
	})
}

// ParseUnitPathsFromData reads the unit hash at the start of each unit component row.
func ParseUnitPathsFromData(data, library []byte) (map[stingray.Hash]stingray.Hash, error) {
	return readComponentRows(data, library, "UnitComponent", func(row []byte) (stingray.Hash, error) {
		if len(row) < 8 {
			return stingray.Hash{}, fmt.Errorf("unit row too short")
		}
		return stingray.Hash{Value: binary.LittleEndian.Uint64(row)}, nil
	})
}

func readComponentRows[T any](data, library []byte, rowName string, decode func([]byte) (T, error)) (map[stingray.Hash]T, error) {
	if data == nil {
		data = entities
	}
	if library == nil {
		library = typelib
	}
	typeID := Sum(rowName + "Data")
	members, err := componentArrayMembers(library, typeID, rowName)
	if err != nil {
		return nil, fmt.Errorf("%sData: %w", rowName, err)
	}

	signature := append([]byte("LDLD\x01\x00\x00\x00"), make([]byte, 4)...)
	binary.LittleEndian.PutUint32(signature[8:], uint32(typeID))
	offset := bytes.Index(data, signature)
	var header DLSubdataHeader
	if offset < 0 {
		return nil, fmt.Errorf("missing %sData instance", rowName)
	}
	headerSize, err := binary.Decode(data[offset:], binary.LittleEndian, &header)
	if err != nil || uint64(header.Size) > uint64(len(data)-offset-headerSize) {
		return nil, fmt.Errorf("truncated %sData instance", rowName)
	}
	payload := data[offset+headerSize : offset+headerSize+int(header.Size)]

	offsetFor := DLWidthDependentUInt32.Get32
	if header.Is64Bit != 0 {
		offsetFor = DLWidthDependentUInt32.Get64
	}
	var arrays [2][]byte
	var strides [2]int
	for i, member := range members {
		length := int(member.Type.BitfieldInfoOrArrayLen.GetArrayLen())
		start, size := uint64(offsetFor(member.Offset)), uint64(offsetFor(member.Size))
		if length == 0 || size == 0 || start+size > uint64(len(payload)) || size%uint64(length) != 0 {
			return nil, fmt.Errorf("%sData array outside instance", rowName)
		}
		arrays[i] = payload[start : start+size]
		strides[i] = int(size) / length
	}
	if strides[0] != binary.Size(ComponentIndexData{}) {
		return nil, fmt.Errorf("unexpected %sData index row size", rowName)
	}

	result := make(map[stingray.Hash]T)
	for start := 0; start < len(arrays[0]); start += strides[0] {
		row := arrays[0][start : start+strides[0]]
		var entry ComponentIndexData
		if _, err := binary.Decode(row, binary.LittleEndian, &entry); err != nil {
			return nil, err
		}
		if entry.Resource.Value == 0 {
			continue
		}
		if uint64(entry.Index) >= uint64(len(arrays[1])/strides[1]) {
			return nil, fmt.Errorf("%sData index outside row array", rowName)
		}
		start := int(entry.Index) * strides[1]
		value, err := decode(arrays[1][start : start+strides[1]])
		if err != nil {
			return nil, err
		}
		result[entry.Resource] = value
	}
	return result, nil
}

// Read only the binary descriptors needed for these arrays. The rest of the
// library (including strings, enums, and default values) is not needed here.
type componentArrayMember struct {
	Type      DLType
	TypeID    DLHash
	Size      DLWidthDependentUInt32
	Alignment DLWidthDependentUInt32
	Offset    DLWidthDependentUInt32
}

func componentArrayMembers(data []byte, id DLHash, rowName string) ([2]componentArrayMember, error) {
	var members [2]componentArrayMember
	var header DLTypeLibHeader
	size, err := binary.Decode(data, binary.LittleEndian, &header)
	if err != nil || string(header.ID[:]) != "LTLD" {
		return members, fmt.Errorf("invalid type library")
	}
	hashesStart := uint64(size)
	typesStart := hashesStart + 4*(uint64(header.TypeCount)+uint64(header.EnumCount))
	typeSize := uint64(binary.Size(rawDLTypeDesc{}))
	enumSize := uint64(binary.Size(rawDLEnumDesc{}))
	membersStart := typesStart + typeSize*uint64(header.TypeCount) + enumSize*uint64(header.EnumCount)
	if membersStart > uint64(len(data)) {
		return members, fmt.Errorf("truncated type library")
	}
	for i := range uint64(header.TypeCount) {
		if binary.LittleEndian.Uint32(data[hashesStart+4*i:]) != uint32(id) {
			continue
		}
		var desc rawDLTypeDesc
		if _, err := binary.Decode(data[typesStart+typeSize*i:], binary.LittleEndian, &desc); err != nil {
			return members, err
		}
		if desc.MemberCount != uint32(len(members)) || uint64(desc.MemberStart)+uint64(desc.MemberCount) > uint64(header.MemberCount) {
			return members, fmt.Errorf("invalid component member range")
		}
		// Both libraries report version 4. The release member is 52 bytes
		// with two fields before the type. The current one has three.
		layouts := [...]struct{ stride, typeOffset uint64 }{
			{uint64(binary.Size(rawDLMemberDesc{})), 12},
			{52, 8},
		}
		expected := [2]DLHash{Sum("ComponentIndexData"), Sum(rowName)}
		for _, layout := range layouts {
			if membersStart+layout.stride*uint64(header.MemberCount) > uint64(len(data)) {
				continue
			}
			valid := true
			for j := range members {
				start := membersStart + layout.stride*(uint64(desc.MemberStart)+uint64(j)) + layout.typeOffset
				_, err := binary.Decode(data[start:], binary.LittleEndian, &members[j])
				member := members[j]
				if err != nil || member.Type.Atom != INLINE_ARRAY || member.Type.Storage != STRUCT || member.TypeID != expected[j] {
					valid = false
					break
				}
			}
			if valid {
				return members, nil
			}
		}
		return members, fmt.Errorf("unrecognized component member layout")
	}
	return members, fmt.Errorf("component type missing from library")
}
