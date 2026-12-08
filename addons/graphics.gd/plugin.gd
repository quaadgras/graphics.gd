@tool
extends EditorPlugin
## graphics.gd for the Godot editor: installs the Go toolchain and the gd
## command the first time the plugin is enabled, so that the project's Go
## code can be built.

const Installer := preload("installer.gd")
const MENU := "Install graphics.gd (Go)..."

var installer: Node
var dialog: AcceptDialog
var bar: ProgressBar

func _enter_tree() -> void:
	Installer.add_to_path()
	add_tool_menu_item(MENU, _ask)
	if not Installer.ready_to_build():
		_ask.call_deferred()
	else:
		_attach.call_deferred()

func _exit_tree() -> void:
	remove_tool_menu_item(MENU)
	if dialog != null:
		_close(dialog)
	if installer != null:
		installer.queue_free()

## Asks before anything is downloaded.
func _ask() -> void:
	if installer != null:
		return # installing already.
	if Installer.ready_to_build():
		_report("graphics.gd is installed: Go and the gd command are ready.")
		return
	var confirm := ConfirmationDialog.new()
	confirm.title = "graphics.gd"
	var needs := []
	if Installer.find_go() == "":
		needs.append("the Go toolchain (%s, about 70 MB, from go.dev)" % Installer.GO_SERIES)
	needs.append("the gd command (built from graphics.gd/cmd/gd)")
	confirm.dialog_text = "graphics.gd builds this project's Go code with:\n\n  • %s\n\nInstall into %s?" % ["\n  • ".join(needs), Installer.gdpath()]
	confirm.ok_button_text = "Install"
	confirm.confirmed.connect(_install)
	confirm.visibility_changed.connect(func():
		if not confirm.visible:
			confirm.queue_free())
	EditorInterface.popup_dialog_centered(confirm)

func _install() -> void:
	installer = Installer.new()
	add_child(installer)
	dialog = AcceptDialog.new()
	dialog.title = "Installing graphics.gd"
	dialog.get_ok_button().disabled = true
	# the dialog lays out one child, under its own (empty) text.
	var box := VBoxContainer.new()
	var status_label := Label.new()
	status_label.text = "Starting"
	box.add_child(status_label)
	bar = ProgressBar.new()
	bar.max_value = 1
	bar.custom_minimum_size = Vector2(420, 0)
	box.add_child(bar)
	dialog.add_child(box)
	installer.progressed.connect(func(status: String, fraction: float):
		status_label.text = status
		bar.indeterminate = fraction < 0
		bar.value = maxf(fraction, 0))
	EditorInterface.popup_dialog_centered(dialog)
	var err: String = await installer.install()
	installer.queue_free()
	installer = null
	_close(dialog)
	dialog = null
	if err != "":
		push_error("graphics.gd: " + err)
		_report("graphics.gd could not be installed:\n\n" + err)
		return
	await _attach()

## The project's Go extension, which gd writes.
const EXTENSION := "res://go.gdextension"
## What the file was called before, which a project may still have.
const EXTENSION_BEFORE := "res://library.gdextension"
## The engine that graphics.gd is for, and those after it.
const ENGINE := [4, 7, 2]

var attaching := false

## Has the editor load the project's Go extension, if it has not: gd, which
## sees that an editor is running it (RUNNING_INSIDE_GODOT), builds the
## extension in place of starting an editor, with nothing of the project in it, and the editor loads
## it where it is. It stays loaded for as long as the editor runs, building
## the project's Go code itself and again as the code changes, so there is
## nothing to do when the editor has it already, as it has every time the
## project is opened after the first.
func _attach() -> void:
	if attaching or GDExtensionManager.is_extension_loaded(EXTENSION) or GDExtensionManager.is_extension_loaded(EXTENSION_BEFORE):
		return
	var version := Engine.get_version_info()
	var engine := [version.major, version.minor, version.patch]
	if engine < ENGINE:
		_report("graphics.gd needs Godot %d.%d.%d or later: this is Godot %d.%d.%d." % (ENGINE + engine))
		return
	attaching = true
	var waiting := AcceptDialog.new()
	waiting.title = "graphics.gd"
	waiting.dialog_text = "Building the Go extension of this project.\nThe first time takes a minute or two."
	waiting.get_ok_button().disabled = true
	EditorInterface.popup_dialog_centered(waiting)
	# gd is run where the project is, which is where the editor runs, and
	# is told that it is an editor that runs it.
	OS.set_environment("RUNNING_INSIDE_GODOT", "1")
	var output := []
	var thread := Thread.new()
	thread.start(func() -> int:
		return OS.execute(Installer.find_gd(), [], output, true))
	while thread.is_alive():
		await get_tree().process_frame
	var status: int = thread.wait_to_finish()
	_close(waiting)
	attaching = false
	if status != 0:
		push_error("graphics.gd: gd failed:\n" + "".join(output))
		_report("The Go extension could not be built: see the Output panel for what gd said.")
		return
	# the engine runs the project's Go code through this main loop.
	if ProjectSettings.get_setting("application/run/main_loop_type", "SceneTree") == "SceneTree":
		ProjectSettings.set_setting("application/run/main_loop_type", "GoMainLoop")
		ProjectSettings.save()
	# The editor loads the extension as it next starts, with every other
	# extension of the project. It is not loaded into the editor as it
	# runs: an editor has made itself for the script languages it started
	# with (the languages that its New Script dialog offers, the scenes it
	# could not load for their Go scripts), and one that was given another
	# has crashed for it.
	var restart := ConfirmationDialog.new()
	restart.title = "graphics.gd"
	restart.dialog_text = "Go is ready for this project.\n\nRestart the editor to load it?"
	restart.ok_button_text = "Save & Restart"
	restart.cancel_button_text = "Later"
	restart.confirmed.connect(func(): EditorInterface.restart_editor(true))
	restart.visibility_changed.connect(func():
		if not restart.visible:
			restart.queue_free())
	EditorInterface.popup_dialog_centered(restart)

## Closes a dialog that is showing. It is hidden before it is freed: the
## editor makes the next dialog a child of the one that is showing, which
## would be freed with it.
func _close(window: Window) -> void:
	if is_instance_valid(window):
		window.hide()
		window.queue_free()

func _report(text: String) -> void:
	var report := AcceptDialog.new()
	report.title = "graphics.gd"
	report.dialog_text = text
	report.visibility_changed.connect(func():
		if not report.visible:
			report.queue_free())
	EditorInterface.popup_dialog_centered(report)
