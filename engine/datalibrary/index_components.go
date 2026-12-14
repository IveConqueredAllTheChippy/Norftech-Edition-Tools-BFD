package datalib

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/xypwn/filediver/datalibrary/enum"
	"github.com/xypwn/filediver/stingray"
)

// ParseMountComponentsFromData extracts the mount rows of a plaintext entity table.
// Nil inputs select the corresponding embedded table and library.
//
// Rows are read by the member offsets the type library gives for MountComponent
// and MountInfo, so tables whose rows carry extra trailing members (8.0.0 has
// one, making the row 128 bytes instead of 120) read the same as older ones.
// The approach of reading entity rows through the build's type library follows
// the Norftech-Edition fork (BSD-3, see FORK.md).
func ParseMountComponentsFromData(data, library []byte) (map[stingray.Hash]MountComponent, error) {
	if library == nil {
		library = typelib
	}
	layout, err := readMountLayout(library)
	if err != nil {
		return nil, err
	}
	return readComponentRows(data, library, "MountComponent", true, layout.decode)
}

type mountLayout struct {
	arrayOffset, arrayStride, arrayLen int
	path, attach, side, name           int
	end                                int // end of the last MountInfo field
}

func readMountLayout(library []byte) (mountLayout, error) {
	var l mountLayout
	row, err := typeMembers(library, Sum("MountComponent"), func(m []componentArrayMember) bool {
		return len(m) >= 1 && m[0].Type.Atom == INLINE_ARRAY && m[0].Type.Storage == STRUCT && m[0].TypeID == Sum("MountInfo") &&
			m[0].Type.BitfieldInfoOrArrayLen.GetArrayLen() > 0
	})
	if err != nil {
		return l, fmt.Errorf("MountComponent: %w", err)
	}
	info, err := typeMembers(library, Sum("MountInfo"), func(m []componentArrayMember) bool {
		return len(m) >= 4 && m[0].Type.Storage == UINT64 && m[1].Type.Storage == UINT32 &&
			m[2].Type.Storage == ENUM_INT32 && m[3].Type.Storage == UINT32
	})
	if err != nil {
		return l, fmt.Errorf("MountInfo: %w", err)
	}
	l.arrayLen = int(row[0].Type.BitfieldInfoOrArrayLen.GetArrayLen())
	l.arrayOffset = int(DLWidthDependentUInt32.Get64(row[0].Offset))
	size := int(DLWidthDependentUInt32.Get64(row[0].Size))
	if l.arrayStride, err = elementStride(size, l.arrayLen); err != nil {
		return l, err
	}
	l.path, l.attach = int(DLWidthDependentUInt32.Get64(info[0].Offset)), int(DLWidthDependentUInt32.Get64(info[1].Offset))
	l.side, l.name = int(DLWidthDependentUInt32.Get64(info[2].Offset)), int(DLWidthDependentUInt32.Get64(info[3].Offset))
	l.end = max(l.path+8, l.attach+4, l.side+4, l.name+4)
	if l.end > l.arrayStride {
		return l, fmt.Errorf("MountInfo fields exceed its %d-byte element", l.arrayStride)
	}
	return l, nil
}

func elementStride(size, count int) (int, error) {
	if count <= 0 || size%count != 0 {
		return 0, fmt.Errorf("MountComponent infos size %d not a multiple of %d", size, count)
	}
	return size / count, nil
}

func (l mountLayout) decode(row []byte) (MountComponent, error) {
	var mount MountComponent
	if l.arrayLen != len(mount.Infos) {
		return mount, fmt.Errorf("unsupported mount array length %d", l.arrayLen)
	}
	if l.arrayOffset < 0 || l.arrayOffset+l.arrayStride*l.arrayLen > len(row) {
		return mount, fmt.Errorf("unsupported mount row size %d", len(row))
	}
	for i := range mount.Infos {
		info := row[l.arrayOffset+i*l.arrayStride:]
		mount.Infos[i] = MountInfo{
			Path:       stingray.Hash{Value: binary.LittleEndian.Uint64(info[l.path:])},
			AttachNode: stingray.ThinHash{Value: binary.LittleEndian.Uint32(info[l.attach:])},
			MountSide:  enum.MountSide(binary.LittleEndian.Uint32(info[l.side:])),
			Name:       stingray.ThinHash{Value: binary.LittleEndian.Uint32(info[l.name:])},
		}
	}
	return mount, nil
}

