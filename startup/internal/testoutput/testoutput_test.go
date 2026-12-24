//go:build linux

package testoutput

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The redirection changes the whole process, so it is done in a child, which
// writes what it saw to the file named by this variable.
const childReport = "GD_TESTOUTPUT_CHILD"

func TestMain(m *testing.M) {
	if path := os.Getenv(childReport); path != "" {
		child(path)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// child is what an android test run does: print tests, collect garbage, open
// files, and forward each line with println, which writes to descriptor 2 on
// every platform.
func child(path string) {
	report, err := os.Create(path)
	if err != nil {
		os.Exit(1)
	}
	var mutex sync.Mutex
	seen := make(map[string]int)
	if err := Redirect(func(line string) {
		mutex.Lock()
		seen[line]++
		mutex.Unlock()
		println(line)
	}); err != nil {
		os.Exit(1)
	}
	fmt.Println("one")
	time.Sleep(100 * time.Millisecond) // for a line that goes round to do so.
	for range 3 {
		runtime.GC()
		time.Sleep(20 * time.Millisecond) // for the finalizers to run.
	}
	var pipe [2]int
	if err := syscall.Pipe2(pipe[:], syscall.O_CLOEXEC); err != nil {
		os.Exit(1)
	}
	if pipe[0] <= 2 || pipe[1] <= 2 {
		fmt.Fprintf(report, "a pipe opened later was given descriptors %v, which println writes to\n", pipe)
	}
	fmt.Println("two")
	fmt.Fprintln(os.Stderr, "three")
	syscall.Write(1, []byte("four\n"))
	time.Sleep(100 * time.Millisecond)
	mutex.Lock()
	for _, line := range []string{"one", "two", "three", "four"} {
		if n := seen[line]; n != 1 {
			fmt.Fprintf(report, "line %q was forwarded %d times, want 1\n", line, n)
		}
	}
	fmt.Fprintln(report, "finished")
}

// What the process opens later must not become descriptor 2, or println writes
// the test output into it, and a forwarded line must not be read again.
func TestRedirectSurvivesGarbageCollection(t *testing.T) {
	path := t.TempDir() + "/report"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), childReport+"="+path)
	if err := cmd.Run(); err != nil {
		t.Errorf("child: %v", err)
	}
	report, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(report)); got != "finished" {
		t.Error(got)
	}
}
