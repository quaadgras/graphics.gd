@tool
extends Node
## Installs what graphics.gd needs on this machine, into GDPATH (~/gd unless
## the environment says otherwise): the Go toolchain, downloaded from go.dev
## when the machine has none that will do, and the gd command, which builds
## the project's Go code.

const Archive := preload("archive.gd")

## The Go releases that gd builds with.
const GO_SERIES := "go1.27"
const GO_RELEASES := "https://go.dev/dl/?mode=json"
const GO_DOWNLOAD := "https://go.dev/dl/"
const GD_PACKAGE := "graphics.gd/cmd/gd@release"

## Emitted with what the installer is doing, and how far along it is (0 to
## 1, or -1 when that is not known).
signal progressed(status: String, fraction: float)

static func gdpath() -> String:
	var path := OS.get_environment("GDPATH")
	if path == "":
		var home := OS.get_environment("USERPROFILE") if OS.get_name() == "Windows" else OS.get_environment("HOME")
		path = home.path_join("gd")
	return path

static func exe(name: String) -> String:
	return name + ".exe" if OS.get_name() == "Windows" else name

## The go command that was installed here, whether or not it is there.
static func local_go() -> String:
	return gdpath().path_join("go/bin").path_join(exe("go"))

static func local_gd() -> String:
	return gdpath().path_join("bin").path_join(exe("gd"))

## Reports whether there is such a command to run: the file, for a path, or
## one of that name in the PATH. Running one that is not there is an error
## in the editor's output.
static func exists(command: String) -> bool:
	if command.is_absolute_path():
		return FileAccess.file_exists(command)
	var separator := ";" if OS.get_name() == "Windows" else ":"
	for directory in OS.get_environment("PATH").split(separator, false):
		if FileAccess.file_exists(directory.path_join(exe(command))):
			return true
	return false

## Returns the go command to use, or an empty string if Go is to be
## installed: the one installed here, or else the one in PATH, if it is of
## the releases that gd builds with.
static func find_go() -> String:
	for go in [local_go(), "go"]:
		var output := []
		if exists(go) and OS.execute(go, ["version"], output) == 0 and str(output[0]).begins_with("go version " + GO_SERIES + "."):
			return go
	return ""

## Returns the gd command to use, or an empty string if it is to be installed.
static func find_gd() -> String:
	for gd in [local_gd(), "gd"]:
		if exists(gd) and OS.execute(gd, ["version"], []) == 0:
			return gd
	return ""

static func ready_to_build() -> bool:
	return find_go() != "" and find_gd() != ""

## Puts the directories of go and gd first in the PATH of the editor, and so
## of everything it runs: the project's extension runs gd to build.
static func add_to_path() -> void:
	var separator := ";" if OS.get_name() == "Windows" else ":"
	var path := OS.get_environment("PATH")
	for directory in [gdpath().path_join("go/bin"), gdpath().path_join("bin")]:
		if DirAccess.dir_exists_absolute(directory) and not path.split(separator).has(directory):
			path = directory + separator + path
	OS.set_environment("PATH", path)

static func goos() -> String:
	match OS.get_name():
		"Windows": return "windows"
		"macOS": return "darwin"
		"Linux": return "linux"
		"FreeBSD": return "freebsd"
	return ""

static func goarch() -> String:
	match Engine.get_architecture_name():
		"x86_64": return "amd64"
		"arm64": return "arm64"
	return ""

## Installs whatever is missing. Returns an empty string, or what went wrong.
func install() -> String:
	var go := find_go()
	if go == "":
		var err := await _install_go()
		if err != "":
			return err
		go = local_go()
	add_to_path()
	if find_gd() == "":
		var err := await _install_gd(go)
		if err != "":
			return err
	add_to_path()
	progressed.emit("graphics.gd is installed", 1)
	return ""

