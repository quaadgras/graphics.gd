/**************************************************************************/
/*  test_quaternion.cpp                                                   */
/**************************************************************************/
/*                         This file is part of:                          */
/*                             GODOT ENGINE                               */
/*                        https://godotengine.org                         */
/**************************************************************************/
/* Copyright (c) 2014-present Godot Engine contributors (see AUTHORS.md). */
/* Copyright (c) 2007-2014 Juan Linietsky, Ariel Manzur.                  */
/*                                                                        */
/* Permission is hereby granted, free of charge, to any person obtaining  */
/* a copy of this software and associated documentation files (the        */
/* "Software"), to deal in the Software without restriction, including    */
/* without limitation the rights to use, copy, modify, merge, publish,    */
/* distribute, sublicense, and/or sell copies of the Software, and to     */
/* permit persons to whom the Software is furnished to do so, subject to  */
/* the following conditions:                                              */
/*                                                                        */
/* The above copyright notice and this permission notice shall be         */
/* included in all copies or substantial portions of the Software.        */
/*                                                                        */
/* THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,        */
/* EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF     */
/* MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. */
/* IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY   */
/* CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,   */
/* TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE      */
/* SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.                 */
/**************************************************************************/

// Ported from Godot 4.8's tests: test_node_path.cpp

package Path_test

import (
	"testing"

	"graphics.gd/internal/gdtests"
	"graphics.gd/variant/Path"
)

func TestGodotRelativePath(t *testing.T) {
	p := Path.AsNode("Path2D/PathFollow2D/Sprite2D:position:x")
	gdtests.That(t, p.PrefixedWithSelector().String(), ":Path2D/PathFollow2D/Sprite2D:position:x")
	gdtests.That(t, p.Selector().String(), "position:x")
	gdtests.That(t, p.Element(0).String(), "Path2D")
	gdtests.That(t, p.Element(1).String(), "PathFollow2D")
	gdtests.That(t, p.Element(2).String(), "Sprite2D")
	gdtests.That(t, p.Element(3).String(), "")
	gdtests.That(t, p.Element(-1).String(), "")
	gdtests.That(t, p.NumElement(), 3)
	gdtests.That(t, p.Name(0).String(), "position")
	gdtests.That(t, p.Name(1).String(), "x")
	gdtests.That(t, p.Name(2).String(), "")
	gdtests.That(t, p.Name(-1).String(), "")
	gdtests.That(t, p.NumName(), 2)
	gdtests.That(t, p.IsAbsolute(), false)
	gdtests.That(t, p.IsEmpty(), false)
}

func TestGodotAbsolutePath(t *testing.T) {
	p := Path.AsNode("/root/Sprite2D")
	gdtests.That(t, p.PrefixedWithSelector().String(), ":root/Sprite2D")
	gdtests.That(t, p.Selector().String(), "")
	gdtests.That(t, p.Element(0).String(), "root")
	gdtests.That(t, p.Element(1).String(), "Sprite2D")
	gdtests.That(t, p.Element(2).String(), "")
	gdtests.That(t, p.Element(-1).String(), "")
	gdtests.That(t, p.NumElement(), 2)
	gdtests.That(t, p.NumName(), 0)
	gdtests.That(t, p.IsAbsolute(), true)
	gdtests.That(t, p.IsEmpty(), false)
}

func TestGodotEmptyPath(t *testing.T) {
	p := Path.AsNode("")
	gdtests.That(t, p.PrefixedWithSelector().String(), "")
	gdtests.That(t, p.Selector().String(), "")
	gdtests.That(t, p.NumElement(), 0)
	gdtests.That(t, p.NumName(), 0)
	gdtests.That(t, p.IsAbsolute(), false)
	gdtests.That(t, p.IsEmpty(), true)
}

func TestGodotSliceSingleArg(t *testing.T) {
	rel := Path.AsNode("Parent/Child:prop:subprop")
	abs := Path.AsNode("/root/Parent/Child:prop")
	gdtests.That(t, rel.StartingFrom(3).String(), ":subprop")
	gdtests.That(t, rel.StartingFrom(1).String(), "Child:prop:subprop")
	gdtests.That(t, rel.StartingFrom(-1).String(), ":subprop")
	gdtests.That(t, abs.StartingFrom(1).String(), "Parent/Child:prop")
	gdtests.That(t, abs.StartingFrom(3).String(), ":prop")
	gdtests.That(t, Path.AsNode("").StartingFrom(0).String(), "")
	gdtests.That(t, Path.AsNode("/").StartingFrom(-1).String(), "/")
}

func TestGodotSliceOmitted(t *testing.T) {
	t.Run("omitted: two-arg slice", func(t *testing.T) {
		t.Skip(`no ToNode slice(start, end) equivalent; only StartingFrom(start): CHECK(node_path_relative.slice(0, 2) == NodePath("Parent/Child"));`)
	})
}
