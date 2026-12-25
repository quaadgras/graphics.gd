package main

import (
	"graphics.gd/classdb"
	"graphics.gd/classdb/Node2D"
	"graphics.gd/variant/Float"
)

// Mover is a script: no more than a file in the project, that is attached to
// a node.
type Mover struct {
	Node2D.Extension[Mover]
	classdb.Tool

	Speed Float.X
	moved int
}

func (m *Mover) Process(dt Float.X) { m.moved++ }

func (m *Mover) Moved() int { return m.moved }
