package material

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestLoadGPURejectsCountsBeyondInput(t *testing.T) {
	// Keep the inputs small so removing a guard yields EOF instead of exhausting memory.
	const impossible = 1024
	for _, field := range []string{"unknown array", "program list", "program data", "textures", "samplers"} {
		t.Run(field, func(t *testing.T) {
			var input bytes.Buffer
			write := func(value any) {
				t.Helper()
				if err := binary.Write(&input, binary.LittleEndian, value); err != nil {
					t.Fatal(err)
				}
			}
			align := func() { input.Write(make([]byte, (8-input.Len()%8)%8)) }

			header := rawMaterialGPU{ShaderProgramsOffset: uint32(binary.Size(rawMaterialGPU{}))}
			if field == "unknown array" {
				header.UnkArrayCount = impossible
			}
			write(header)
			list := rawShaderProgramList{NumPrograms: 1}
			if field == "program list" {
				list.NumPrograms = impossible
			}
			write(list)
			align()
			write(ProgramCountItem{Count: 1})

			write(ShaderStageMask(0))
			input.Write(make([]byte, 15))
			textures := uint32(1)
			if field == "textures" {
				textures = impossible
			}
			write(textures)
			input.Write(make([]byte, 12))
			write([6]StageMetadata{})
			input.Write(make([]byte, 8))

			unknown := uint32(1)
			if field == "program data" {
				// The header reader skips padding bytes up to the first nonzero byte.
				unknown = impossible + 1
			}
			write(unknown)
			write(uint32(0))
			align()
			write(UnknownAttributes{Value: -1})
			input.Write(make([]byte, 8))
			write(TextureAttributes{SamplerParamCount: impossible})

			_, err := LoadGPU(bytes.NewReader(input.Bytes()))
			if err == nil || !strings.Contains(err.Error(), "does not fit in the remaining") {
				t.Fatalf("want a count bound error, got %v", err)
			}
		})
	}
}

// LoadMain sizes its allocations from counts in the file; counts beyond the input are errors.
func TestLoadMainRejectsCountsBeyondInput(t *testing.T) {
	const impossible = ^uint32(0) // 4 billion entries would need tens of gigabytes
	for _, field := range []string{"textures", "settings"} {
		t.Run(field, func(t *testing.T) {
			var input bytes.Buffer
			header := Header{}
			if field == "textures" {
				header.NumTextures = impossible
			} else {
				header.NumSettings = impossible
			}
			if err := binary.Write(&input, binary.LittleEndian, header); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadMain(bytes.NewReader(input.Bytes())); err == nil {
				t.Fatal("accepted a count beyond the input")
			}
		})
	}
}

func TestLoadMainOtherSettingBeyondInputIsEmpty(t *testing.T) {
	var input bytes.Buffer
	header := Header{NumSettings: 1}
	binary.Write(&input, binary.LittleEndian, header)
	binary.Write(&input, binary.LittleEndian, SettingDefinition{Type: SettingTypeOther, Count: ^uint32(0), Stride: ^uint32(0), Offset: 0})
	m, err := LoadMain(bytes.NewReader(input.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range m.Settings {
		if len(v) != 0 {
			t.Fatalf("setting of %d values from a file that cannot hold them", len(v))
		}
	}
}
