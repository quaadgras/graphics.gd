@tool
extends RefCounted
## Extracts the archives that Go is distributed in, with nothing but the
## engine: a .tar.gz (Linux, macOS) is decompressed and read as it streams
## from the file, a .zip (Windows) is read with ZIPReader. Neither needs a
## tar or unzip program on the machine.

const BLOCK := 512
const CHUNK := 1 << 16

## Extracts the archive at [param path] into the directory [param into],
## and returns an empty string, or what went wrong. [param progress] is
## called with the fraction of the archive that has been read.
static func extract(path: String, into: String, progress := Callable()) -> String:
	if path.ends_with(".zip"):
		return _unzip(path, into, progress)
	if path.ends_with(".tar.gz") or path.ends_with(".tgz"):
		return _untar_gz(path, into, progress)
	return "unsupported archive: " + path.get_file()

## Returns where a name in an archive goes below [param into], or an empty
## string for a name that would leave it.
static func _target(into: String, name: String) -> String:
	name = name.replace("\\", "/")
	if name.is_absolute_path() or name.begins_with("/"):
		return ""
	for part in name.split("/"):
		if part == "..":
			return ""
	return into.path_join(name)

## A .zip is read from its directory (at the end of the file) and each file
## inflated as it streams: ZIPReader looks every file up from the start of
## the archive, which takes minutes for the thousands of files of Go.
static func _unzip(path: String, into: String, progress: Callable) -> String:
	var archive := FileAccess.open(path, FileAccess.READ)
	if archive == null:
		return "cannot open " + path
	var total := archive.get_length()
	# the end record is the last thing in the file, but for a comment.
	var tail_size := mini(total, 65536 + 22)
	archive.seek(total - tail_size)
	var tail := archive.get_buffer(tail_size)
	var end := tail_size - 22
	while end >= 0 and tail.decode_u32(end) != 0x06054b50:
		end -= 1
	if end < 0:
		return "not a zip archive"
	var count := tail.decode_u16(end + 10)
	var directory_size := tail.decode_u32(end + 12)
	var directory_offset := tail.decode_u32(end + 16)
	if count == 0xffff or directory_offset == 0xffffffff:
		return "zip64 archives are not supported"
	archive.seek(directory_offset)
	var directory := archive.get_buffer(directory_size)
	var at := 0
	for i in count:
		if at + 46 > directory.size() or directory.decode_u32(at) != 0x02014b50:
			return "corrupt zip directory"
		var method := directory.decode_u16(at + 10)
		var compressed := directory.decode_u32(at + 20)
		var size := directory.decode_u32(at + 24)
		var name_length := directory.decode_u16(at + 28)
		var skip := directory.decode_u16(at + 30) + directory.decode_u16(at + 32)
		var made_by := directory.decode_u16(at + 4) >> 8
		var mode := directory.decode_u32(at + 38) >> 16
		var offset := directory.decode_u32(at + 42)
		var name := directory.slice(at + 46, at + 46 + name_length).get_string_from_utf8()
		at += 46 + name_length + skip
		var target := _target(into, name)
		if target == "":
			return "refusing to extract " + name
		if name.ends_with("/"):
			DirAccess.make_dir_recursive_absolute(target)
			continue
		archive.seek(offset)
		var local := archive.get_buffer(30)
		if local.size() < 30 or local.decode_u32(0) != 0x04034b50:
			return "corrupt zip entry " + name
		archive.seek(offset + 30 + local.decode_u16(26) + local.decode_u16(28))
		DirAccess.make_dir_recursive_absolute(target.get_base_dir())
		var file := FileAccess.open(target, FileAccess.WRITE)
		if file == null:
			return "cannot write " + target
		var err := ""
		match method:
			0:
				var left := compressed
				while left > 0:
					var data := archive.get_buffer(mini(left, CHUNK))
					if data.is_empty():
						err = "archive ends early"
						break
					file.store_buffer(data)
					left -= data.size()
			8:
				err = _inflate(archive, compressed, size, file)
			_:
				err = "unsupported compression"
		file.close()
		if err != "":
			return err + ": " + name
		if made_by == 3 and mode & 73: # from unix, with any of the execute bits
			FileAccess.set_unix_permissions(target, mode & 511)
		if progress.is_valid() and i % 64 == 0:
			progress.call(float(i) / count)
	return ""

## Inflates [param compressed] bytes of the archive into the file. A zip
## holds deflated data bare, the engine inflates it with a zlib header in
## front: the header is given to it first, and the checksum that would end
## the stream is never asked for, as the size of the file is known.
static func _inflate(archive: FileAccess, compressed: int, size: int, file: FileAccess) -> String:
	var zlib := StreamPeerGZIP.new()
	if zlib.start_decompression(true, CHUNK * 4) != OK:
		return "cannot start decompression"
	zlib.put_partial_data(PackedByteArray([0x78, 0x01]))
	var written := 0
	var left := compressed
	while written < size:
		var data := archive.get_buffer(mini(left, CHUNK))
		if data.is_empty():
			return "archive ends early"
		left -= data.size()
		var sent := 0
		while sent < data.size():
			var result := zlib.put_partial_data(data.slice(sent))
			if result[0] != OK:
				return "corrupt data"
			sent += result[1]
			while zlib.get_available_bytes() > 0:
				var out := zlib.get_partial_data(zlib.get_available_bytes())
				if out[0] != OK:
					return "corrupt data"
				file.store_buffer(out[1])
				written += out[1].size()
	if written != size:
		return "wrong size"
	return ""

