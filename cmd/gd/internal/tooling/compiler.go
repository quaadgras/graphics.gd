package tooling

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Words joins the words of a command line as go reads CC, CXX and GOFLAGS: a
// word with a space in it is in quotes, as the path of zig is for a user with
// a space in their name (C:\Users\Jane Doe\gd\bin\zig.exe), or that of an SDK
// for a project that is in such a directory.
func Words(words ...string) string {
	quoted := make([]string, len(words))
	for i, word := range words {
		switch {
		case word != "" && !strings.ContainsAny(word, " \t\r\n'\""):
			quoted[i] = word
		case strings.Contains(word, `"`):
			quoted[i] = "'" + word + "'"
		default:
			quoted[i] = `"` + word + `"`
		}
	}
	return strings.Join(quoted, " ")
}

// SplitWords returns the words of a command line that [Words] joined, or
// that the user wrote for go.
func SplitWords(line string) []string {
	var words []string
	for {
		line = strings.TrimLeft(line, " \t\r\n")
		if line == "" {
			return words
		}
		if quote := line[0]; quote == '"' || quote == '\'' {
			if word, rest, ok := strings.Cut(line[1:], string(quote)); ok {
				words, line = append(words, word), rest
				continue
			}
		}
		end := strings.IndexAny(line, " \t\r\n")
		if end < 0 {
			end = len(line)
		}
		words, line = append(words, line[:end]), line[end:]
	}
}

// AddGoFlag adds a flag to GOFLAGS, for the go commands that gd runs from now
// on, and those of what it starts.
func AddGoFlag(flag string) error {
	return os.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" "+Words(flag)))
}

// SetupCompiler has cgo use a C compiler that this machine has: the one that
// CC (in the environment, or as go env -w has set it) says, the one that go
// looks for by itself, and failing that cc or clang, whichever there is. A
// machine with none, as most distributions and Windows are before anything is
// installed, uses zig, which gd installs for itself. It is for a build of
// what runs on this machine: the builders have their own for another.
func SetupCompiler() error {
	if os.Getenv("CC") != "" {
		return nil
	}
	if runtime.GOOS != "windows" {
		if CC, err := Go.Output("env", "CC"); err == nil {
			if words := SplitWords(CC); len(words) > 0 {
				if _, err := exec.LookPath(words[0]); err == nil {
					return nil
				}
			}
		}
		if runtime.GOOS == "darwin" || runtime.GOOS == "android" {
			return os.Setenv("CC", "clang")
		}
		for _, name := range []string{"cc", "clang"} {
			if _, err := exec.LookPath(name); err == nil {
				return os.Setenv("CC", name)
			}
		}
	}
	zig, err := Zig.Lookup()
	if err != nil {
		return err
	}
	var target []string
	if runtime.GOOS == "linux" {
		// (which also keeps zig from looking for a C library's headers here.)
		if triple := map[string]string{"amd64": "x86_64-linux-gnu", "arm64": "aarch64-linux-gnu"}[runtime.GOARCH]; triple != "" {
			target = []string{"-target", triple}
		}
	}
	if err := os.Setenv("CC", Words(append([]string{zig, "cc"}, target...)...)); err != nil {
		return err
	}
	if os.Getenv("CXX") != "" {
		return nil
	}
	return os.Setenv("CXX", Words(append([]string{zig, "c++"}, target...)...))
}
