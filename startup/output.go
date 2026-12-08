//go:build !wasip1 && !js && !android

package startup

import (
	"bufio"
	"io"
	"os"
	"slices"

	EngineClass "graphics.gd/classdb/Engine"
	gd "graphics.gd/internal"
)

// A project that an editor runs prints where the editor shows it. What Go
// writes to os.Stdout and os.Stderr goes to the process's own output, which
// the engine's print does too, as well as to the editor that debugs it: the
// editor's Output panel is all there is to read on a platform where the
// editor starts the project with no output of its own (macOS, where it is
// embedded in the editor's window). So os.Stdout and os.Stderr are pipes
// here, whose lines are printed with the engine's print and printerr, which
// write them to the process's output as before. What does not go through
// the two variables (the runtime's own panics and println) is written as it
// was.
func init() {
	gd.StartupFunctions = append(gd.StartupFunctions, func() {
		if !slices.Contains(os.Args, "--remote-debug") {
			return
		}
		os.Stdout = printed(os.Stdout, func(line string) { EngineClass.Println(line) })
		os.Stderr = printed(os.Stderr, func(line string) { EngineClass.Log(line) })
	})
}

// printed returns a file whose lines are passed to print, or the file given
// if there cannot be one.
func printed(file *os.File, print func(string)) *os.File {
	r, w, err := os.Pipe()
	if err != nil {
		return file
	}
	go func() {
		lines := bufio.NewReader(r)
		for {
			line, err := lines.ReadString('\n')
			if line != "" {
				if line[len(line)-1] == '\n' {
					line = line[:len(line)-1]
				}
				print(line)
			}
			if err != nil {
				if err != io.EOF {
					file.WriteString(err.Error() + "\n")
				}
				return
			}
		}
	}()
	return w
}
