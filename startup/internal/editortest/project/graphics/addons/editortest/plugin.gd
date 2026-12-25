@tool
extends EditorPlugin
# Uses the project's Go classes the way that an editor does, has the project
# reloaded, breaks it and fixes it, and quits. run_editor_tests.sh looks for the
# line that says that all of it passed.

const CLASSES := ["Weapon", "Inventory", "Player", "Gauge", "Spinner", "Plugin"]
const SCENE := "res://gauge.tscn"

var failed := false


func _enter_tree() -> void:
	if DisplayServer.get_name() == "headless" and "--import" in OS.get_cmdline_args():
		return # gd has the editor import the project first.
	run.call_deferred()


func run() -> void:
	await has_classes(CLASSES)
	await get_tree().create_timer(1).timeout # the layout loads after the plugins.
	say("the classes are there")
	use(CLASSES)

	var root := make_scene()
	EditorInterface.open_scene_from_path(SCENE)
	await frames(10)
	root = EditorInterface.get_edited_scene_root()
	root.value = 7.5
	root.center = Vector2(3, 4)
	root.names = PackedStringArray(["a", "b"])
	root.bag = ClassDB.instantiate("Inventory")
	root.bag.main.damage = 11
	root.get_node("Scripted").speed = 9.5
	EditorInterface.inspect_object(root.get_node("Scripted"))
	await frames(5)
	check_scene("before a reload")

	for round in [1, 2]:
		write(source("Round%d" % round, ""))
		await has_classes(["Round%d" % round])
		await frames(10)
		say("reload %d is there" % round)
		check_scene("after reload %d" % round)
		use(CLASSES + ["Round%d" % round])

	# a program that dies as it starts takes nothing of the scene with it.
	write(source("Round3", "panic(\"expected by the editor test\")"))
	await until(func() -> bool: return not find_dock())
	await frames(10)
	check(root.value == 7.5, "the value of a property while there is no program is %s" % root.value)
	say("the program is gone")
	write("package main\n\nthis does not compile\n")
	await get_tree().create_timer(3).timeout
	write(source("Round4", ""))
	await has_classes(["Round4"])
	await frames(10)
	say("the program is back")
	check_scene("after a panic")

	EditorInterface.save_scene()
	await frames(10)
	var saved := FileAccess.get_file_as_string(SCENE)
	for want in ["value = 7.5", "center = Vector2(3, 4)", "damage = 11", "speed = 9.5"]:
		check(want in saved, "the scene was saved without %s:\n%s" % [want, saved])

	if not failed:
		print("EDITOR TEST: passed")
	get_tree().quit()


func say(what: String) -> void:
	print("EDITOR TEST: ", what)


func check(ok: bool, what: String) -> void:
	if not ok:
		failed = true
		print("EDITOR TEST: FAILED: ", what)


func frames(n: int) -> void:
	for i in n:
		await get_tree().process_frame


# the runner has the time limit.
func until(done: Callable) -> void:
	while not done.call():
		await get_tree().process_frame


func has_classes(names: Array) -> void:
	await until(func() -> bool: return names.all(func(c: String) -> bool: return ClassDB.class_exists(c)))


func find_dock() -> Node:
	return EditorInterface.get_base_control().find_child("GoTestDock", true, false)


func check_scene(when: String) -> void:
	var root := EditorInterface.get_edited_scene_root()
	check(root.value == 7.5, "%s value is %s" % [when, root.value])
	check(root.center == Vector2(3, 4), "%s center is %s" % [when, root.center])
	check(Array(root.names) == ["a", "b"], "%s names is %s" % [when, root.names])
	check(root.bag != null and root.bag.main != null and root.bag.main.damage == 11, "%s the bag is %s, with %s" % [when, root.bag, root.bag.main if root.bag else null])
	check(root.label != null and root.label.text == "found", "%s the label is %s" % [when, root.label])
	var scripted := root.get_node("Scripted")
	check(scripted.get("speed") == 9.5, "%s the speed in the script is %s" % [when, scripted.get("speed")])
	check(scripted.has_method("moved") and scripted.moved() > 0, "%s the script does not run" % when)
	check(find_dock() != null, "%s the dock of the Go plugin is not there" % when)


func source(name: String, start: String) -> String:
	return """package main

import (
	"graphics.gd/classdb"
	"graphics.gd/classdb/Node"
)

type %s struct {
	Node.Extension[%s]
	N int
}

func init() {
	classdb.Register[%s]()
	%s
}
""" % [name, name, name, start]


func write(text: String) -> void:
	var file := FileAccess.open(ProjectSettings.globalize_path("res://").path_join("../extra.go"), FileAccess.WRITE)
	file.store_string(text)
	file.close()


func make_scene() -> Node:
	var root: Node = ClassDB.instantiate("Gauge")
	root.name = "Gauge"
	var scripted := Node2D.new()
	scripted.name = "Scripted"
	scripted.set_script(load("res://mover.go"))
	root.add_child(scripted)
	scripted.owner = root
	var scene := PackedScene.new()
	scene.pack(root)
	ResourceSaver.save(scene, SCENE)
	root.free()
	return null


# use makes some of each class for a moment, as the editor does to know what
# the defaults of its properties are, and has the inspector show the resources.
# (Godot itself can crash if it shows a node that is in no scene.)
func use(classes: Array) -> void:
	for name in classes:
		if name == "Plugin":
			continue # the editor's own is the only one.
		for i in 20:
			var object: Object = ClassDB.instantiate(name)
			for property in object.get_property_list():
				if property.usage & PROPERTY_USAGE_STORAGE:
					object.get(property.name)
			if not object is RefCounted:
				object.free()
		if ClassDB.is_parent_class(name, "Resource"):
			var shown: Resource = ClassDB.instantiate(name)
			EditorInterface.inspect_object(shown)
			ResourceSaver.save(shown, "res://%s.tres" % name.to_lower())
	var root := EditorInterface.get_edited_scene_root()
	if root:
		EditorInterface.inspect_object(root)
