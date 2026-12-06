//go:build editor

package golang

import (
	_ "embed"

	"graphics.gd/classdb/ClassDB"
	"graphics.gd/classdb/Engine"
	"graphics.gd/variant/Object"
)

// The editor shows a script, and its language, with the icon that its theme
// has under the name of the script's class. It has none for a class that is
// not its own, unless a file of the project is named for it: so that there
// is nothing to put in the project, the icon is drawn from here and added to
// the theme, as the editor opens and again whenever the editor has made its
// theme anew (see [Language.Frame]).

// gopher is the Go gopher of the Material Icon Theme (see gopher.svg.LICENSE),
// which is drawn 24 units wide: an icon of the editor's is 16.
//
//go:embed gopher.svg
var gopher string

const gopherScale = 16.0 / 24.0

const iconsOfTheEditor = "EditorIcons"

// themeIcon adds the icon of a Go script to the editor's theme, if the
// theme is without it.
func themeIcon() {
	// a game has the singleton by name too, and no object for it.
	if !Engine.IsEditorHint() || !Engine.HasSingleton("EditorInterface") {
		return
	}
	editor := Engine.GetSingleton("EditorInterface")
	theme, ok := Object.Call(editor, "get_editor_theme").(Object.Any)
	if !ok {
		return
	}
	if has, _ := Object.Call(theme, "has_icon", "GoScript", iconsOfTheEditor).(bool); has {
		return
	}
	image, ok := ClassDB.Instantiate("Image").(Object.Any)
	if !ok {
		return
	}
	scale := 1.0
	switch editors := Object.Call(editor, "get_editor_scale").(type) {
	case float32:
		scale = float64(editors)
	case float64:
		scale = editors
	}
	Object.Call(image, "load_svg_from_string", gopher, scale*gopherScale)
	texture, ok := ClassDB.Instantiate("ImageTexture").(Object.Any)
	if !ok {
		return
	}
	Object.Call(texture, "set_image", image)
	Object.Call(theme, "set_icon", "GoScript", iconsOfTheEditor, texture)
}
