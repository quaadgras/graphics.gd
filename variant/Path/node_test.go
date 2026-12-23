package Path_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Path"
)

func TestNodeSelectors(t *testing.T) {
	tests := []struct {
		path            string
		withoutSelector string
		selector        string
		numName         int
		names           []string
	}{
		{"A/B:Position:X", "A/B", "Position:X", 2, []string{"Position", "X"}},
		{"/root:Size:X", "/root", "Size:X", 2, []string{"Size", "X"}},
		{":Position", "", "Position", 1, []string{"Position"}},
		{"A/B", "A/B", "", 0, nil},
		{"../C", "../C", "", 0, nil},
		{"", "", "", 0, nil},
		{"A/v1.5:Size", "A/v1.5", "Size", 1, []string{"Size"}},
		{"A/é:Size:X", "A/é", "Size:X", 2, []string{"Size", "X"}},
	}
	for _, tc := range tests {
		node := Path.AsNode(tc.path)
		gdtests.That(t, node.WithoutSelector().String(), tc.withoutSelector)
		gdtests.That(t, node.Selector().String(), tc.selector)
		gdtests.That(t, node.NumName(), tc.numName)
		if len(tc.names) > 0 {
			gdtests.That(t, node.Name(0).String(), tc.names[0])
		}
		if len(tc.names) > 1 {
			gdtests.That(t, node.Name(1).String(), tc.names[1])
		}
	}
}

func TestNodeElement(t *testing.T) {
	tests := []struct {
		path     string
		count    int
		elements []string
	}{
		{"", 0, nil},
		{":Position", 0, nil},
		{".", 1, []string{"."}},
		{"Camera3D:Rotation:Y", 1, []string{"Camera3D"}},
		{"/root", 1, []string{"root"}},
		{"/root/A/B:p:x", 3, []string{"root", "A", "B"}},
		{"../A", 2, []string{"..", "A"}},
		{"A/", 1, []string{"A"}},
		{"A//B", 2, []string{"A", "B"}},
		{"//root", 1, []string{"root"}},
		{"/", 0, nil},
	}
	for _, tc := range tests {
		node := Path.AsNode(tc.path)
		gdtests.That(t, node.NumElement(), tc.count)
		for i, want := range tc.elements {
			gdtests.That(t, node.Element(i).String(), want)
		}
	}
}

func TestNodeStartingFrom(t *testing.T) {
	tests := []struct {
		path  string
		start int
		want  string
	}{
		{"/root/A/B:p:x", 0, "/root/A/B:p:x"},
		{"/root/A/B:p:x", 1, "A/B:p:x"},
		{"/root/A/B:p:x", 2, "B:p:x"},
		{"/root/A/B:p:x", 3, ":p:x"},
		{"/root/A/B:p:x", 4, ":x"},
		{"/root/A/B:p:x", 5, ""},
		{"/root/A/B:p:x", 6, ""},
		{"/root/A/B:p:x", -1, ":x"},
		{"/root/A/B:p:x", -3, "B:p:x"},
		{"/root/A/B:p:x", -5, "/root/A/B:p:x"},
		{"/root/A/B:p:x", -6, "/root/A/B:p:x"},
		{"A/B", 1, "B"},
		{"A/B", 2, ""},
		{"A//B", 1, "B"},
		{"A//B", 2, ""},
		{"A/B/", -1, "B"},
	}
	for _, tc := range tests {
		gdtests.That(t, Path.AsNode(tc.path).StartingFrom(tc.start).String(), tc.want)
	}
}

func TestNodeHash(t *testing.T) {
	gdtests.That(t, Path.AsNode("").Hash(), uint32(5381))
	gdtests.That(t, Path.AsNode("A").Hash(), uint32(177638))
	gdtests.That(t, Path.AsNode("/root:Size:X").Hash(), Path.AsNode("/root:Size:X").Hash())
	gdtests.That(t, Path.AsNode("A/B").Hash() != Path.AsNode("A/C").Hash(), true)
}
