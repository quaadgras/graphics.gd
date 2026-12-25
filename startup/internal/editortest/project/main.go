// Command editortest is the project that run_editor_tests.sh opens in the
// editor: a few of the kinds of class that projects have, and what has gone
// wrong with them there. The checks are the editor plugin's, in
// graphics/addons/editortest, which is not of the project's own language so
// that it stays as the project is reloaded.
package main

import (
	"graphics.gd/classdb"
	"graphics.gd/classdb/Button"
	"graphics.gd/classdb/CharacterBody2D"
	"graphics.gd/classdb/CurveTexture"
	"graphics.gd/classdb/EditorDock"
	"graphics.gd/classdb/EditorPlugin"
	"graphics.gd/classdb/Gradient"
	"graphics.gd/classdb/Label"
	"graphics.gd/classdb/Node2D"
	"graphics.gd/classdb/Node3D"
	"graphics.gd/classdb/Resource"
	"graphics.gd/classdb/StandardMaterial3D"
	"graphics.gd/classdb/VBoxContainer"
	"graphics.gd/startup"
	"graphics.gd/variant/Color"
	"graphics.gd/variant/Float"
	"graphics.gd/variant/Signal"
	"graphics.gd/variant/Vector2"
	"graphics.gd/variant/Vector3"
)

// Weapon is a resource, with a default that is another.
type Weapon struct {
	Resource.Extension[Weapon]

	Name   string
	Damage int
	Ramp   Gradient.Instance
}

func NewWeapon() *Weapon {
	return &Weapon{Name: "sword", Damage: 3, Ramp: Gradient.New()}
}

// Inventory has a default of a class of the project's own.
type Inventory struct {
	Resource.Extension[Inventory]

	Weapons []*Weapon
	Main    *Weapon
	Curve   CurveTexture.Instance
}

func NewInventory() *Inventory {
	return &Inventory{Main: NewWeapon(), Curve: CurveTexture.New()}
}

// Player does not run in the editor, which makes one all the same.
type Player struct {
	CharacterBody2D.Extension[Player]

	Speed Float.X
	Tint  Color.RGBA
	Bag   *Inventory

	Hurt Signal.Solo[int]

	Name Label.Instance
}

func NewPlayer() *Player {
	return &Player{Speed: 300, Tint: Color.RGBA{1, 0, 0, 1}, Bag: NewInventory()}
}

func (p *Player) PhysicsProcess(delta Float.X) { p.AsCharacterBody2D().MoveAndSlide() }

// Gauge runs in the editor, and makes nodes in its constructor.
type Gauge struct {
	Node2D.Extension[Gauge]
	classdb.Tool

	Value  Float.X
	Center Vector2.XY
	Names  []string
	Bag    *Inventory
	Label  Label.Instance
}

func NewGauge() *Gauge {
	box := VBoxContainer.New()
	button := Button.New()
	button.SetText("made in a constructor")
	box.AsNode().AddChild(button.AsNode())
	gauge := &Gauge{Value: 0.5}
	gauge.AsNode().AddChild(box.AsNode())
	return gauge
}

func (g *Gauge) Process(dt Float.X) {
	g.Label.SetText("found") // nil, if a reload loses the children.
	g.AsCanvasItem().QueueRedraw()
}

func (g *Gauge) Draw() {
	g.AsCanvasItem().DrawCircle(Vector2.New(40, 40), 30, Color.X11.Red)
}

type Spinner struct {
	Node3D.Extension[Spinner]
	classdb.Tool

	Axis     Vector3.XYZ
	Material StandardMaterial3D.Instance
}

func NewSpinner() *Spinner {
	return &Spinner{Axis: Vector3.New(0, 1, 0), Material: StandardMaterial3D.New()}
}

func (s *Spinner) Process(dt Float.X) { s.AsNode3D().Rotate(s.Axis, 0.01) }

// Plugin adds a dock to the editor, which goes when it does.
type Plugin struct {
	EditorPlugin.Extension[Plugin]

	dock EditorDock.Instance
}

func (p *Plugin) EnterTree() {
	p.dock = EditorDock.New()
	p.dock.SetTitle("Go")
	p.dock.AsNode().SetName("GoTestDock")
	p.dock.AsNode().AddChild(Label.New().AsNode())
	p.AsEditorPlugin().AddDock(p.dock)
}

func (p *Plugin) ExitTree() {
	p.AsEditorPlugin().RemoveDock(p.dock)
	p.dock.AsNode().QueueFree()
	p.dock = EditorDock.Nil
}

func main() {
	classdb.Register[Weapon](NewWeapon)
	classdb.Register[Inventory](NewInventory)
	classdb.Register[Player](NewPlayer)
	classdb.Register[Gauge](NewGauge)
	classdb.Register[Spinner](NewSpinner)
	classdb.Register[Plugin]()
	startup.Scene()
}