// ParseUnitPathsFromData reads the unit hash at the start of each unit component row.
func ParseUnitPathsFromData(data, library []byte) (map[stingray.Hash]stingray.Hash, error) {
	return readComponentRows(data, library, "UnitComponent", false, func(row []byte) (stingray.Hash, error) {
		if len(row) < 8 {
			return stingray.Hash{}, fmt.Errorf("unit row too short")
		}
		return stingray.Hash{Value: binary.LittleEndian.Uint64(row)}, nil
	})
}

func readComponentRows[T any](data, library []byte, rowName string, only64Bit bool, decode func([]byte) (T, error)) (map[stingray.Hash]T, error) {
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

	if only64Bit && header.Is64Bit == 0 {
		// The mount layout reads the library's 64-bit offsets.
		return nil, fmt.Errorf("%sData: 32-bit instances are not supported", rowName)
	}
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
	var result [2]componentArrayMember
	expected := [2]DLHash{Sum("ComponentIndexData"), Sum(rowName)}
	members, err := typeMembers(data, id, func(m []componentArrayMember) bool {
		if len(m) != len(expected) {
			return false
		}
		for j, member := range m {
			if member.Type.Atom != INLINE_ARRAY || member.Type.Storage != STRUCT || member.TypeID != expected[j] {
				return false
			}
		}
		return true
	})
	if err != nil {
		return result, err
	}
	copy(result[:], members)
	return result, nil
}

// typeMembers reads the member descriptors of one type from a type library.
// Two member layouts exist; the first one for which valid accepts the members wins.
func typeMembers(data []byte, id DLHash, valid func([]componentArrayMember) bool) ([]componentArrayMember, error) {
	var header DLTypeLibHeader
	size, err := binary.Decode(data, binary.LittleEndian, &header)
	if err != nil || string(header.ID[:]) != "LTLD" {
		return nil, fmt.Errorf("invalid type library")
	}
	hashesStart := uint64(size)
	typesStart := hashesStart + 4*(uint64(header.TypeCount)+uint64(header.EnumCount))
	typeSize := uint64(binary.Size(rawDLTypeDesc{}))
	enumSize := uint64(binary.Size(rawDLEnumDesc{}))
	membersStart := typesStart + typeSize*uint64(header.TypeCount) + enumSize*uint64(header.EnumCount)
	if membersStart > uint64(len(data)) {
		return nil, fmt.Errorf("truncated type library")
	}
	for i := range uint64(header.TypeCount) {
		if binary.LittleEndian.Uint32(data[hashesStart+4*i:]) != uint32(id) {
			continue
		}
		var desc rawDLTypeDesc
		if _, err := binary.Decode(data[typesStart+typeSize*i:], binary.LittleEndian, &desc); err != nil {
			return nil, err
		}
		if desc.MemberCount == 0 || uint64(desc.MemberStart)+uint64(desc.MemberCount) > uint64(header.MemberCount) {
			return nil, fmt.Errorf("invalid member range")
		}
		// Both libraries report version 4. The release member is 52 bytes
		// with two fields before the type. The current one has three.
		layouts := [...]struct{ stride, typeOffset uint64 }{
			{uint64(binary.Size(rawDLMemberDesc{})), 12},
			{52, 8},
		}
		for _, layout := range layouts {
			if membersStart+layout.stride*uint64(header.MemberCount) > uint64(len(data)) {
				continue
			}
			members := make([]componentArrayMember, desc.MemberCount)
			ok := true
			for j := range members {
				start := membersStart + layout.stride*(uint64(desc.MemberStart)+uint64(j)) + layout.typeOffset
				if _, err := binary.Decode(data[start:], binary.LittleEndian, &members[j]); err != nil {
					ok = false
					break
				}
			}
			if ok && valid(members) {
				return members, nil
			}
		}
		return nil, fmt.Errorf("unrecognized member layout")
	}
	return nil, fmt.Errorf("type missing from library")
}