func _install_go() -> String:
	if goos() == "" or goarch() == "":
		return "there is no Go download for %s/%s: install Go from https://go.dev/dl/" % [OS.get_name(), Engine.get_architecture_name()]
	progressed.emit("Looking for the latest Go release", -1)
	var listing: Variant = await _fetch(GO_RELEASES, "")
	if listing is String:
		return listing
	var releases: Variant = JSON.parse_string((listing as PackedByteArray).get_string_from_utf8())
	if not releases is Array:
		return "go.dev did not list its releases"
	var chosen := {}
	for release in releases:
		if not str(release.get("version", "")).begins_with(GO_SERIES + "."):
			continue
		for file in release.get("files", []):
			if file.get("kind") == "archive" and file.get("os") == goos() and file.get("arch") == goarch():
				chosen = file
		break
	if chosen.is_empty():
		return "go.dev has no %s release for %s/%s" % [GO_SERIES, goos(), goarch()]
	var filename: String = chosen["filename"]
	if filename.get_file() != filename or not filename.begins_with("go"):
		return "go.dev named a download that is not one of Go's"
	DirAccess.make_dir_recursive_absolute(gdpath())
	var archive := gdpath().path_join(filename)
	var err: Variant = await _fetch(GO_DOWNLOAD + filename, archive, "Downloading " + filename, int(chosen.get("size", 0)))
	if err is String and err != "":
		return err
	progressed.emit("Checking " + filename, -1)
	if FileAccess.get_sha256(archive) != str(chosen.get("sha256", "")).to_lower():
		DirAccess.remove_absolute(archive)
		return filename + " is not what go.dev published, it was not installed"
	# the archive has a go directory at its top, which becomes GDPATH/go once
	# all of it is there.
	var staging := gdpath().path_join("go.installing")
	_remove(staging)
	var result := [""]
	var task := WorkerThreadPool.add_task(func():
		result[0] = Archive.extract(archive, staging, func(fraction: float):
			progressed.emit.call_deferred("Extracting " + filename, fraction)))
	while not WorkerThreadPool.is_task_completed(task):
		await get_tree().process_frame
	WorkerThreadPool.wait_for_task_completion(task)
	await get_tree().process_frame # the last of the progress it reported.
	DirAccess.remove_absolute(archive)
	if result[0] != "":
		_remove(staging)
		return result[0]
	_remove(gdpath().path_join("go"))
	if DirAccess.rename_absolute(staging.path_join("go"), gdpath().path_join("go")) != OK:
		return "cannot move Go into " + gdpath()
	_remove(staging)
	if find_go() != local_go():
		return "Go was installed in %s, but does not run" % gdpath().path_join("go")
	return ""

func _install_gd(go: String) -> String:
	progressed.emit("Building the gd command (this takes a minute)", -1)
	# go install puts the command in GOBIN.
	var had := OS.get_environment("GOBIN")
	OS.set_environment("GOBIN", gdpath().path_join("bin"))
	var output := []
	var code := [0]
	var task := WorkerThreadPool.add_task(func():
		code[0] = OS.execute(go, ["install", GD_PACKAGE], output, true))
	while not WorkerThreadPool.is_task_completed(task):
		await get_tree().process_frame
	WorkerThreadPool.wait_for_task_completion(task)
	if had == "":
		OS.unset_environment("GOBIN")
	else:
		OS.set_environment("GOBIN", had)
	if code[0] != 0:
		return "go install %s failed:\n%s" % [GD_PACKAGE, "\n".join(output)]
	return ""

## Fetches a URL: into the file at [param into], or else in memory, which is
## returned. An error is returned as a String.
func _fetch(url: String, into: String, status := "", size := 0) -> Variant:
	var request := HTTPRequest.new()
	request.download_file = into
	request.use_threads = true
	add_child(request)
	var err := request.request(url)
	if err != OK:
		request.queue_free()
		return "cannot reach " + url
	var done := [false]
	var response := []
	request.request_completed.connect(func(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray):
		response.append_array([result, code, body]) # a lambda has its own copy of a local, but not of what is in an array
		done[0] = true)
	while not done[0]:
		if status != "":
			progressed.emit(status, float(request.get_downloaded_bytes()) / size if size > 0 else -1.0)
		await get_tree().process_frame
	request.queue_free()
	if response[0] != HTTPRequest.RESULT_SUCCESS or response[1] != 200:
		if into != "":
			DirAccess.remove_absolute(into)
		return "cannot download %s (HTTP %d)" % [url, response[1]]
	if into != "":
		return ""
	return response[2]

## Removes a directory and everything in it.
static func _remove(path: String) -> void:
	if not DirAccess.dir_exists_absolute(path):
		return
	for name in DirAccess.get_directories_at(path):
		_remove(path.path_join(name))
	for name in DirAccess.get_files_at(path):
		DirAccess.remove_absolute(path.path_join(name))
	DirAccess.remove_absolute(path)
