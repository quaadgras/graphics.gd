package gd_test

import (
	"testing"

	"graphics.gd/classdb"
	"graphics.gd/classdb/GDScript"
	"graphics.gd/classdb/ShaderMaterial"
	"graphics.gd/classdb/Sky"
	"graphics.gd/variant/Object"
)

func init() { classdb.Register[returnedMaterial]() }

type returnedMaterial struct {
	ShaderMaterial.Extension[returnedMaterial]

	Clouds int
}

// The engine takes a reference to a resource as it returns it, and tells the
// extension that a resource is of when that is the second one: a getter that
// returns a resource has to be called in a way that the engine can call Go in.
func TestReturnedGoResource(t *testing.T) {
	runOnMain(t, func(t testing.TB) {

		script := GDScript.New().AsScript()
		script.SetSourceCode(`
extends Object
func assign(sky, i):
	var material = ClassDB.instantiate("returnedMaterial")
	material.clouds = i
	sky.sky_material = material
`)
		if err := script.Reload(); err != nil {
			t.Fatal(err)
		}
		assigner := Object.New()
		defer Object.Free(assigner)
		assigner.SetScript(script)
		sky := Sky.New()
		for i := range 20 {
			// made by the engine, as one in a scene is, which is what holds it.
			Object.Call(assigner, "assign", sky, i)
			got, ok := Object.As[*returnedMaterial](sky.SkyMaterial())
			if !ok || got.Clouds != i {
				t.Fatalf("got %v back, not the material that was set", got)
			}
		}
	})
}
