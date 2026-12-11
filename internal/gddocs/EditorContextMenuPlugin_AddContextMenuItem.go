/*
func _get_menu_options(data):
	add_context_menu_item("File Custom options", handle, ICON)
*/

package main

func EditorContextMenuPlugin_AddContextMenuItem() {
	editorContextMenuPlugin.AddContextMenuItem("File Custom options", func(data any) {})
}
