package material

import (
	"fmt"
	"image"
	"image/color"

	"github.com/qmuntal/gltf"

	"github.com/xypwn/filediver/extractor"
	"github.com/xypwn/filediver/stingray"
)

func writeCharacterSkin(ctx *extractor.Context, doc *gltf.Document, grayHash, lutHash stingray.Hash, options *ImageOptions) (uint32, error) {
	lutID := ctx.OverrideAsset(stingray.NewFileID(lutHash, stingray.Sum("texture")))
	lut, err := loadImage(ctx, lutID.Name)
	if err != nil {
		return 0, fmt.Errorf("reading skin palette: %w", err)
	}
	bounds := lut.Bounds()
	if bounds.Empty() {
		return 0, fmt.Errorf("skin palette has no colors")
	}
	// The model preview samples the default variation at v = 0.125.
	var palette [256]color.NRGBA
	y := bounds.Min.Y + bounds.Dy()/8
	for i := range palette {
		x := bounds.Min.X + (2*i+1)*bounds.Dx()/512
		palette[i] = color.NRGBAModel.Convert(lut.At(x, y)).(color.NRGBA)
		palette[i].A = 255
	}
	postProcess := func(gray image.Image) (image.Image, error) {
		result := image.NewNRGBA(gray.Bounds())
		for y := gray.Bounds().Min.Y; y < gray.Bounds().Max.Y; y++ {
			for x := gray.Bounds().Min.X; x < gray.Bounds().Max.X; x++ {
				value := color.NRGBAModel.Convert(gray.At(x, y)).(color.NRGBA).R
				result.SetNRGBA(x, y, palette[value])
			}
		}
		return result, nil
	}
	return writeTexture(ctx, doc, grayHash, postProcess, options, ".skin-"+lutID.Name.String())
}
