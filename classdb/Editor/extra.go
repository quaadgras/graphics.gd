// Package Editor has what an extension can ask of the editor that is not a
// method of one of the editor's classes.
package Editor

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/pointers"
)

// AddDocumentation loads documentation for classes into the editor's help:
// XML as the editor's --doctool writes it. The classes registered with
// graphics.gd/classdb have theirs loaded for them.
func AddDocumentation(xml string) { editorAddDocumentation(xml) }

// AddPlugin adds the named class, which extends EditorPlugin, to the
// editor. A class registered with graphics.gd/classdb that extends
// EditorPlugin is added for it.
func AddPlugin(class string) {
	editorAddPlugin(gdcast.Class(pointers.Get(gd.NewStringName(class))))
}

// RemovePlugin removes a class that [AddPlugin] added.
func RemovePlugin(class string) {
	editorRemovePlugin(gdcast.Class(pointers.Get(gd.NewStringName(class))))
}

// These are the engine's, by way of graphics.gd, which has no reason to
// export what is about the editor alone.

//go:linkname editorAddDocumentation graphics%2egd.editorAddDocumentation
func editorAddDocumentation(xml string)

//go:linkname editorAddPlugin graphics%2egd.editorAddPlugin
func editorAddPlugin(class gdunsafe.Class)

//go:linkname editorRemovePlugin graphics%2egd.editorRemovePlugin
func editorRemovePlugin(class gdunsafe.Class)
