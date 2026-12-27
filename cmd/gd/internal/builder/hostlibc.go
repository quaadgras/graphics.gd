package builder

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"graphics.gd/cmd/gd/internal/gdpaths"
	"graphics.gd/cmd/gd/internal/tooling"

	"runtime.link/api/xray"
)

//go:embed bundled/hostlibc/start.c bundled/hostlibc/compat.c bundled/hostlibc/libc.amd64.so bundled/hostlibc/libc.arm64.so
var hostlibc embed.FS

// linuxLibc is the libc of a Linux program that has the engine linked in (see
// [Musl]). It uses the host's own, be it glibc or musl, and has a musl of its own
// along for where there is neither (see bundled/hostlibc/start.c), where it borrows
// the host's loader for the host's libraries (see startup/internal/dlopen).
type linuxLibc struct {
	goarch string

	target string // of zig.
	engine string // what the engine's library for it goes by, in place of a GOOS.
}

// hostGlibc is the glibc that the program is linked against, the oldest
// it runs on. A newer one than this is not only a matter of old systems:
// musl does not have some of what programs linked against those depend on.
const hostGlibc = "2.17"

func linuxLibcFor(GOARCH string) (linuxLibc, error) {
	libc := linuxLibc{goarch: GOARCH}
	var arch string
	switch GOARCH {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	default:
		return libc, fmt.Errorf("gd build: cannot build a linux/%v executable with the engine linked in, GOOS=glibc gd build exports one with the engine's own executable", GOARCH)
	}
	libc.target, libc.engine = arch+"-linux-gnu."+hostGlibc, "glibc"
	return libc, nil
}

// link returns the arguments that a link for the libc needs, besides -target.
func (libc linuxLibc) link() ([]string, error) {
	musl, err := hostlibc.ReadFile("bundled/hostlibc/libc." + libc.goarch + ".so")
	if err != nil {
		return nil, xray.New(err)
	}
	// start.c runs before anything is set up for what these flags leave out. It
	// calls no libc, so which one it is for does not matter, and zig only
	// compiles code at a fixed address for musl.
	arch, _, _ := strings.Cut(libc.target, "-")
	start, err := libc.compile("start.c", musl, "-target", arch+"-linux-musl", "-O2", "-std=gnu11",
		"-ffreestanding", "-fno-builtin", "-fno-stack-protector", "-fno-sanitize=all", "-fno-pic", "-fno-pie", "-fno-asynchronous-unwind-tables")
	if err != nil {
		return nil, err
	}
	compat, err := libc.compile("compat.c", nil, "-target", libc.target, "-O2", "-std=gnu11")
	if err != nil {
		return nil, err
	}
	// The program is started by start.c, so it names no loader for the kernel
	// to start in its place. It is not position independent as the engine's
	// library is not.
	return []string{"-dynamic", "-no-pie", "-Wl,--no-dynamic-linker", "-Wl,-e,gd_start",
		"-Wl,--wrap=dlopen", "-Wl,--wrap=dlsym", "-Wl,--wrap=dlclose", "-Wl,--wrap=dlerror",
		"-Wl,--wrap=newlocale", "-Wl,--wrap=freelocale", start, compat}, nil
}

// borrow returns what a link for the libc needs, besides [linuxLibc.link], of a
// program with no cgo: what loads the host's libraries when its own libc cannot
// (startup/internal/dlopen, which is otherwise in the Go code's archive). module
// is the directory of graphics.gd. It is compiled in dir.
func (libc linuxLibc) borrow(module, dir string) ([]string, error) {
	var objects []string
	for _, name := range []string{"dlopen.c", "guest.c", "callbacks.c", "foreign_tramp.S"} {
		object := filepath.Join(dir, "godot_"+strings.TrimSuffix(name, filepath.Ext(name))+"_"+libc.goarch+".o")
		// (the flags are those of the package, see its dlopen.go.)
		if err := tooling.Zig.Exec("cc", "-c", "-target", libc.target, "-O2", "-w", "-fno-stack-protector",
			"-o", object, filepath.Join(module, "startup", "internal", "dlopen", name)); err != nil {
			return nil, xray.New(err)
		}
		objects = append(objects, object)
	}
	return objects, nil
}

