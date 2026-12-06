//go:build gd_project_dependencies

package main

// A project that has gd write its main function (see internal/project's
// GenerateScripts) imports these packages in files that are not stored in
// it, so go mod tidy would drop what they need from the project's go.mod:
// this file has it kept there, as what a tool of the module (gd) needs,
// which is worked out with every build tag on. It is never built.
import (
	_ "graphics.gd/classdb/Script"
	_ "graphics.gd/startup"
)
