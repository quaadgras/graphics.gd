//go:build !generate

package gd_test

import (
	"testing"
	"unsafe"

	"graphics.gd/classdb"
	"graphics.gd/classdb/AudioEffectInstance"
	"graphics.gd/classdb/Resource"
	"graphics.gd/gdunsafe"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
	"graphics.gd/internal/gdextension"
	"graphics.gd/internal/pointers"
	"graphics.gd/internal/threadcheck"

	_ "graphics.gd/startup"
)

//go:linkname keep_reachable_instances_alive graphics.gd/classdb.keep_reachable_instances_alive
func keep_reachable_instances_alive()

func init() {
	classdb.Register[Converter]()
	classdb.Register[CustomConverterObject]()
	classdb.Register[CustomStringSignals]()
	classdb.Register[CustomSignal]()
}

func TestThreadCheck(t *testing.T) {
	runOnMain(t, func(t testing.TB) {
		if !threadcheck.Main() {
			t.Fail()
		}
		// Code running in an engine callback is frame-aligned on every
		// platform (native: the main thread; wasm: the frame goroutine).
		if !threadcheck.FrameTemporaries() {
			t.Error("expected frame-temporaries inside an engine callback")
		}
	})
	// A free-running goroutine is never frame-aligned: its wrappers must be
	// anchored, or the per-frame collection would free them mid-use.
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if threadcheck.FrameTemporaries() {
			t.Error("expected no frame-temporaries on a goroutine")
		}
	}()
	<-finished
}

func TestGetGodotVersion(t *testing.T) {
	if gdextension.Host.Version.Major() != 4 {
		t.Fail()
	}
	if gdextension.Host.Version.Major() < 3 {
		t.Fail()
	}
	if gdcast.StringWord(gdunsafe.Version()) == (gdextension.String{}) {
		t.Fail()
	}
}

func TestUtilities(t *testing.T) {
	id := Resource.AllocateID()
	if id != Resource.AllocateID()-1 {
		t.Fatal("Resource.AllocateID did not return the expected value")
	}
}

func TestNativeStructSize(t *testing.T) {
	for name, expectation := range map[string]uintptr{
		"ObjectID":                                unsafe.Sizeof(gd.ObjectID(0)),
		"AudioFrame":                              unsafe.Sizeof(AudioEffectInstance.AudioFrame{}),
		"ScriptLanguageExtensionProfilingInfo":    unsafe.Sizeof(gd.ScriptLanguageExtensionProfilingInfo{}),
		"Glyph":                                   unsafe.Sizeof(gd.Glyph{}),
		"CaretInfo":                               unsafe.Sizeof(gd.CaretInfo{}),
		"PhysicsServer2DExtensionRayResult":       unsafe.Sizeof(gd.PhysicsServer2DExtensionRayResult{}),
		"PhysicsServer2DExtensionShapeResult":     unsafe.Sizeof(gd.PhysicsServer2DExtensionShapeResult{}),
		"PhysicsServer2DExtensionShapeRestInfo":   unsafe.Sizeof(gd.PhysicsServer2DExtensionShapeRestInfo{}),
		"PhysicsServer2DExtensionMotionResult":    unsafe.Sizeof(gd.PhysicsServer2DExtensionMotionResult{}),
		"PhysicsServer3DExtensionRayResult":       unsafe.Sizeof(gd.PhysicsServer3DExtensionRayResult{}),
		"PhysicsServer3DExtensionShapeResult":     unsafe.Sizeof(gd.PhysicsServer3DExtensionShapeResult{}),
		"PhysicsServer3DExtensionShapeRestInfo":   unsafe.Sizeof(gd.PhysicsServer3DExtensionShapeRestInfo{}),
		"PhysicsServer3DExtensionMotionCollision": unsafe.Sizeof(gd.PhysicsServer3DExtensionMotionCollision{}),
		"PhysicsServer3DExtensionMotionResult":    unsafe.Sizeof(gd.PhysicsServer3DExtensionMotionResult{}),
	} {
		if size := gdunsafe.Sizeof(gdcast.StringName(pointers.Get(gd.NewStringName(name)))); uintptr(size) != expectation {
			t.Fatalf("Our size of %v is %v, but Godot's is %v", name, expectation, size)
		}
	}
}

func TestLog(t *testing.T) {
	gdunsafe.Log(gdunsafe.LogError, "This is a test error message", "go", "gd_test.TestLog", "gd_test.go", int(42), true)
	gdunsafe.Log(gdunsafe.LogWarning, "This is a test warning message", "go", "gd_test.TestLog", "gd_test.go", int(43), true)
}
