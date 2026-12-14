package material

import (
	"testing"

	"github.com/qmuntal/gltf"
)

// A unit whose first slot writes a texture without its DDS, then a LUT slot
// that asks for the same texture with its raw DDS.
func TestRawRequestDoesNotReuseATextureWithoutItsDDS(t *testing.T) {
	doc := &gltf.Document{
		Images:   []*gltf.Image{{Name: "0xabc"}},
		Textures: []*gltf.Texture{{Source: gltf.Index(0)}},
	}
	if j, ok := findReusableTexture(doc, "0xabc", false); !ok || j != 0 {
		t.Fatalf("plain request: %d, %v", j, ok)
	}
	if _, ok := findReusableTexture(doc, "0xabc", true); ok {
		t.Fatal("a raw request reused a texture that has no raw DDS")
	}
	// The LUT texture is then written next to it, with the extension.
	doc.Images = append(doc.Images, &gltf.Image{Name: "0xabc"})
	doc.Textures = append(doc.Textures, &gltf.Texture{Source: gltf.Index(1), Extensions: gltf.Extensions{"MSFT_texture_dds": map[string]uint32{"source": 2}}})
	if j, ok := findReusableTexture(doc, "0xabc", true); !ok || j != 1 {
		t.Fatalf("raw request after the LUT is written: %d, %v", j, ok)
	}
	// The earlier slot keeps its own texture.
	if j, ok := findReusableTexture(doc, "0xabc", false); !ok || j != 0 {
		t.Fatalf("plain request after: %d, %v", j, ok)
	}
}
