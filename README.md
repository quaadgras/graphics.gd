# graphics.gd for the Godot editor

This branch is the [graphics.gd](https://graphics.gd) addon, as it is published to the
[Godot Asset Library](https://godotengine.org/asset-library/asset). It adds
[Go](https://go.dev) to a Godot project: enable it, and it installs what is needed to
build Go code for the project, where `.go` files are attached to nodes as scripts.

## Installing

Install *graphics.gd* from the AssetLib tab of the editor (or copy `addons/graphics.gd`
into the project), then enable it under **Project → Project Settings → Plugins**.

The first time it is enabled, the plugin asks before it installs anything, then:

1. Downloads the Go toolchain from [go.dev](https://go.dev/dl/), unless the machine has
   a suitable one already. The download is checked against the sha256 that go.dev
   publishes for it.
2. Builds the `gd` command (`go install graphics.gd/cmd/gd@release`), which builds the
   project's Go code and exports the project to every platform.

Both go into `~/gd` (or `$GDPATH`), which is where `gd` keeps the rest of its tools:
nothing is installed in the project. **Project → Tools → Install graphics.gd (Go)...**
runs the install again.

No other program is needed for this, the plugin reads Go's `.tar.gz` and `.zip`
archives itself.

## Writing Go in a Godot project

The Go module is the Godot project: `go.mod` is beside `project.godot`, and the Go
files sit among the scenes and assets. A Go file that declares a class, written as an
extension class is, is a script that can be attached to nodes:

```go
// player.go
package main

import (
	"graphics.gd/classdb/CharacterBody2D"
	"graphics.gd/variant/Float"
)

type Player struct {
	CharacterBody2D.Extension[Player]

	Speed Float.X // a property: edited in the inspector, saved with the scene
}

func (p *Player) Ready()                {}
func (p *Player) Process(delta Float.X) {}
```

That is all there is to write. Running `gd` in the project directory builds the Go
code (and creates `go.mod`, if there is none), `gd run` runs the project and `gd build`
exports it. As it builds, `gd` generates what registers each script with the engine
and, for a project with no `main` function of its own, the one that starts the engine:
neither is stored in the project. A file that declares several classes is the script
of the one named after it (`player.go`, `Player`), and a class that the project
registers itself, with `classdb.Register` or `Script.Register`, is left to it.

While the editor that `gd` opened is running, saving a `.go` file builds it again and
the nodes that have the script run the new code, in the editor and in a project that
is playing, with the values of the script's properties as they were. What a script
kept in fields that are not properties starts over, and `Ready` is not called again.

The project's `go.mod` says which graphics.gd it is built with, and `gd` is a tool of
the module (a `tool graphics.gd/cmd/gd` line, which `gd` adds): whichever `gd` is
installed runs the one of that version, so updating graphics.gd in `go.mod`
(`go get graphics.gd@release`) updates `gd` with it, for that project alone.

Since the generated files are only there for `gd`, the `go` command on its own does not build
a project that relies on them. See [the guide](https://the.graphics.gd/guide) for the
rest of graphics.gd.

## What is in this branch

```
addons/graphics.gd/
  plugin.cfg      the addon's manifest
  plugin.gd       the EditorPlugin: asks, shows progress, adds the Tools menu item
  installer.gd    finds or installs Go and gd
  archive.gd      extracts .tar.gz and .zip archives
```

The addon is GDScript, with no binaries, and it is developed here. This is an
**orphan** branch, which shares no history with `release`: the Asset Library pins a
commit and installs the `addons` directory of its archive, so the branch is laid out
as a project is, and neither the source branches nor `go get graphics.gd` carry it.
