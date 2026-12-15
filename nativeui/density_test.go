package nativeui

import "testing"

func TestDensityScale(t *testing.T) {
	for _, c := range []struct {
		dpi  int
		rows int32
		want float32
	}{
		{96, 1080, 1}, {0, 1080, 1}, {96, 1600, 1.5}, {96, 2160, 2}, {-1, 2160, 2},
		{120, 1080, 1.25}, {144, 2160, 1.5}, {163, 2160, 1.75}, {192, 2160, 2}, {72, 768, 1}, {600, 4000, 4},
	} {
		if got := densityScale(c.dpi, c.rows); float32(got) != c.want {
			t.Errorf("densityScale(%d, %d) = %v, want %v", c.dpi, c.rows, got, c.want)
		}
	}
}
