package unit

import "testing"

func TestFixLaunchBuildFormats(t *testing.T) {
	for _, tc := range []struct {
		input, want MeshLayoutItemFormat
		stride      uint32
	}{
		{17, FormatU32, 4},
		{31, FormatVec4F16, 8},
		{FormatVec2F16, FormatVec2F16, 4},
		{17, 17, 16},
	} {
		layout := MeshLayout{NumItems: 1, VertexStride: tc.stride}
		layout.Items[0].Format = tc.input
		layout.FixLaunchBuildFormats()
		if got := layout.Items[0].Format; got != tc.want {
			t.Errorf("format %d with stride %d: got %d, want %d", tc.input, tc.stride, got, tc.want)
		}
	}
}
