package gd_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"graphics.gd/classdb"
	"graphics.gd/classdb/NavigationMesh"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/PhysicsDirectBodyState2D"
	"graphics.gd/classdb/PhysicsDirectBodyState3D"
	"graphics.gd/classdb/PhysicsServer2D"
	"graphics.gd/classdb/PhysicsServer3D"
	"graphics.gd/classdb/SceneTree"
	"graphics.gd/variant/Callable"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Object"
	"graphics.gd/variant/RID"
)

// TestGoroutineDefer changes something on a goroutine, which then defers a function
// that is to find it changed, while other goroutines make calls of their own.
func TestGoroutineDefer(t *testing.T) {
	for name, others := range map[string]int{"alone": 0, "among others": 4} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "js" && others > 0 {
				t.Skip("goroutines that are always busy leave the engine no time on its only thread")
			}
			var stop atomic.Bool
			var wg sync.WaitGroup
			for range others {
				wg.Go(func() {
					mesh := NavigationMesh.New()
					for !stop.Load() {
						mesh.SetCellSize(0.25)
						runtime.Gosched()
					}
				})
			}
			const times = 200
			stale := 0
			for range times {
				mesh := NavigationMesh.New()
				found := make(chan Float.X)
				mesh.SetCellSize(0.5)
				Callable.Defer(Callable.New(func() { found <- mesh.CellSize() }))
				if <-found != 0.5 {
					stale++
				}
			}
			stop.Store(true)
			wg.Wait()
			if stale > 0 {
				t.Errorf("%d of %d deferred functions found the value of before", stale, times)
			}
		})
	}
}

// GoroutineOrderNode calls a function as it is processed.
type GoroutineOrderNode struct {
	Node.Extension[GoroutineOrderNode]

	process func()
}

func (n *GoroutineOrderNode) Process(delta Float.X) {
	if n.process != nil {
		n.process()
	}
}

var registerGoroutineOrderNode sync.Once

// TestGoroutineCallBetweenFrames has a goroutine change something while a node is
// processed. The nodes after it are in the same frame, and are not to see that.
func TestGoroutineCallBetweenFrames(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("goroutines are all on the main thread")
	}
	registerGoroutineOrderNode.Do(func() { classdb.Register[GoroutineOrderNode]() })
	mesh := NavigationMesh.New()
	mesh.SetCellSize(0.25)
	var first, second *GoroutineOrderNode
	var seen []Float.X
	done := make(chan struct{})
	runOnMain(t, func(t testing.TB) {
		first, second = new(GoroutineOrderNode), new(GoroutineOrderNode)
		first.process = func() {
			first.process = nil
			called := make(chan struct{})
			go func() {
				mesh.SetCellSize(0.5)
				close(called)
			}()
			<-called
			second.process = func() {
				if seen = append(seen, mesh.CellSize()); len(seen) == 2 {
					second.process = nil
					close(done)
				}
			}
		}
		SceneTree.Add(first)
		SceneTree.Add(second)
	})
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the nodes were not processed")
	}
	runOnMain(t, func(t testing.TB) {
		Object.Free(first)
		Object.Free(second)
	})
	if seen[0] != 0.25 || seen[1] != 0.5 {
		t.Errorf("the next node found %v in the same frame and %v in the next, not 0.25 and 0.5", seen[0], seen[1])
	}
}

// TestGoroutineFreesSpace has a goroutine free a physics space while the engine goes
// through the bodies in it, which it crashed on.
func TestGoroutineFreesSpace(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("goroutines are all on the main thread")
	}
	for range 5 {
		var once2D, once3D sync.Once
		var freed sync.WaitGroup
		freed.Add(2)
		var bodies2D []RID.Body2D
		var bodies3D []RID.Body3D
		runOnMain(t, func(t testing.TB) {
			space2D, space3D := PhysicsServer2D.SpaceCreate(), PhysicsServer3D.SpaceCreate()
			PhysicsServer2D.SpaceSetActive(space2D, true)
			PhysicsServer3D.SpaceSetActive(space3D, true)
			during := func(once *sync.Once, free func()) {
				once.Do(func() {
					called := make(chan struct{})
					go func() {
						free()
						close(called)
						freed.Done()
					}()
					<-called
				})
			}
			for range 8 {
				body2D, body3D := PhysicsServer2D.BodyCreate(), PhysicsServer3D.BodyCreate()
				bodies2D, bodies3D = append(bodies2D, body2D), append(bodies3D, body3D)
				PhysicsServer2D.BodySetForceIntegrationCallback(body2D, func(PhysicsDirectBodyState2D.Instance, any) {
					during(&once2D, func() { PhysicsServer2D.FreeRid(RID.Any(space2D)) })
				}, nil)
				PhysicsServer3D.BodySetForceIntegrationCallback(body3D, func(PhysicsDirectBodyState3D.Instance, any) {
					during(&once3D, func() { PhysicsServer3D.FreeRid(RID.Any(space3D)) })
				}, nil)
				PhysicsServer2D.BodySetSpace(body2D, space2D)
				PhysicsServer3D.BodySetSpace(body3D, space3D)
			}
		})
		freed.Wait()
		neighbourFrames(func(frame int) bool { return frame < 3 })
		runOnMain(t, func(t testing.TB) {
			for i := range bodies2D {
				PhysicsServer2D.FreeRid(RID.Any(bodies2D[i]))
				PhysicsServer3D.FreeRid(RID.Any(bodies3D[i]))
			}
		})
	}
}
