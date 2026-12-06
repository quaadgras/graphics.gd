//go:build !generate

package gd

import (
	"fmt"
	"os"
	"runtime/debug"

	gdunsafe "graphics.gd"
	"graphics.gd/internal/pointers"
)

// String returns a [String] from a standard UTF8 Go string.
func NewString(s string) String {
	return pointers.New[String](gdunsafe.UTF8.Decode(s))
}

// StringName returns a [StringName] from a standard UTF8 Go string.
func NewStringName(s string) StringName {
	return pointers.New[StringName](gdunsafe.UTF8.DecodeName(s))
}

var traceALL = os.Getenv("GOTRACEBACK") == "all" || os.Getenv("GOTRACEBACK") == "1"
var traceSystem = os.Getenv("GOTRACEBACK") == "system"
var traceCrash = os.Getenv("GOTRACEBACK") == "crash"

func Recover() {
	if !traceCrash {
		if err := recover(); err != nil {
			recovery(err)
		}
	}
}

func recovery(err any) {
	if traceALL || traceSystem {
		EngineLog(0, fmt.Sprint(err, "\n", string(debug.Stack())), "", "gd.recovery", "err.go", 18, true)
	} else {
		// a deferred call that recovers runs above what panicked.
		LogError(fmt.Sprint(err), UserFrames(0), true)
	}
}
