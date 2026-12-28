//go:build cpp

// This file is a part of the tests of internal, for the cpp build, where the
// engine is in the test's program:
//
//	go get github.com/splizard/godot
//	go test -tags cpp -overlay internal/testdata/cpp/overlay.json ./internal
//
// It is here, and put in its place by the overlay, as go mod tidy looks at the
// tests of what a project imports, whatever their tags are: each project that
// uses graphics.gd would download the source of Godot for it.
package gd_test

import (
	"os"
	"testing"

	_ "github.com/splizard/godot" // the engine
	"graphics.gd/startup"
)

// TestMain has the engine run on the main goroutine, which it is started on,
// and the tests on another, as they are elsewhere.
func TestMain(m *testing.M) {
	startup.LoadingScene()
	go func() { os.Exit(m.Run()) }()
	startup.Scene()
}
