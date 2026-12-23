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

func TestNodeHash(t *testing.T) {
	gdtests.That(t, Path.AsNode("").Hash(), uint32(5381))
	gdtests.That(t, Path.AsNode("A").Hash(), uint32(177638))
	gdtests.That(t, Path.AsNode("/root:Size:X").Hash(), Path.AsNode("/root:Size:X").Hash())
	gdtests.That(t, Path.AsNode("A/B").Hash() != Path.AsNode("A/C").Hash(), true)
}
