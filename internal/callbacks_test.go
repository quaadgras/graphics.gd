package gd_test

import (
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"graphics.gd/classdb/NavigationMesh"
	"graphics.gd/classdb/NavigationMeshSourceGeometryData3D"
	"graphics.gd/classdb/NavigationServer2D"
	"graphics.gd/classdb/NavigationServer2DManager"
	"graphics.gd/classdb/NavigationServer3D"
	"graphics.gd/classdb/NavigationServer3DManager"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/OpenXRAnchorTracker"
	"graphics.gd/classdb/OpenXRSpatialAnchorCapability"
	"graphics.gd/classdb/OpenXRSpatialEntityExtension"
	"graphics.gd/classdb/PhysicsDirectBodyState2D"
	"graphics.gd/classdb/PhysicsDirectBodyState3D"
	"graphics.gd/classdb/PhysicsServer2D"
	"graphics.gd/classdb/PhysicsServer3D"
	"graphics.gd/classdb/RenderDataExtension"
	"graphics.gd/classdb/RenderingServer"
	"graphics.gd/classdb/SceneTree"
	gd "graphics.gd/internal"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/RID"
)

// TestForceIntegrationCallback has the engine call a function for a body, that
// it gives the user data to only if there is any.
func TestForceIntegrationCallback(t *testing.T) {
	var mutex sync.Mutex
	got := make(map[string]string)
	note := func(name string, state bool, userdata any) {
		mutex.Lock()
		defer mutex.Unlock()
		got[name] = fmt.Sprint(state, " ", userdata)
	}
	space2D, space3D := PhysicsServer2D.SpaceCreate(), PhysicsServer3D.SpaceCreate()
	var bodies2D []RID.Body2D
	var bodies3D []RID.Body3D
	defer neighbourFrames(func(int) bool { // not while the engine calls the functions.
		for i := range bodies2D {
			PhysicsServer2D.FreeRid(RID.Any(bodies2D[i]))
			PhysicsServer3D.FreeRid(RID.Any(bodies3D[i]))
		}
		PhysicsServer2D.FreeRid(RID.Any(space2D))
		PhysicsServer3D.FreeRid(RID.Any(space3D))
		return false
	})
	PhysicsServer2D.SpaceSetActive(space2D, true)
	PhysicsServer3D.SpaceSetActive(space3D, true)
	want := make(map[string]string)
	for _, userdata := range []any{nil, "some"} {
		body2D, body3D := PhysicsServer2D.BodyCreate(), PhysicsServer3D.BodyCreate()
		bodies2D, bodies3D = append(bodies2D, body2D), append(bodies3D, body3D)
		name2D, name3D := fmt.Sprint("2D with ", userdata), fmt.Sprint("3D with ", userdata)
		want[name2D], want[name3D] = fmt.Sprint("true ", userdata), fmt.Sprint("true ", userdata)
		PhysicsServer2D.BodySetForceIntegrationCallback(body2D, func(state PhysicsDirectBodyState2D.Instance, userdata any) {
			note(name2D, state != PhysicsDirectBodyState2D.Nil, userdata)
		}, userdata)
		PhysicsServer3D.BodySetForceIntegrationCallback(body3D, func(state PhysicsDirectBodyState3D.Instance, userdata any) {
			note(name3D, state != PhysicsDirectBodyState3D.Nil, userdata)
		}, userdata)
		PhysicsServer2D.BodySetSpace(body2D, space2D)
		PhysicsServer3D.BodySetSpace(body3D, space3D)
	}
	for start := time.Now(); time.Since(start) < 5*time.Second; time.Sleep(10 * time.Millisecond) {
		mutex.Lock()
		done := len(got) == len(want)
		mutex.Unlock()
		if done {
			break
		}
	}
	mutex.Lock()
	defer mutex.Unlock()
	for name, want := range want {
		if got[name] != want {
			t.Errorf("%s: the function was called with %q, not %q", name, got[name], want)
		}
	}
}

