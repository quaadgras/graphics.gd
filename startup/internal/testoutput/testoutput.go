//go:build linux

// Package testoutput captures what a test binary prints, for a process whose
// stdout and stderr lead nowhere (an android app). It is apart from startup,
// and builds for any linux, so that it can be tested without a device.
package testoutput

import (
	"bufio"
	"os"
	"syscall"
)

// original holds the files that os.Stdout and os.Stderr were. Unreferenced,
// their finalizers would close descriptors 1 and 2, and whatever the process
// opened next would become descriptor 2, which println and the runtime's
// crash output write to on every platform.
var original [2]*os.File

// Redirect passes each line written to os.Stdout, os.Stderr or file
// descriptor 1 to print, which may use println. Descriptor 2 is left as it
// is: as println writes to it, a print that uses println would otherwise
// feed each line back to itself.
func Redirect(print func(line string)) error {
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	original = [2]*os.File{os.Stdout, os.Stderr}
	// arm64 linux has no dup2 syscall, Dup3 covers both arches.
	_ = syscall.Dup3(int(w.Fd()), 1, 0)
	os.Stdout = w
	os.Stderr = w

	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			print(sc.Text())
		}
	}()
	return nil
}
