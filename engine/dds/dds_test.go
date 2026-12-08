package dds_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"math/rand"
	"testing"

	"github.com/xypwn/filediver/dds"
)

func TestSyntheticDDS(t *testing.T) {
	tests := []struct {
		name           string
		fourCC         string
		size           int
		pixelBytes     int
		dxgi           dds.DXGIFormat
		bc7Mode        uint
		bc1ThreeColour bool
		format         dds.PixelFormat
		hashes         [3]string
	}{
		{name: "bc1", fourCC: "DXT1", size: 8, hashes: [3]string{
			"80efcdbf26f7203fd529f43ddda00d8438aa108cdea1adb69ab346a62a2cf77b",
			"a20b04f696910c3dcb30c3573679907ebeba852367218d22dad13c5e6187ad7d",
			"a993db638c4f383c3f53d987be47b89c1f1d212613992577d12273b45417fe0d",
		}},
		{name: "bc1-three-colour", fourCC: "DXT1", size: 8, bc1ThreeColour: true, hashes: [3]string{
			"39e5b68b80beaa23efaaeaee935516cf8aaa27950667d902b06ea303ae371c51",
			"cfed225b005c971f8be60b8169789cc904812b08155b69ecefa8afbe7a2ddd77",
			"242d5e822626d2bfbb7cfdbceeac9ea9ed41e6ce7fb8f1a91b1fab7cae1ae5e3",
		}},
		{name: "bc3", fourCC: "DXT5", size: 16, hashes: [3]string{
			"262aa3ceba4f266d43f1b9b495b7f37052c4897e6333d3c2be9671ac6599d58b",
			"381b91d36cfbc553e9e889a557f63ea9f32449d3fc45514b4e2cdc487418900a",
			"16b141408867799e34515749d7f01f86563dcd31670ab4a99258c5f14a07e7e7",
		}},
		{name: "bc4", fourCC: "ATI1", size: 8, hashes: [3]string{
			"f06d69aae26e062f25a0b86026027a54576c92d4b21bcda3fd09ffed8b0dbed2",
			"150c981fb2beccaef92cfa791492061956b41634dd2592c90829ae081f08c107",
			"5a66e8486f73dead3ae103a75f3f4c703963c49840b820f4cf6ebcd929d6c520",
		}},
		{name: "bc5", fourCC: "ATI2", size: 16, hashes: [3]string{
			"09fc906de6348c65926ca3d477f61dfaa6eef40863d78115c021553d5e429c71",
			"b4a4769a2aba1b77821de470a649d9ac1d1b0159f62886e2b03c0e7129f02bf1",
			"c944a708e3062ab2995bfef4e25af7c432fa8b7a628cc129a3ab73569731814f",
		}},
		{name: "bc7-mode-0", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 0, hashes: [3]string{
			"c3cb8e33b8e52e88b5aa604c88ae63b5e92f10fff40c9ce6fc61693ec41114d5",
			"1f2b1c811a810f2f419d642afbce6fe7d28d364ded7033230095a07b588c954a",
			"4df4e6db2a271c9d6b5c09b2d89a4f611fd610d62eb2bc0c9272415d832c283a",
		}},
		{name: "bc7-mode-1", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 1, hashes: [3]string{
			"a8f2d6e31ec17bcca795178f3e67659ecfd8bdef285cc9721f591ba0e630e6dc",
			"a2f07dee1d759588d11d4c27bf13afaed48322722d8cb7136f5a448dba54a0fe",
			"c0b71a20c4e35f025ecedcbc6667b6c61eb7597c6e6a229d297431e1bed7c450",
		}},
		{name: "bc7-mode-2", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 2, hashes: [3]string{
			"a14b6c5ca919618cae317a77865374e895f18c11155ac4e43316701a0bcdc715",
			"7119c7c0578d9164b8b595aa276baef5ae53a3e717de8ad1efaee5d08219c03b",
			"bbdce8193fd82a65dc88ad940a817eadbf4c70a19d1e8c24892a416580b64b9f",
		}},
		{name: "bc7-mode-3", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 3, hashes: [3]string{
			"75ee727754277e39fec2a2fdabad3526b631fc2d9c935004343135029b9612ba",
			"3754df0afcc0c0e06618019910ddd373b0f21f4c65854804fc451311c1dd8663",
			"8cb2dac36f98f50d1af208dc4d43b3e98110f3ffd773aeade379321c5efe95b6",
		}},
		{name: "bc7-mode-4", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 4, hashes: [3]string{
			"5a433531f14bc04201bfa606e172c6bbc5dd5ce7f00630d7ba28e3d2bcce1c9c",
			"89bd54356bd0c2d107920cef9e60b2eaa0210d301be05b077c929bb1f7fce830",
			"ca8336b5d87d49e2aa08e0f7f61560d07ce5dd2b458397fa98cc1fec60b657a4",
		}},
		{name: "bc7-mode-5", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 5, hashes: [3]string{
			"d84ad50fcde913081842c4f4d7eb43524b7336380c534fd7904636addf4a2b96",
			"a7419e5520613195bcbbc2d09cdaf26ab8abf29c4c04e880f8af7314391b585e",
			"9e46909dff192fccbd1bed81c5928cd0036059894c6cbc713ac6acf9dca680c6",
		}},
		{name: "bc7-mode-6", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 6, hashes: [3]string{
			"c647e15c6dd0b6ac44e7c63662bfb1d97d7019de21a3769e67f885d28de236cf",
			"077470688fbb03c933f56ec0cfd6eb6de0a349deb62c68c4a59756e0e094c7cd",
			"66b23b3854f336d1b110cb27e71fea864c53f29db5803d0927efdb4025889502",
		}},
		{name: "bc7-mode-7", dxgi: dds.DXGIFormatBC7UNorm, size: 16, bc7Mode: 7, hashes: [3]string{
			"6cc19148c9573a02bac608ce13ecc184766636f0f18145c688c61e5c9c35e24f",
			"c967a44ef08a9315f73d4d29592574782a72995183e06579e4c6e2e7d32fb259",
			"3cad3ed057d755a11d108b41f4d4064b0f8cde914e246723b0d4b3f7c0ccdf70",
		}},
		{name: "dx10-rgba8", dxgi: dds.DXGIFormatR8G8B8A8UNorm, pixelBytes: 4, hashes: [3]string{
			"4f1edb0da18b0a83ed37c03219bf8bc97bf345e1522d787259cff46167fc3a9d",
			"360fa6993bebe5dfeeb839a4ef3f73e53c080a9244d80a2f0ccff7c644d53b14",
			"34019a55e5fb7dc9a207bfc7d1604ce75ca45d819d931458b90661048cde132e",
		}},
		{name: "dx10-rgba16-float", dxgi: dds.DXGIFormatR16G16B16A16Float, pixelBytes: 8, hashes: [3]string{
			"d50d598ebaad506b101012dc5c73085d2438314e80cd6a7086b62728d189f74a",
			"24056cc9fc095e108b19b7900d007e0eb13a6f52c1ba1ad2590e025baadc0536",
			"8a3eb02fba72aa72edf999d30dd7ec00edc2d594fbdfe04996c18e28767c24cf",
		}},
		{name: "rgb8", format: dds.PixelFormat{Flags: dds.PixelFormatFlagRGB, RGBBitCount: 24, RBitMask: 0xff, GBitMask: 0xff00, BBitMask: 0xff0000}, hashes: [3]string{
			"d2734d659efd19d30cd8e8238c4acf7794847f1960196b6cb74ffd1010acdf43",
			"62437d0893ef419e1c5bde5aa2d4722cfae2d61f87b386b80bb9ef812de83517",
			"7fdf5393f1b4ef51dacb899c736e6e7c92bbf5767e3f1726a8d22cbcc9dc1414",
		}},
		{name: "rgba8", format: dds.PixelFormat{Flags: dds.PixelFormatFlagRGB | dds.PixelFormatFlagAlphaPixels, RGBBitCount: 32, RBitMask: 0xff, GBitMask: 0xff00, BBitMask: 0xff0000, ABitMask: 0xff000000}, hashes: [3]string{
			"4f1edb0da18b0a83ed37c03219bf8bc97bf345e1522d787259cff46167fc3a9d",
			"360fa6993bebe5dfeeb839a4ef3f73e53c080a9244d80a2f0ccff7c644d53b14",
			"34019a55e5fb7dc9a207bfc7d1604ce75ca45d819d931458b90661048cde132e",
		}},
		{name: "r5g6b5", format: dds.PixelFormat{Flags: dds.PixelFormatFlagRGB, RGBBitCount: 16, RBitMask: 0xf800, GBitMask: 0x07e0, BBitMask: 0x001f}, hashes: [3]string{
			"da1fd6e64711a8dcb3d26494c9128921a2e2e57e3ef691aef024b49882c60b82",
			"26e840d3c9cdf8eb4871707bc10027cd0b3e78d374a2b52056c77b9f8291a6ca",
			"f0516219297886dd58bc5d5f249dd2f75c006a1a136f27bcc08f5470a700a424",
		}},
		{name: "l8", format: dds.PixelFormat{Flags: dds.PixelFormatFlagLuminance, RGBBitCount: 8, RBitMask: 0xff}, hashes: [3]string{
			"d9e362589aca2a705529349cb51ab54dd6b90fe1161e73479d759119aa575740",
			"2c2cd26e56805f311614a3564bf8183567b66bd8c3582b170eb3df257188aa01",
			"2c78facdb39bb6796d8afa0177526a4de1dc8da7a7db79d7706a0fec1c24e655",
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			format := test.format
			format.Size = 32
			if test.fourCC != "" {
				format.Flags = dds.PixelFormatFlagFourCC
				copy(format.FourCC[:], test.fourCC)
			}
			if test.dxgi != dds.DXGIFormatUnknown {
				format.Flags = dds.PixelFormatFlagFourCC
				copy(format.FourCC[:], "DX10")
			}
			header := dds.Header{
				Size: 124, Width: 4, Height: 4, MipMapCount: 3,
				Flags:       dds.HeaderFlagCaps | dds.HeaderFlagWidth | dds.HeaderFlagHeight | dds.HeaderFlagPixelFormat | dds.HeaderFlagMipMapCount,
				Caps:        dds.CapsTexture | dds.CapsMipMap,
				PixelFormat: format,
			}
			buf := bytes.NewBufferString("DDS ")
			if err := binary.Write(buf, binary.LittleEndian, header); err != nil {
				t.Fatal(err)
			}
			if test.dxgi != dds.DXGIFormatUnknown {
				dx10 := dds.DXT10Header{DXGIFormat: test.dxgi, ResourceDimension: dds.D3D10ResourceDimensionTexture2D, ArraySize: 1}
				if err := binary.Write(buf, binary.LittleEndian, dx10); err != nil {
					t.Fatal(err)
				}
			}
			rng := rand.New(rand.NewSource(52))
			for _, side := range []int{4, 2, 1} {
				size := test.size
				if size == 0 {
					size = side * side * (test.pixelBytes + int(format.RGBBitCount/8))
				}
				data := make([]byte, size)
				_, _ = rng.Read(data)
				switch {
				case test.bc1ThreeColour:
					// Order the endpoints for the three-colour palette.
					data[1] &= 0x7f
					data[3] |= 0x80
					// Exercise the three colours without selecting the transparent index.
					for pixel := range 16 {
						index := 4 + pixel/4
						shift := 2 * (pixel % 4)
						if data[index]>>shift&3 == 3 {
							data[index] &^= 1 << shift
						}
					}
				case test.fourCC == "DXT1":
					// Order the endpoints for BC1's opaque four-colour mode.
					data[1] |= 0x80
					data[3] &= 0x7f
				case test.dxgi == dds.DXGIFormatBC7UNorm:
					// The first set bit identifies the mode, with the least significant bit first.
					modeBit := byte(1 << test.bc7Mode)
					data[0] = data[0]&^(modeBit-1) | modeBit
				case test.dxgi == dds.DXGIFormatR16G16B16A16Float:
					// Constrain the generated half floats to finite values in [0.125, 2).
					for i := 1; i < len(data); i += 2 {
						data[i] = (data[i] & 0x0f) | 0x30
					}
				}
				buf.Write(data)
			}
			img, err := dds.Decode(buf, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(img.Images) != 1 || len(img.Images[0].MipMaps) != 3 {
				t.Fatal("expected one image with three mipmaps")
			}
			var sums [3]string
			for i, mip := range img.Images[0].MipMaps {
				side := 4 >> i
				if want := image.Rect(0, 0, side, side); mip.Bounds() != want {
					t.Fatalf("mipmap %d bounds = %v, want %v", i, mip.Bounds(), want)
				}
				hash := sha256.New()
				for y := 0; y < side; y++ {
					for x := 0; x < side; x++ {
						r, g, b, a := mip.At(x, y).RGBA()
						if err := binary.Write(hash, binary.BigEndian, [4]uint32{r, g, b, a}); err != nil {
							t.Fatal(err)
						}
					}
				}
				sums[i] = fmt.Sprintf("%x", hash.Sum(nil))
			}
			if sums != test.hashes {
				t.Fatalf("pixel checksums for %s: %s", test.name, sums)
			}
		})
	}
}
