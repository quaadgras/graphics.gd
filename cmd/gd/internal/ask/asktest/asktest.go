//go:build linux

// Package asktest is a person at a terminal, for tests.
package asktest

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Terminal is one that is read and typed at by a test.
type Terminal struct {
	Side *os.File // of the program that is at it.

	t    testing.TB
	keys *os.File

	mu    sync.Mutex
	all   strings.Builder
	read  int // how much of all was expected already.
	ended bool
}

// New opens a terminal.
func New(t testing.TB) *Terminal {
	t.Helper()
	keys, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip("there are no terminals here: ", err)
	}
	if err := unix.IoctlSetPointerInt(int(keys.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(int(keys.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	side, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	term := &Terminal{Side: side, t: t, keys: keys}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := keys.Read(buf)
			term.mu.Lock()
			term.all.WriteString(strings.ReplaceAll(string(buf[:n]), "\r\n", "\n"))
			term.ended = err != nil
			term.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { side.Close(); keys.Close() })
	return term
}

// Screen returns all that was ever shown.
func (term *Terminal) Screen() string {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.all.String()
}

// Expect waits until a text is shown, after the one that was expected before it.
func (term *Terminal) Expect(text string) {
	term.t.Helper()
	for until := time.Now().Add(30 * time.Second); ; time.Sleep(time.Millisecond) {
		term.mu.Lock()
		all, ended := term.all.String(), term.ended
		at := strings.Index(all[term.read:], text)
		if at >= 0 {
			term.read += at + len(text)
		}
		term.mu.Unlock()
		if at >= 0 {
			return
		}
		if ended || time.Now().After(until) {
			term.t.Fatalf("%q was not shown. The screen is\n%s", text, all)
		}
	}
}

// Type types a line, once a text that asks for it is shown.
func (term *Terminal) Type(after, line string) {
	term.t.Helper()
	term.Expect(after)
	term.Press(line + "\n")
}

// Hidden types a line that is not to be shown, which it waits for: what is typed before
// the terminal hides it would be.
func (term *Terminal) Hidden(after, line string) {
	term.t.Helper()
	term.Expect(after)
	for range 5000 {
		state, err := unix.IoctlGetTermios(int(term.keys.Fd()), unix.TCGETS)
		if err != nil {
			term.t.Fatal(err)
		}
		if state.Lflag&unix.ECHO == 0 {
			term.Press(line + "\n")
			return
		}
		time.Sleep(time.Millisecond)
	}
	term.t.Fatalf("what is typed after %q is shown", after)
}

// Press presses keys.
func (term *Terminal) Press(keys string) {
	term.t.Helper()
	if _, err := term.keys.WriteString(keys); err != nil {
		term.t.Fatal(err)
	}
}

// Shown reports whether the terminal shows what is typed.
func (term *Terminal) Shown() bool {
	state, err := unix.IoctlGetTermios(int(term.keys.Fd()), unix.TCGETS)
	return err == nil && state.Lflag&unix.ECHO != 0
}
