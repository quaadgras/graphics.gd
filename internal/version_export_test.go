//go:build !generate

package gd

import (
	_ "unsafe" // for go:linkname

	gdunsafe "graphics.gd"
)

// The engine's version, which gdunsafe does not export, for the tests.

//go:linkname VersionMajor graphics%2egd.versionMajor
func VersionMajor() uint32

//go:linkname VersionMinor graphics%2egd.versionMinor
func VersionMinor() uint32

//go:linkname VersionPatch graphics%2egd.versionPatch
func VersionPatch() uint32

//go:linkname VersionHex graphics%2egd.versionHex
func VersionHex() uint32

//go:linkname VersionTimestamp graphics%2egd.versionTimestamp
func VersionTimestamp() uint64

//go:linkname Version graphics%2egd.version
func Version() gdunsafe.String

//go:linkname VersionStatus graphics%2egd.versionStatus
func VersionStatus() gdunsafe.String

//go:linkname VersionBuild graphics%2egd.versionBuild
func VersionBuild() gdunsafe.String

//go:linkname VersionHash graphics%2egd.versionHash
func VersionHash() gdunsafe.String
