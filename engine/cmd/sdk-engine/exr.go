package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"

	"github.com/x448/float16"
)

type lutImage struct {
	width, height int
	half          bool
	data          []byte
}

func readLUT(data []byte) (lutImage, error) {
	if len(data) < 148 || string(data[:4]) != "DDS " || string(data[84:88]) != "DX10" ||
		binary.LittleEndian.Uint32(data[140:144]) != 1 {
		return lutImage{}, fmt.Errorf("expected a single DX10 DDS lookup table")
	}
	format := binary.LittleEndian.Uint32(data[128:132])
	pixelSize := uint64(4)
	switch format {
	case 10:
		pixelSize = 8
	case 28:
	default:
		return lutImage{}, fmt.Errorf("unsupported DDS LUT format %d", format)
	}
	width, height := uint64(binary.LittleEndian.Uint32(data[16:20])), uint64(binary.LittleEndian.Uint32(data[12:16]))
	if width == 0 || height == 0 || width > math.MaxInt32/16 || height > math.MaxInt32 ||
		height > uint64(len(data)-148)/pixelSize/width {
		return lutImage{}, fmt.Errorf("DDS LUT pixel data does not match dimensions")
	}
	return lutImage{int(width), int(height), format == 10, data[148:]}, nil
}

func (lut lutImage) encode(out io.Writer) error {
	var header bytes.Buffer
	appendLE := func(v uint32) { binary.Write(&header, binary.LittleEndian, v) }
	appendLE(20000630)
	appendLE(2)
	attribute := func(name, kind string, value []byte) {
		header.WriteString(name + "\x00" + kind + "\x00")
		appendLE(uint32(len(value)))
		header.Write(value)
	}
	var channels bytes.Buffer
	for _, channel := range "ABGR" {
		channels.WriteByte(byte(channel))
		channels.WriteByte(0)
		channels.Write([]byte{2, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0})
	}
	channels.WriteByte(0)
	attribute("channels", "chlist", channels.Bytes())
	attribute("compression", "compression", []byte{0})
	box := make([]byte, 16)
	binary.LittleEndian.PutUint32(box[8:], uint32(lut.width-1))
	binary.LittleEndian.PutUint32(box[12:], uint32(lut.height-1))
	attribute("dataWindow", "box2i", box)
	attribute("displayWindow", "box2i", box)
	attribute("lineOrder", "lineOrder", []byte{0})
	attribute("pixelAspectRatio", "float", []byte{0, 0, 128, 63})
	attribute("screenWindowCenter", "v2f", make([]byte, 8))
	attribute("screenWindowWidth", "float", []byte{0, 0, 128, 63})
	header.WriteByte(0)
	chunkSize := 8 + 16*lut.width
	offset := uint64(header.Len()) + uint64(lut.height)*8
	for y := 0; y < lut.height; y++ {
		binary.Write(&header, binary.LittleEndian, offset+uint64(y)*uint64(chunkSize))
	}
	if _, err := header.WriteTo(out); err != nil {
		return err
	}
	chunk := make([]byte, chunkSize)
	binary.LittleEndian.PutUint32(chunk[4:], uint32(chunkSize-8))
	for y := 0; y < lut.height; y++ {
		binary.LittleEndian.PutUint32(chunk, uint32(y))
		for target, source := range []int{3, 2, 1, 0} {
			for x := 0; x < lut.width; x++ {
				i := 4*(y*lut.width+x) + source
				var value float32
				if lut.half {
					value = float16.Frombits(binary.LittleEndian.Uint16(lut.data[2*i:])).Float32()
				} else {
					value = float16.Fromfloat32(float32(lut.data[i]) / 255).Float32()
				}
				binary.LittleEndian.PutUint32(chunk[8+4*(target*lut.width+x):], math.Float32bits(value))
			}
		}
		if _, err := out.Write(chunk); err != nil {
			return err
		}
	}
	return nil
}
