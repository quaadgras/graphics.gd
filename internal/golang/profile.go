package golang

import (
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"graphics.gd/classdb/ScriptLanguageExtension"
	gd "graphics.gd/internal"
	"graphics.gd/internal/gdclass"
	"graphics.gd/variant/Array"
)

// The editor's profiler shows the time that is spent in each function of a
// script. For Go that is each call the engine makes of a script's method
// (Process, what a signal is connected to): the Go functions those call are
// not timed, which Go's own profiler is for.

// profiler has the time spent in the methods of scripts that the engine
// called, while the editor is profiling.
type profiler struct {
	sync.Mutex

	methods map[profiledMethod]*profile
	calls   []*call // those that are running, the innermost last
}

type profiledMethod struct {
	rtype reflect.Type
	name  string
}

// profile is of one method: how often it has been called and for how long,
// in the frame and since the profiling began.
type profile struct {
	signature gd.StringName // script::line::function, which the engine keeps a pointer to

	frame, whole struct{ calls, total, self uint64 } // times in microseconds
}

type call struct {
	start time.Time
	inner time.Duration // spent in the scripts' methods that it called
}

func (l *Language) ProfilingStart() {
	p := &l.profiler
	p.Lock()
	defer p.Unlock()
	for _, profile := range p.methods {
		profile.frame, profile.whole = struct{ calls, total, self uint64 }{}, struct{ calls, total, self uint64 }{}
	}
	if p.methods == nil {
		p.methods = make(map[profiledMethod]*profile)
	}
	gdclass.ScriptProfile = l.profile
}

func (l *Language) ProfilingStop() { gdclass.ScriptProfile = nil }

func (*Language) ProfilingSetSaveNativeCalls(enable bool) {}

// profile is called as the engine calls a method of a script.
func (l *Language) profile(rtype reflect.Type, method reflect.Method) func() {
	p := &l.profiler
	p.Lock()
	defer p.Unlock()
	running := &call{start: time.Now()}
	p.calls = append(p.calls, running)
	return func() {
		p.Lock()
		defer p.Unlock()
		elapsed := time.Since(running.start)
		if n := len(p.calls); n > 0 && p.calls[n-1] == running {
			if p.calls = p.calls[:n-1]; n > 1 {
				p.calls[n-2].inner += elapsed
			}
		}
		key := profiledMethod{rtype, method.Name}
		of, ok := p.methods[key]
		if !ok {
			of = &profile{signature: gd.NewStringName(l.signature(rtype, method))}
			p.methods[key] = of
		}
		total, self := uint64(elapsed.Microseconds()), uint64(max(elapsed-running.inner, 0).Microseconds())
		of.frame.calls, of.frame.total, of.frame.self = of.frame.calls+1, of.frame.total+total, of.frame.self+self
		of.whole.calls, of.whole.total, of.whole.self = of.whole.calls+1, of.whole.total+total, of.whole.self+self
	}
}

// signature returns how the editor's profiler knows a method: the script,
// the line of the method in it, and its name.
func (l *Language) signature(rtype reflect.Type, method reflect.Method) string {
	script, line := rtype.String(), 0
	for path, registered := range gdclass.Scripts {
		if registered == rtype {
			script = path
		}
	}
	if fn := runtime.FuncForPC(method.Func.Pointer()); fn != nil {
		if file, at := fn.FileLine(fn.Entry()); strings.HasSuffix(file, ".go") {
			line = at
		}
	}
	return script + "::" + strconv.Itoa(line) + "::" + rtype.Name() + "." + method.Name
}

func (l *Language) ProfilingGetAccumulatedData(info_array Array.Contains[ScriptLanguageExtension.ProfilingInfo]) int {
	return l.profiled(info_array, false)
}

func (l *Language) ProfilingGetFrameData(info_array Array.Contains[ScriptLanguageExtension.ProfilingInfo]) int {
	return l.profiled(info_array, true)
}

// profiled writes the profiles that there is room for, of the frame (which
// begins again) or of all the time since the profiling began.
func (l *Language) profiled(into Array.Contains[ScriptLanguageExtension.ProfilingInfo], frame bool) int {
	p := &l.profiler
	p.Lock()
	defer p.Unlock()
	count := 0
	for _, profile := range p.methods {
		times := profile.whole
		if frame {
			times, profile.frame = profile.frame, struct{ calls, total, self uint64 }{}
		}
		if times.calls == 0 || count >= into.Len() {
			continue
		}
		info := ScriptLanguageExtension.ProfilingInfo{CallCount: times.calls, TotalTime: times.total, SelfTime: times.self}
		info.SetSignature(profile.signature)
		into.SetIndex(count, info)
		count++
	}
	return count
}