// compile compiles one of the bundled sources, which can embed the given file
// as EMBEDDED_LIBC, and returns the object's path. That is named after what it
// is made from, so that it is only compiled when that changes and is then a
// different argument of the link.
func (libc linuxLibc) compile(name string, embed []byte, flags ...string) (string, error) {
	source, err := hostlibc.ReadFile("bundled/hostlibc/" + name)
	if err != nil {
		return "", xray.New(err)
	}
	hash := sha256.New()
	fmt.Fprintln(hash, tooling.Zig.Version, flags)
	hash.Write(source)
	hash.Write(embed)
	sum := hex.EncodeToString(hash.Sum(nil))[:12]
	dir := filepath.Join(gdpaths.Lib, "hostlibc")
	object := filepath.Join(dir, strings.TrimSuffix(name, ".c")+"."+libc.goarch+"."+sum+".o")
	if _, err := os.Stat(object); err == nil {
		return object, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", xray.New(err)
	}
	work, err := os.MkdirTemp(dir, "build") // any number of gds may be at this.
	if err != nil {
		return "", xray.New(err)
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, name), source, 0o644); err != nil {
		return "", xray.New(err)
	}
	args := append([]string{"cc", "-c"}, flags...)
	if embed != nil {
		// zig does not see that the object depends on what .incbin names, only
		// the name: it has the sum in it.
		embedded := filepath.Join(work, "embed."+sum)
		if err := os.WriteFile(embedded, embed, 0o644); err != nil {
			return "", xray.New(err)
		}
		args = append(args, `-DEMBEDDED_LIBC="`+filepath.ToSlash(embedded)+`"`)
	}
	built := filepath.Join(work, "built.o")
	if err := tooling.Zig.Exec(append(args, filepath.Join(work, name), "-o", built)...); err != nil {
		return "", fmt.Errorf("gd: cannot compile %s, which starts a linux program: %w", name, err)
	}
	return object, os.Rename(built, object)
}

// check warns of what the program uses that glibc has and musl does not: its
// loader refuses to start such a program, which would otherwise only be found
// out by whoever runs it on a musl system.
func (libc linuxLibc) check(program string) error {
	missing, err := libc.missingFromMusl(program)
	if err != nil {
		return xray.New(err)
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "gd: warning: %s will not start on systems without glibc (Alpine, Void), as musl does not have: %s\n", filepath.Base(program), strings.Join(missing, ", "))
	}
	return nil
}

// missingFromMusl returns the symbols that the program needs of its libc which
// the musl along with it does not have.
func (libc linuxLibc) missingFromMusl(program string) ([]string, error) {
	data, err := hostlibc.ReadFile("bundled/hostlibc/libc." + libc.goarch + ".so")
	if err != nil {
		return nil, err
	}
	musl, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	exports, err := musl.DynamicSymbols()
	if err != nil {
		return nil, err
	}
	has := make(map[string]bool, len(exports))
	for _, symbol := range exports {
		if symbol.Section != elf.SHN_UNDEF {
			has[symbol.Name] = true
		}
	}
	file, err := elf.Open(program)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	needs, err := file.DynamicSymbols()
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, symbol := range needs {
		if symbol.Section != elf.SHN_UNDEF || elf.ST_BIND(symbol.Info) == elf.STB_WEAK || has[symbol.Name] {
			continue
		}
		// a library that is not part of glibc has to be there either way.
		if symbol.Library != "" && !glibcLibrary(symbol.Library) {
			continue
		}
		// musl's loader knows the names that glibc has for what takes 64-bit
		// offsets, which in musl everything does: stat64 is stat.
		if has[strings.Replace(symbol.Name, "64", "", 1)] {
			continue
		}
		missing = append(missing, symbol.Name)
	}
	slices.Sort(missing)
	return slices.Compact(missing), nil
}

// glibcLibrary reports whether the library is a part of glibc.
func glibcLibrary(name string) bool {
	name, _, _ = strings.Cut(name, ".so")
	switch name {
	case "libc", "libm", "libdl", "libpthread", "librt", "libutil", "libresolv", "ld-linux-x86-64", "ld-linux-aarch64":
		return true
	}
	return false
}
