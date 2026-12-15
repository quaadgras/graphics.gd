package builder

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"runtime.link/api/xray"
)

// ps5Libraries are the system's libraries that the engine's graphics driver
// calls and the toolchain (the PlayStation 4's) has no library for, or an
// older one: each is made here, of functions that do nothing, for the program
// to be linked against by name.
var ps5Libraries = map[string][]string{
	"libSceAgc": {
		"agc_AgcInit", "sceAgcCreateShader", "sceAgcDcbSetFlip",
	},
	"libSceAgcDriver": {
		"sceAgcDriverSubmitDcb",
	},
	"libSceVideoOut": {
		"sceVideoOutOpen", "sceVideoOutClose", "sceVideoOutGetFlipStatus",
		"sceVideoOutRegisterBuffers2", "sceVideoOutSetBufferAttribute2", "sceVideoOutSetFlipRate",
	},
}

// ps5Identifiers are the functions that the system has under an identifier
// that is of no name known: the program asks for each by the name here, and
// its identifier is written where the toolchain put that name's.
var ps5Identifiers = map[string]string{
	"agc_AgcInit": "23LRUSvYu1M",
}

// ps5Identifier is what the system knows a function of the given name by: the
// first eight bytes, backwards, of the SHA-1 of the name with a constant
// after it, in base64 without its padding.
func ps5Identifier(name string) string {
	sum := sha1.Sum(append([]byte(name), 0x51, 0x8D, 0x64, 0xA6, 0x35, 0xDE, 0xD8, 0xC1, 0xE6, 0xB0, 0x39, 0xB1, 0xC3, 0xE5, 0x52, 0x30))
	var first [8]byte
	for i := range first {
		first[i] = sum[7-i]
	}
	return strings.ReplaceAll(strings.TrimRight(base64.StdEncoding.EncodeToString(first[:]), "="), "/", "-")
}

// ps5Toolchain is the toolchain with ps5Libraries in it: a directory in dir
// of links to what the toolchain has, and those libraries. The tool that
// makes the system's form of a program looks in the toolchain for the
// library of each function that the program asks for.
func ps5Toolchain(toolchain, dir string, tool func(name string, args ...string) error) (string, error) {
	overlay := filepath.Join(dir, "toolchain")
	if err := os.RemoveAll(overlay); err != nil {
		return "", xray.New(err)
	}
	if err := os.MkdirAll(filepath.Join(overlay, "lib"), 0o755); err != nil {
		return "", xray.New(err)
	}
	link := func(from, to string) error {
		entries, err := os.ReadDir(from)
		if err != nil {
			return xray.New(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if name == "lib" && to == overlay {
				continue
			}
			if _, made := ps5Libraries[strings.TrimSuffix(name, ".so")]; made && to != overlay {
				continue
			}
			if err := os.Symlink(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
				return xray.New(err)
			}
		}
		return nil
	}
	if err := link(toolchain, overlay); err != nil {
		return "", err
	}
	if err := link(filepath.Join(toolchain, "lib"), filepath.Join(overlay, "lib")); err != nil {
		return "", err
	}
	for library, functions := range ps5Libraries {
		var source bytes.Buffer
		for _, function := range functions {
			fmt.Fprintf(&source, "void %s(void) {}\n", function)
		}
		c := filepath.Join(dir, library+".c")
		if err := os.WriteFile(c, source.Bytes(), 0o644); err != nil {
			return "", xray.New(err)
		}
		object := filepath.Join(dir, library+".o")
		if err := tool("clang", "--target=x86_64-pc-freebsd12-elf", "-fPIC", "-O1", "-c", "-o", object, c); err != nil {
			return "", xray.New(err)
		}
		// (with no name of its own in it: the tool takes a library's for a file's.)
		if err := tool("ld.lld", "-m", "elf_x86_64", "-shared", "-o", filepath.Join(overlay, "lib", library+".so"), object); err != nil {
			return "", xray.New(err)
		}
	}
	return overlay, nil
}

// ps5Identify writes the identifiers of ps5Identifiers in a program.
func ps5Identify(program []byte) error {
	for name, identifier := range ps5Identifiers {
		derived := []byte(ps5Identifier(name))
		switch bytes.Count(program, derived) {
		case 0: // the program does not call it.
		case 1:
			copy(program[bytes.Index(program, derived):], identifier)
		default:
			return fmt.Errorf("gd: the PlayStation 5 program names %s in more than one place", name)
		}
	}
	return nil
}
