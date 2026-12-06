package Script

import (
	"reflect"

	"graphics.gd/internal/gdclass"
)

// Register has the Go class T be what the script at path (res://player.go,
// the file that T is written in) runs. A node that the script is attached to
// has a T of its own, with the node as the class that T extends: T is written
// as an extension class is, but is not registered as one, so that it can be
// attached to nodes that exist already, in the editor or with Object.SetScript.
//
//	type Player struct {
//		CharacterBody2D.Extension[Player]
//
//		Speed Float.X // a property of the script
//	}
//
//	func (p *Player) Ready() {}
//
//	func init() { Script.Register[Player]("res://player.go") }
//
// Register is to be called before the engine starts, in an init function or
// before startup.LoadingScene.
func Register[T gdclass.Interface](path string) {
	gdclass.RegisterScript(path, reflect.TypeFor[T]())
}