static func _untar_gz(path: String, into: String, progress: Callable) -> String:
	var archive := FileAccess.open(path, FileAccess.READ)
	if archive == null:
		return "cannot open " + path
	var total := archive.get_length()
	var gzip := StreamPeerGZIP.new()
	if gzip.start_decompression(false, CHUNK * 4) != OK:
		return "cannot start decompression"
	var tar := Untar.new(into)
	while archive.get_position() < total:
		var compressed := archive.get_buffer(CHUNK)
		var sent := 0
		while sent < compressed.size():
			var result := gzip.put_partial_data(compressed.slice(sent))
			if result[0] != OK:
				return "corrupt archive"
			sent += result[1]
			var err := _drain(gzip, tar)
			if err != "":
				return err
		if progress.is_valid():
			progress.call(float(archive.get_position()) / total)
	return tar.finish()

static func _drain(gzip: StreamPeerGZIP, tar: Untar) -> String:
	while gzip.get_available_bytes() > 0:
		var result := gzip.get_partial_data(gzip.get_available_bytes())
		if result[0] != OK:
			return "corrupt archive"
		var err := tar.write(result[1])
		if err != "":
			return err
	return ""

## Untar takes a tar archive a piece at a time, and writes what is in it.
class Untar:
	var into: String
	var pending := PackedByteArray() # what has yet to be made sense of
	var file: FileAccess # the file being written, if any
	var remaining := 0 # bytes of the current entry left to read
	var padding := 0 # bytes to skip after them
	var keep := PackedByteArray() # the current entry, if it is one to read (a long name)
	var keeping := 0 # the type of entry being kept
	var long_name := "" # the name of the next entry, if it was too long for a header
	var mode := 0
	var target := ""
	var ended := false

	## The fields of a tar header that are numbers are octal digits, ended by a
	## space or a NUL.
	static func _octal(header: PackedByteArray, from: int, length: int) -> int:
		var n := 0
		for i in range(from, from + length):
			var c := header[i]
			if c < 48 or c > 55:
				if n == 0 and c == 32:
					continue
				break
			n = n * 8 + (c - 48)
		return n

	static func _text(header: PackedByteArray, from: int, length: int) -> String:
		var end := from
		while end < from + length and header[end] != 0:
			end += 1
		return header.slice(from, end).get_string_from_utf8()

	func _init(directory: String) -> void:
		into = directory

	func write(data: PackedByteArray) -> String:
		var at := 0
		if not pending.is_empty():
			pending.append_array(data)
			data = pending
			pending = PackedByteArray()
		while at < data.size() and not ended:
			if remaining > 0:
				var n := mini(remaining, data.size() - at)
				if file != null:
					file.store_buffer(data.slice(at, at + n))
				elif keeping != 0:
					keep.append_array(data.slice(at, at + n))
				at += n
				remaining -= n
				if remaining == 0:
					_close()
				continue
			if padding > 0:
				var n := mini(padding, data.size() - at)
				at += n
				padding -= n
				continue
			if data.size() - at < BLOCK:
				break
			var err := _header(data.slice(at, at + BLOCK))
			at += BLOCK
			if err != "":
				return err
		if at < data.size() and not ended:
			pending = data.slice(at)
		return ""

	func finish() -> String:
		if file != null or remaining > 0:
			return "archive ends early"
		return ""

	func _close() -> void:
		if file != null:
			file.close()
			file = null
			if mode & 73: # any of the execute bits
				FileAccess.set_unix_permissions(target, mode & 511)
		elif keeping == 76: # L, the name of the next entry
			long_name = _text(keep, 0, keep.size())
		elif keeping == 120: # x, records of "length key=value\n" about the next entry
			var records := keep.get_string_from_utf8()
			while records != "":
				var length := records.get_slice(" ", 0).to_int()
				if length <= 0:
					break
				# the length counts bytes, so cut the bytes
				var record := keep.slice(0, length).get_string_from_utf8()
				keep = keep.slice(length)
				records = keep.get_string_from_utf8()
				var pair := record.get_slice(" ", 1).strip_edges()
				if pair.begins_with("path="):
					long_name = pair.trim_prefix("path=")
		keep = PackedByteArray()
		keeping = 0

	func _header(header: PackedByteArray) -> String:
		var empty := true
		for i in BLOCK:
			if header[i] != 0:
				empty = false
				break
		if empty:
			ended = true # two empty blocks end an archive, nothing follows the first.
			return ""
		var name := _text(header, 0, 100)
		var prefix := _text(header, 345, 155)
		if _text(header, 257, 5) == "ustar" and prefix != "":
			name = prefix + "/" + name
		var size := _octal(header, 124, 12)
		var type := header[156]
		mode = _octal(header, 100, 8)
		remaining = size
		padding = (BLOCK - size % BLOCK) % BLOCK
		if type == 76 or type == 120: # L, x
			keeping = type
			if size == 0:
				_close()
			return ""
		if long_name != "":
			name = long_name
			long_name = ""
		target = archive_target(name)
		match type:
			0, 48: # a file
				if target == "":
					return "refusing to extract " + name
				DirAccess.make_dir_recursive_absolute(target.get_base_dir())
				file = FileAccess.open(target, FileAccess.WRITE)
				if file == null:
					return "cannot write " + target
				if size == 0:
					_close()
			53: # a directory
				if target == "":
					return "refusing to extract " + name
				DirAccess.make_dir_recursive_absolute(target)
			_:
				pass # links, devices and global headers: Go's archives have none that matter.
		return ""

	func archive_target(name: String) -> String:
		name = name.replace("\\", "/")
		if name.begins_with("/"):
			return ""
		for part in name.split("/"):
			if part == "..":
				return ""
		return into.path_join(name)
