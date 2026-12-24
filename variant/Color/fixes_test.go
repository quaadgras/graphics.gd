package Color_test

import (
	"math"
	"testing"

	"graphics.gd/variant/Color"
)

func TestLessFix(t *testing.T) {
	// Godot compares R, then G only if R is equal, then B, then A.
	if !Color.Less(Color.RGBA{R: 1, G: 99, B: 99, A: 99}, Color.RGBA{R: 2, G: 0, B: 0, A: 0}) {
		t.Error("(1,99,99,99) < (2,0,0,0) should be true: smaller R wins")
	}
	if !Color.Less(Color.RGBA{R: 1, G: 1, B: 99, A: 99}, Color.RGBA{R: 1, G: 2, B: 0, A: 0}) {
		t.Error("(1,1,99,99) < (1,2,0,0) should be true: equal R, smaller G wins")
	}
	if !Color.Less(Color.RGBA{R: 1, G: 1, B: 1, A: 99}, Color.RGBA{R: 1, G: 1, B: 2, A: 0}) {
		t.Error("(1,1,1,99) < (1,1,2,0) should be true: equal R,G, smaller B wins")
	}
	if Color.Less(Color.RGBA{R: 1, G: 1, B: 1, A: 1}, Color.RGBA{R: 1, G: 1, B: 1, A: 1}) {
		t.Error("equal colors should not be less")
	}
	if Color.Less(Color.RGBA{R: 2, G: 0, B: 0, A: 0}, Color.RGBA{R: 1, G: 99, B: 99, A: 99}) {
		t.Error("(2,0,0,0) < (1,99,99,99) should be false")
	}
}

func TestToLinearBoundary(t *testing.T) {
	// Godot: r < 0.04045 ? r/12.92 : pow((r+0.055)/1.055, 2.4).
	// At exactly 0.04045 the power branch applies.
	got := Color.ToLinear(Color.RGBA{R: 0.04045, G: 0, B: 0, A: 1})
	want := math.Pow((0.04045+0.055)/1.055, 2.4)
	if math.Abs(float64(got.R)-want) > 1e-6 {
		t.Errorf("ToLinear(0.04045) = %v, want %v", got.R, want)
	}
}

func TestAsUint32RoundTrip(t *testing.T) {
	green := Color.RGBA{R: 0, G: 1, B: 0, A: 1}
	if got := Color.AsUint32(green); got != 0x00FF00FF {
		t.Errorf("AsUint32(green) = %#x, want 0x00FF00FF", got)
	}
	if got := Color.Uint32(Color.AsUint32(green)); !Color.IsApproximatelyEqual(got, green) {
		t.Errorf("Uint32(AsUint32(green)) = %v, want %v", got, green)
	}
	if got := Color.AsUint32(Color.RGBA{R: 0.5, G: 0, B: 0, A: 1}); got != 0x800000FF {
		t.Errorf("AsUint32(0.5,0,0,1) = %#x, want 0x800000FF", got)
	}
}

func TestHSLZeroLightness(t *testing.T) {
	if got := Color.HSL(0.3, 0.5, 0); got != (Color.RGBA{R: 0, G: 0, B: 0, A: 1}) {
		t.Errorf("HSL(0.3,0.5,0) = %v, want opaque black", got)
	}
}

func TestHexInvalidDigits(t *testing.T) {
	if got := Color.Hex("#ggg"); got != (Color.RGBA{}) {
		t.Errorf("Hex(#ggg) = %v, want zero Color", got)
	}
	if got := Color.Hex("gg0000"); got != (Color.RGBA{}) {
		t.Errorf("Hex(gg0000) = %v, want zero Color", got)
	}
}

func TestIntegerConversionsMaskChannels(t *testing.T) {
	// Godot casts each channel to uint8/uint16 before packing; B=2.0
	// wraps to 254 (510 & 0xFF), it must not spill into the next channel.
	if got := Color.AsRGBA32(Color.RGBA{R: 0, G: 0, B: 2.0, A: 1}); got != 0x0000FEFF {
		t.Errorf("AsRGBA32(B=2) = %#x, want 0x0000FEFF", got)
	}
	if got := Color.AsRGBA64(Color.RGBA{R: 0, G: 0, B: 2.0, A: 1}); got != int64(0x0000FFFEFFFF) {
		t.Errorf("AsRGBA64(B=2) = %#x, want 0x0000FFFEFFFF", got)
	}
}

func TestIntegerConversionsMaskChannelsABGRARGB(t *testing.T) {
	c := Color.RGBA{R: 0, G: 2.0, B: 0, A: 1}
	if got := Color.AsABGR32(c); got != 0xFF00FE00 {
		t.Errorf("AsABGR32(G=2) = %#x, want 0xFF00FE00", got)
	}
	if got := Color.AsARGB32(c); got != 0xFF00FE00 {
		t.Errorf("AsARGB32(G=2) = %#x, want 0xFF00FE00", got)
	}
	if got := Color.AsABGR64(c); got != 0xFFFF0000FFFE0000 {
		t.Errorf("AsABGR64(G=2) = %#x, want 0xFFFF0000FFFE0000", got)
	}
	if got := Color.AsARGB64(c); got != 0xFFFF0000FFFE0000 {
		t.Errorf("AsARGB64(G=2) = %#x, want 0xFFFF0000FFFE0000", got)
	}
}
