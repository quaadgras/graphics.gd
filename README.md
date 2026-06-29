# graphics.gd — Godot Asset Library distribution branch

This is an **orphan** branch (it shares no history with `main`/`release`). It exists
only to hold the graphics.gd **Core addon** as published to the
[Godot Asset Library](https://godotengine.org/asset-library/asset).

## Why a separate branch
- The Core addon ships **precompiled per-platform baseline binaries**; keeping them
  here (not on the source branches) stops them bloating `main`/`release` history.
- The Asset Library pins a **commit**, and `archive/<commit>.zip` works for any
  branch — so the entry points at a commit on *this* branch, leaving the source
  branches' public archive, `git clone`, and `go get graphics.gd` fully intact.
- The tree is already `res://`-shaped: `addons/graphics.gd/` sits at the top level,
  so the Asset Library installs it straight to `res://addons/graphics.gd/`.

## Do not develop here
This branch is meant to be **generated from source by CI** on each release. Edit the
addon's source on the main branches; CI rebuilds the binaries, assembles
`addons/graphics.gd/`, and updates this branch. Then the Asset Library version is
pointed at the new commit.

## Layout (what installs into `res://addons/graphics.gd/`)

```
addons/graphics.gd/
  plugin.cfg                 addon manifest
  graphics.gd.gdextension    (added by CI) → the baseline runtime binaries
  bin/                       (added by CI) precompiled per-platform binaries
  …                          build-integration EditorPlugin (toolchain + Go-addon build/compose)
```
