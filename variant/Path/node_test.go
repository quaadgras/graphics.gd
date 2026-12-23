package Path_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Path"
)

func TestNodeHash(t *testing.T) {
	gdtests.That(t, Path.AsNode("").Hash(), uint32(5381))
	gdtests.That(t, Path.AsNode("A").Hash(), uint32(177638))
	gdtests.That(t, Path.AsNode("/root:Size:X").Hash(), Path.AsNode("/root:Size:X").Hash())
	gdtests.That(t, Path.AsNode("A/B").Hash() != Path.AsNode("A/C").Hash(), true)
}
