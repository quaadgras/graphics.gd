//go:build !generate

package gd

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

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
		EngineLog(0, fmt.Sprint(err, "\n", string(debug.Stack())), "", "gdextension.recovery", "err.go", 18, true)
	} else {
		name, file, line := "", "", 0
		var buf [10]uintptr
		for i := range runtime.Callers(0, buf[:]) {
			pc := buf[i]
			if pc == 0 {
				break
			}
			fn := runtime.FuncForPC(pc)
			name = fn.Name()
			if strings.HasPrefix(name, "runtime.") || strings.HasPrefix(name, "graphics.gd") {
				continue
			}
			file, line = fn.FileLine(pc)
			break
		}
		EngineLog(0, fmt.Sprint(err), "", name, file, line, true)
	}
}
