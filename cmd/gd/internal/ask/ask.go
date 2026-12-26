// Package ask asks the person at the terminal.
package ask

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"
)

// Person is who is at the terminal.
type Person struct {
	in  *os.File
	out io.Writer
}

// ErrNobody is returned if there is no one to ask.
var ErrNobody = errors.New("there is no terminal to ask at")

// At returns who is at a terminal, or nil if it is not one.
func At(in *os.File, out io.Writer) *Person {
	if in == nil || !term.IsTerminal(int(in.Fd())) {
		return nil
	}
	return &Person{in, out}
}

// Say prints lines of text.
func (p *Person) Say(format string, args ...any) { fmt.Fprintf(p.out, format+"\n", args...) }

// Line asks for a line, and returns it without the spaces around it.
func (p *Person) Line(question string) (string, error) {
	if p == nil {
		return "", ErrNobody
	}
	fmt.Fprint(p.out, question)
	// (a byte at a time, as what follows it may be the answer to the next question.)
	var line []byte
	var c [1]byte
	for {
		n, err := p.in.Read(c[:])
		if n == 1 && c[0] == '\n' {
			return strings.TrimSpace(string(line)), nil
		}
		line = append(line, c[:n]...)
		if err != nil {
			fmt.Fprintln(p.out)
			return "", err
		}
	}
}

// Yes asks a question that is answered with yes or no, until it is. An empty answer is no
// if the question may be passed over.
func (p *Person) Yes(question string, optional bool) (bool, error) {
	choices := " [y/n] "
	if optional {
		choices = " [y/N] "
	}
	for {
		answer, err := p.Line(question + choices)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		case "":
			if optional {
				return false, nil
			}
		}
		p.Say("Please answer y or n.")
	}
}

// Secret asks for a line that is not shown as it is typed.
func (p *Person) Secret(question string) ([]byte, error) {
	if p == nil {
		return nil, ErrNobody
	}
	fd := int(p.in.Fd())
	was, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	fmt.Fprint(p.out, question)
	// (who presses control and C here would be left with a terminal that shows nothing.)
	stop, done := make(chan os.Signal, 1), make(chan struct{})
	signal.Notify(stop, os.Interrupt)
	go func() {
		select {
		case <-stop:
			term.Restore(fd, was)
			fmt.Fprintln(p.out)
			os.Exit(130)
		case <-done:
		}
	}()
	secret, err := term.ReadPassword(fd)
	signal.Stop(stop)
	close(done)
	fmt.Fprintln(p.out)
	return secret, err
}
