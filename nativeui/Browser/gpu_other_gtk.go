//go:build (freebsd || netbsd || openbsd || dragonfly) && cgo

package Browser

import (
	"graphics.gd/classdb/InputEvent"
	"graphics.gd/variant/Vector2"
)

// The BSDs draw offscreen views in memory, without the Browser's
// compositor (see wl_gtk.go).

func startCompositor() {}
func tickCompositor()  {}

type compView struct{ cid int }

func (v *compView) composited() bool { return false }
func (v *compView) layers() ([]drawnLayer, float64, float64, bool) {
	return nil, 0, 0, false
}
func (v *compView) configure(w, h int)                                   {}
func (v *compView) shown(on bool)                                        {}
func (v *compView) wlFocus(in bool)                                      {}
func (v *compView) wlLeave()                                             {}
func (v *compView) wlInput(event InputEvent.Instance, s Vector2.XY) bool { return false }
func (v *compView) closeLayers()                                         {}

// Nor do they run a browser of the Chromium family: they need WebKitGTK.

func useChrome() bool {
	if !cTried {
		cTried = true
		cErr = cInit()
	}
	return false
}
func chromeActive() bool { return false }
func chromeService()     {}
func openChrome(report func(event), names []string) (view, error) {
	return nil, errUnavailable
}
