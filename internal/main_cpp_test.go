//go:build cpp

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
