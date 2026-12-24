// Package Path provides methods and a type for working with slash-separated path strings.
package Path

import (
	"path"
	"slices"
	"strings"

	"graphics.gd/variant/String"
)

// ToNode represents a path to a generic node within a tree.
//
// A path is composed of slash-separated (/) names and colon-separated (:) selectors.
// ".." and "." are special names. They refer to the parent and the current element
// respectively.
//
// The following examples are paths relative to the current element:
//
//	"A"     			  // Points to the direct child A.
//	"A/B"   			  // Points to A's child B.
//	"."     			  // Points to the current element.
//	".."    			  // Points to the parent element.
//	"../C"  			  // Points to the sibling element C.
//	"../.." 		      // Points to the grandparent element.
//	"/root"     		  // Points to the root element.
//	":Position"           // Points to this items's position.
//	":Position:X"         // Points to this items's position in the x axis.
//	"Camera3D:Rotation:Y" // Points to the child Camera3D and its y rotation.
//	"/root:Size:X"        // Points to the root Window and its width.
type ToNode String.Unicode

// AsNode returns the given path as a node path.
func AsNode[T String.Any](path T) ToNode {
	return ToNode(String.New(path))
}

func (s ToNode) String() string               { return String.Unicode(s).String() }
func (s ToNode) MarshalText() ([]byte, error) { return String.Unicode(s).MarshalText() }
func (s *ToNode) UnmarshalText(text []byte) error {
	return (*String.Unicode)(s).UnmarshalText(text)
}

// PrefixedWithSelector returns a copy of this path with a period character (.) prefixed,
// transforming it to a pure selector with no items (relative to the current item).
func (s ToNode) PrefixedWithSelector() ToNode { //gd:NodePath.get_as_property_path
	if String.Length(s) == 0 {
		return s
	}
	if s.IsAbsolute() {
		// Absolute paths lose their leading slash: "/root" -> ":root".
		return String.Append(ToNode(String.New(":")), ToNode(String.Slice(s, 1, String.Length(s))))
	}
	return String.Append(ToNode(String.New(":")), s)
}

// WithoutSelector returns the path up until the first selector.
func (s ToNode) WithoutSelector() ToNode { //gd:NodePath.get_concatenated_names
	index := String.FindIndex(s, ":")
	if index == -1 {
		return s
	}
	return String.Slice(s, 0, index)
}

// Selector returns the selector in the path.
func (s ToNode) Selector() String.Unicode { //gd:NodePath.get_concatenated_subnames
	index := String.FindIndex(s, ":")
	if index == -1 {
		return String.New("")
	}
	return String.Unicode(String.Slice(s, index+1, String.Length(s)))
}

// elementNames returns the slash-separated names in the path, without
// any selectors and without empty items (so a leading slash of an
// absolute path, repeated slashes and a trailing slash add no name).
func (s ToNode) elementNames() []String.Unicode {
	var names []String.Unicode
	for name := range String.Splits(s.WithoutSelector(), "/") {
		if String.Length(name) > 0 {
			names = append(names, String.Unicode(name))
		}
	}
	return names
}

// elementSelectors returns the colon-separated selectors in the path.
func (s ToNode) elementSelectors() []String.Unicode {
	if selector := s.Selector(); String.Length(selector) > 0 {
		return slices.Collect(String.Splits(selector, ":"))
	}
	return nil
}

// Element returns the name indicated by idx, starting from 0. Names only:
// selectors are not counted and a leading slash is not a name.
func (s ToNode) Element(i int) String.Unicode { //gd:NodePath.get_name
	if names := s.elementNames(); i >= 0 && i < len(names) {
		return names[i]
	}
	return String.New("")
}

// NumElement returns the number of names in the path. Names only:
// selectors are not counted and a leading slash is not a name.
func (s ToNode) NumElement() int { //gd:NodePath.get_name_count
	return len(s.elementNames())
}

// Name returns the sub-selector indicated by idx, starting from 0.
func (s ToNode) Name(i int) String.Unicode { //gd:NodePath.get_subname
	parts := slices.Collect(String.Splits(s.Selector(), ":"))
	if i >= 0 && i < len(parts) {
		return String.Unicode(parts[i])
	}
	return String.New("")
}

// NumName returns the number of sub-selectors in the path.
func (s ToNode) NumName() int { //gd:NodePath.get_subname_count
	if selector := s.Selector(); String.Length(selector) == 0 {
		return 0
	}
	return len(slices.Collect(String.Splits(s.Selector(), ":"))) // FIXME optimise
}

// Hash returns the 32-bit hash value representing the paths contents.
//
// Note: paths with equal hash values are not guaranteed to be the same,
// as a result of hash collisions. Paths with different hash values are
// guaranteed to be different.
func (s ToNode) Hash() uint32 { //gd:NodePath.hash
	return String.Hash(s)
}

// IsAbsolute returns true if the path's starting point is explicitly defined.
// Unlike a relative path, an absolute path is represented by a leading slash character (/).
// This method is the opposite of [ToNode.IsRelative].
//
// This includes all paths starting with "res://", "user://", "C:\", "/", etc.
func (s ToNode) IsAbsolute() bool { //gd:NodePath.is_absolute
	return path.IsAbs(s.String())
}

// IsEmpty returns true if the paths's length is 0 ("").
func (s ToNode) IsEmpty() bool { //gd:NodePath.is_empty
	return String.Length(s) == 0
}

// StartingFrom returns the path from the given part index to the end of
// the path. Parts are the names first, then the selectors: a negative
// index counts back from the last part, and dropping the first part of
// an absolute path makes it relative. An index past the last part
// gives the empty path, and a negative index reaching before the first
// part gives the whole path.
func (s ToNode) StartingFrom(start int) ToNode { //gd:NodePath.slice
	names := s.elementNames()
	selectors := s.elementSelectors()
	total := len(names) + len(selectors)
	if start < 0 {
		start += total
	}
	if start <= 0 {
		return s
	}
	if start >= total {
		return AsNode("")
	}
	var remainingNames []String.Unicode
	var remainingSelectors []String.Unicode
	if start < len(names) {
		remainingNames = names[start:]
		remainingSelectors = selectors
	} else {
		remainingSelectors = selectors[start-len(names):]
	}
	var b strings.Builder
	for _, name := range remainingNames {
		if b.Len() > 0 {
			b.WriteByte('/')
		}
		b.WriteString(name.String())
	}
	for _, selector := range remainingSelectors {
		b.WriteByte(':')
		b.WriteString(selector.String())
	}
	return AsNode(b.String())
}
