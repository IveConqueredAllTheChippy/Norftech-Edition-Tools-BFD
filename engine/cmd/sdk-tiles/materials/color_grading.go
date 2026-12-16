// SPDX-License-Identifier: BSD-3-Clause
// Copyright Filediver contributors
// Copied from this engine's extractor/entity (CreateColorGradingLut and its helpers), so that the tile helper does not
// import the extractor package and with it the process-running package. BSD-3-Clause, see FORK.md.

package materials

import (
	"fmt"
	"slices"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/x448/float16"
	"github.com/xypwn/filediver/stingray"
	"github.com/xypwn/filediver/stingray/entity"
	"github.com/xypwn/filediver/stingray/entity/asset_grading"
)

type Vec4F16 struct {
	X, Y, Z, W float16.Float16
}

func applyContrastMidpoint(matrix mgl32.Mat4, midpoint *mgl32.Mat4) mgl32.Mat4 {
	if midpoint == nil {
		midpoint = &mgl32.Mat4{}
		*midpoint = mgl32.Mat4FromCols(
			mgl32.Vec4{0.0, 0.0, 0.0, 0.5},
			mgl32.Vec4{0.0, 0.0, 0.0, 0.5},
			mgl32.Vec4{0.0, 0.0, 0.0, 0.5},
			mgl32.Vec4{0.0, 0.0, 0.0, 1.0},
		)
	}
	row := matrix.Row(3)
	row = row.Vec3().Mul(midpoint.At(3, 0)).Vec4(row.W())
	return mgl32.Mat4FromRows(
		matrix.Row(0),
		matrix.Row(1),
		matrix.Row(2),
		row,
	)
}

func convertToFloat16(rows []mgl32.Vec4) []Vec4F16 {
	result := make([]Vec4F16, 0)
	for _, row := range rows {
		result = append(result, Vec4F16{
			X: float16.Fromfloat32(row.X()),
			Y: float16.Fromfloat32(row.Y()),
			Z: float16.Fromfloat32(row.Z()),
			W: float16.Fromfloat32(row.W()),
		})
	}
	return result
}

func getF32(data any) (float32, error) {
	s, ok := data.(float32)
	if !ok {
		s64, ok := data.(float64)
		if !ok {
			return 0, fmt.Errorf("could not cast to float")
		}
		s = float32(s64)
	}
	return s, nil
}

func CreateColorGradingLut(entityInfo *entity.Entity) ([]Vec4F16, error) {
	var colorGradingLut []mgl32.Vec4
	for _, info := range entityInfo.Infos {
		if colorGradingLut != nil {
			break
		}
		for _, component := range info.Components {
			if component.ComponentData == nil {
				continue
			}
			if !slices.Contains(component.CategoryNames, stingray.Sum("asset_color_grading").Thin()) {
				continue
			}
			colorGradingLut = make([]mgl32.Vec4, 0)
			matrixMap := make(map[uint32]map[asset_grading.GradingType]mgl32.Mat4)
			for _, setting := range component.Settings {
				gradingType, err := asset_grading.GetGradingType(setting.ShaderName)
				if err != nil {
					continue
				}
				groupId, _ := asset_grading.GetGradingGroupId(setting.ShaderName)
				existing, ok := matrixMap[groupId]
				if !ok {
					existing = make(map[asset_grading.GradingType]mgl32.Mat4)
				}
				if gradingType == asset_grading.Color {
					colorMatrix, ok := existing[gradingType]
					if !ok && setting.ShaderIndex != 0 {
						val, err := getF32(setting.Data)
						if err != nil {
							existing[gradingType] = mgl32.Ident4()
						} else {
							existing[gradingType] = mgl32.Diag4(mgl32.Vec4{val, val, val, 1.0})
						}
						matrixMap[groupId] = existing
						continue
					} else if ok && setting.ShaderIndex != 0 {
						val, err := getF32(setting.Data)
						var matrix mgl32.Mat4
						if err != nil {
							matrix = mgl32.Ident4()
						} else {
							matrix = mgl32.Diag4(mgl32.Vec4{val, val, val, 1.0})
						}
						existing[gradingType] = colorMatrix.Mul4(matrix)
						matrixMap[groupId] = existing
						continue
					} else if ok && setting.ShaderIndex == 0 {
						matrix := gradingType.GetMatrix(setting.Data)
						existing[gradingType] = matrix.Mul4(colorMatrix)
						matrixMap[groupId] = existing
						continue
					}
				}
				existing[gradingType] = gradingType.GetMatrix(setting.Data)
				matrixMap[groupId] = existing
			}
			for groupId := range asset_grading.Groups {
				if groupId == 0 {
					continue
				}
				result := mgl32.Ident4()
				for _, val := range asset_grading.Order {
					matrix, exists := matrixMap[uint32(groupId)][val]
					if !exists {
						matrix = mgl32.Ident4()
					}
					if val == asset_grading.Contrast {
						var midpoint *mgl32.Mat4
						midpointValue, exists := matrixMap[uint32(groupId)][asset_grading.ContrastMidpoint]
						if exists {
							midpoint = &midpointValue
						}
						matrix = applyContrastMidpoint(matrix, midpoint)
					}
					result = result.Mul4(matrix)
				}

				row0, row1, row2, row3 := result.Rows()
				colorGradingLut = append(colorGradingLut, row0, row1, row2, row3)
			}
		}
	}

	return convertToFloat16(colorGradingLut), nil
}

func CreateIdentityColorGradingLut() []Vec4F16 {
	row0, row1, row2, row3 := mgl32.Ident4().Rows()
	colorGradingLut := convertToFloat16([]mgl32.Vec4{row0, row1, row2, row3}) // 4
	colorGradingLut = append(colorGradingLut, colorGradingLut...)             // 8
	colorGradingLut = append(colorGradingLut, colorGradingLut...)             // 16
	colorGradingLut = append(colorGradingLut, colorGradingLut...)             // 32
	colorGradingLut = append(colorGradingLut, colorGradingLut...)             // 64
	colorGradingLut = append(colorGradingLut, colorGradingLut[:36]...)        // 100

	return colorGradingLut
}
