package gd_test

import (
	"maps"
	"testing"

	"graphics.gd/classdb/DPITexture"
	"graphics.gd/classdb/GraphEdit"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Dictionary"
	"graphics.gd/variant/String"
)

// TestTypedDictionary checks the properties that the engine names the key
// and value types of a dictionary for (typeddictionary::K;V, Godot 4.8):
// a Go map of those types for the class, a Dictionary.Map of the engine's
// types for its Advanced methods.
func TestTypedDictionary(t *testing.T) {
	graph := GraphEdit.New()
	defer graph.AsNode().QueueFree()

	names := map[int]string{1: "one", 2: "two"}
	graph.SetTypeNames(names)
	if got := graph.TypeNames(); !maps.Equal(got, names) {
		t.Errorf("GraphEdit.TypeNames: got %v, want %v", got, names)
	}
	typed := GraphEdit.Advanced(graph).GetTypeNames()
	if typed.Len() != 2 || typed.Index(2).String() != "two" {
		t.Errorf("GraphEdit.GetTypeNames: got %v entries, [2]=%q", typed.Len(), typed.Index(2).String())
	}
	local := Dictionary.New[int64, String.Readable]()
	local.SetIndex(7, String.New("seven"))
	GraphEdit.Advanced(graph).SetTypeNames(local)
	if got, want := graph.TypeNames(), (map[int]string{7: "seven"}); !maps.Equal(got, want) {
		t.Errorf("GraphEdit.SetTypeNames(Dictionary.Map): got %v, want %v", got, want)
	}

	texture := DPITexture.New()
	red, blue := Color.RGBA{R: 1, A: 1}, Color.RGBA{B: 1, A: 1}
	colors := map[Color.RGBA]Color.RGBA{red: blue}
	texture.SetColorMap(colors)
	if got := texture.ColorMap(); !maps.Equal(got, colors) {
		t.Errorf("DPITexture.ColorMap: got %v, want %v", got, colors)
	}
	if got := DPITexture.Advanced(texture).GetColorMap().Index(red); got != blue {
		t.Errorf("DPITexture.GetColorMap[red]: got %v, want %v", got, blue)
	}
}