// TestSourceGeometryParserCallback has the engine call a function for a node that
// a navigation mesh is made from.
func TestSourceGeometryParserCallback(t *testing.T) {
	mesh, data := NavigationMesh.New(), NavigationMeshSourceGeometryData3D.New()
	node := Node.New()
	var called int
	parser := NavigationServer3D.SourceGeometryParserCreate()
	defer NavigationServer3D.FreeRid(RID.Any(parser))
	NavigationServer3D.SourceGeometryParserSetCallback(parser, func(navigation_mesh NavigationMesh.Instance, source_geometry_data NavigationMeshSourceGeometryData3D.Instance, from Node.Instance) {
		if navigation_mesh.CellSize() == 0.5 && source_geometry_data != NavigationMeshSourceGeometryData3D.Nil && from.ID() == node.ID() {
			called++
		}
	})
	neighbourFrames(func(frame int) bool { // on the main thread, as it has to be.
		if frame == 0 {
			mesh.SetCellSize(0.5)
			SceneTree.Add(node)
			NavigationServer3D.ParseSourceGeometryData(mesh, data, node, nil)
			return true // it may still be to run, but not in the next frame.
		}
		Object.Free(node)
		return false
	})
	if called != 1 {
		t.Fatalf("the function was called %d times with what is parsed, not once", called)
	}
}

// TestCallbackSignatures gives functions of the types that methods ask for what the
// engine does, where it can't be made to in a test.
func TestCallbackSignatures(t *testing.T) {
	render_data := RenderDataExtension.New()
	defer Object.Free(render_data)
	var tracker OpenXRAnchorTracker.Instance
	if runtime.GOOS != "js" { // where the engine has no OpenXR.
		tracker = OpenXRAnchorTracker.New()
	}
	rid := RID.Any(PhysicsServer2D.SpaceCreate())
	defer PhysicsServer2D.FreeRid(rid)
	printable := func(arg any) string {
		if object, ok := arg.(Object.Any); ok {
			return fmt.Sprint(Object.Instance(object.AsObject()).ID())
		}
		return fmt.Sprint(arg)
	}
	for name, test := range map[string]struct {
		method any
		param  int
		args   []any
	}{
		"compositor_effect_set_callback":     {RenderingServer.CompositorEffectSetCallback, 2, []any{RenderingServer.CompositorEffectCallbackTypePostTransparent, render_data}},
		"NavigationServer2D register_server": {NavigationServer2DManager.RegisterServer, 1, nil},
		"NavigationServer3D register_server": {NavigationServer3DManager.RegisterServer, 1, nil},
		"create_persistence_context":         {OpenXRSpatialAnchorCapability.MoreArgs.CreatePersistenceContext, 2, []any{rid}},
		"persist_anchor":                     {OpenXRSpatialAnchorCapability.MoreArgs.PersistAnchor, 3, []any{tracker}},
		"unpersist_anchor":                   {OpenXRSpatialAnchorCapability.MoreArgs.UnpersistAnchor, 3, []any{tracker}},
		"create_spatial_context":             {OpenXRSpatialEntityExtension.MoreArgs.CreateSpatialContext, 3, []any{rid}},
		"discover_spatial_entities":          {OpenXRSpatialEntityExtension.MoreArgs.DiscoverSpatialEntities, 4, []any{rid}},
	} {
		t.Run(name, func(t *testing.T) {
			if len(test.args) > 0 && test.args[0] == any(OpenXRAnchorTracker.Nil) {
				t.Skip("there is no OpenXR")
			}
			ftype := reflect.TypeOf(test.method).In(test.param)
			var got []reflect.Value
			called := false
			fn := reflect.MakeFunc(ftype, func(args []reflect.Value) []reflect.Value {
				got, called = args, true
				results := make([]reflect.Value, ftype.NumOut())
				for i := range results {
					results[i] = reflect.Zero(ftype.Out(i))
				}
				return results
			})
			args := make([]gd.Variant, len(test.args))
			for i, arg := range test.args {
				args[i] = gd.NewVariant(arg)
			}
			gd.NewCallable(fn.Interface()).Call(args...)
			if !called {
				t.Fatalf("a %s is not called", ftype)
			}
			if len(got) != len(test.args) {
				t.Fatalf("a %s gets %d of the %d arguments", ftype, len(got), len(test.args))
			}
			for i, arg := range test.args {
				if got, want := printable(got[i].Interface()), printable(arg); got != want {
					t.Errorf("argument %d of a %s is %s, not %s", i, ftype, got, want)
				}
			}
		})
	}
	for _, test := range []struct {
		method any
		want   reflect.Type
	}{
		{NavigationServer2DManager.RegisterServer, reflect.TypeFor[NavigationServer2D.Instance]()},
		{NavigationServer3DManager.RegisterServer, reflect.TypeFor[NavigationServer3D.Instance]()},
	} {
		if ftype := reflect.TypeOf(test.method).In(1); ftype.NumOut() != 1 || ftype.Out(0) != test.want {
			t.Errorf("a %s does not return the server", ftype)
		}
	}
}
