package Startup

import (
	"graphics.gd/gdunsafe"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdcast"
)

func init() {
	gd.LinkStartup = func() {
		sname = gdunsafe.UTF8.Intern("GodotInstance")
		otype = gdunsafe.Class(sname).Tag()
		gd.LinkMethods(gdcast.StringNameWord(sname), &methods, false)
	}
}
