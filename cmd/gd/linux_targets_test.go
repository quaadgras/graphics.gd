package main

import (
	"testing"

	"graphics.gd/cmd/gd/internal/builder"
)

// TestLinuxTargets checks what the names of Linux build: a release for GOOS=linux is
// one executable, while the project runs on this system as it always has.
func TestLinuxTargets(t *testing.T) {
	for _, test := range []struct {
		goos    string
		release bool
		want    Builder
	}{
		{"linux", true, builder.Musl{}},
		{"linux", false, builder.Linux{}},
		{"glibc", true, builder.Linux{}},
		{"glibc", false, builder.Linux{}},
		{"musl", false, builder.Musl{}}, // what a musl host runs.
	} {
		if got := builderFor(test.goos, test.release); !same(got, test.want) {
			t.Errorf("GOOS=%s (release: %v) is built by %#v, not %#v", test.goos, test.release, got, test.want)
		}
	}
}

func same(a, b Builder) bool {
	switch a.(type) {
	case builder.Linux:
		_, ok := b.(builder.Linux)
		return ok
	case builder.Musl:
		_, ok := b.(builder.Musl)
		return ok
	}
	return false
}

// TestResolveLinux checks that GOOS=musl is GOOS=linux, and that what runs on this
// system is the same with either as with no GOOS.
func TestResolveLinux(t *testing.T) {
	for _, test := range []struct{ host, goos, command, want string }{
		{"linux", "musl", "build", "linux"},
		{"linux", "linux", "install", "linux"},
		{"linux", "musl", "run", ""},
		{"linux", "linux", "test", ""},
		{"linux", "musl", "", ""},
		{"linux", "glibc", "run", "glibc"},
		{"linux", "windows", "build", "windows"},
		{"windows", "musl", "build", "linux"},
		{"android", "musl", "test", ""},
		{"android", "linux", "run", "linux"},
	} {
		if got := resolveLinux(test.host, test.goos, test.command); got != test.want {
			t.Errorf("GOOS=%s gd %s on %s: got GOOS=%q, not %q", test.goos, test.command, test.host, got, test.want)
		}
	}
}
