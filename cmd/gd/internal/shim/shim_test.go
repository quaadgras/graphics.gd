package shim

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCompiler(t *testing.T) {
	dir := t.TempDir()
	object := filepath.Join(dir, "os_android.os")
	if err := os.WriteFile(object, []byte("ELF"), 0644); err != nil {
		t.Fatal(err)
	}
	config := Config{Targets: map[string]Target{
		"aarch64-linux-android": {LibC: "arm64.txt", Lib: "arm64"},
		"arm-linux-androideabi": {LibC: "arm.txt"},
		"aarch64-ios":           {System: []string{"/sdk/usr/include"}, Frameworks: []string{"/sdk/Frameworks"}},
	}}
	for _, test := range []struct {
		name string
		args []string
		want []string
		libc string
	}{
		{"api level", []string{"-target", "aarch64-linux-android24", "-c", "a.c"},
			[]string{"-target", "aarch64-linux-android.24", "-c", "a.c", "-g0", "-Larm64"}, "arm64.txt"},
		{"no api level", []string{"--target=aarch64-linux-android", "-g"},
			[]string{"--target=aarch64-linux-android", "-g", "-Larm64"}, "arm64.txt"},
		{"clang architecture", []string{"-target", "armv7a-linux-androideabi24"},
			[]string{"-target", "arm-linux-androideabi.24", "-g0"}, "arm.txt"},
		{"other targets", []string{"-target", "x86_64-linux-musl"},
			[]string{"-target", "x86_64-linux-musl", "-g0"}, ""},
		{"shared objects", []string{"-shared", object, "missing.os"},
			[]string{"-shared", object + ".o", "missing.os", "-g0"}, ""},
		{"xcode", []string{"-c", "-miphoneos-version-min=14.0", "-arch", "arm64", "-I/sdk/usr/include/", "-Icore", "-isysroot", "/sdk"},
			[]string{"-target", "aarch64-ios.14.0", "-c", "-Icore", "-isysroot", "/sdk", "-g0", "-isystem", "/sdk/usr/include", "-iframework", "/sdk/Frameworks"}, ""},
		{"apple lto compile", []string{"-c", "-mmacosx-version-min=11.0", "-arch", "arm64", "-flto", "a.cpp"},
			[]string{"-target", "aarch64-macos.11.0", "-c", "-emit-llvm", "a.cpp", "-g0"}, ""},
		{"apple thin lto compile", []string{"-target", "arm64-apple-ios15.0", "-flto=thin", "-c", "a.mm"},
			[]string{"-target", "aarch64-ios.15.0", "-emit-llvm", "-c", "a.mm", "-g0", "-isystem", "/sdk/usr/include", "-iframework", "/sdk/Frameworks"}, ""},
		{"apple lto link", []string{"-mmacosx-version-min=11.0", "-arch", "arm64", "-flto=8", "a.o", "-o", "a"},
			[]string{"-target", "aarch64-macos.11.0", "a.o", "-o", "a", "-g0"}, ""},
		{"other lto", []string{"-target", "x86_64-linux-musl", "-flto", "-c", "a.c"},
			[]string{"-target", "x86_64-linux-musl", "-flto", "-c", "a.c", "-g0"}, ""},
	} {
		got, target := compiler(nil, test.args, config)
		if test.name == "other targets" {
			if defaulted, _ := compiler(nil, []string{"-c"}, Config{Default: "x86_64-linux-musl"}); !slices.Equal(defaulted, []string{"-target", "x86_64-linux-musl", "-c", "-g0"}) {
				t.Errorf("default target: %q", defaulted)
			}
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s:\n got %q\nwant %q", test.name, got, test.want)
		}
		if target.LibC != test.libc {
			t.Errorf("%s: got libc %q, want %q", test.name, target.LibC, test.libc)
		}
	}
	if data, err := os.ReadFile(object + ".o"); err != nil || string(data) != "ELF" {
		t.Errorf("alias of shared object: %q %v", data, err)
	}
}

func TestSwift(t *testing.T) {
	config := Config{Swift: "app.m", Targets: map[string]Target{
		"aarch64-ios": {Frameworks: []string{"/sdk/Frameworks"}},
	}}
	got, _ := swift(nil, []string{"-frontend", "-c", "-emit-object", "-target", "arm64-apple-ios14.0", "-sdk", "/sdk", "-o", "app.o", "app.swift"}, config)
	want := []string{"-target", "aarch64-ios.14.0", "-fobjc-arc", "-fblocks", "-fvisibility=hidden", "-O2", "-g0", "-c", "app.m", "-o", "app.o", "-iframework", "/sdk/Frameworks"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if zig, key := retarget("x86_64-apple-ios14.0-simulator"); zig != "x86_64-ios.14.0-simulator" || key != "x86_64-ios-simulator" {
		t.Errorf("simulator: %q %q", zig, key)
	}
}

func TestWindres(t *testing.T) {
	config := Config{Default: "aarch64-windows-gnu"}
	for _, test := range []struct {
		name string
		args []string
		want []string
	}{
		{"scons", []string{"-D_WIN32_WINNT=0x0A00", "-DNDEBUG", "--include-dir", ".", "--include-dir", "platform/windows",
			"--target=pe-x86-64", "-i", "platform/windows/godot_res.rc", "-o", "/src/bin/godot_res.o"},
			[]string{"/x", "/:auto-includes", "gnu", "/:target", "x86_64", "/:input-format", "rc", "/:output-format", "coff",
				"/d", "_WIN32_WINNT=0x0A00", "/d", "NDEBUG", "/i", ".", "/i", "platform/windows",
				"/fo", "/src/bin/godot_res.o", "--", "platform/windows/godot_res.rc"}},
		{"option forms", []string{"-Icore", "--define=A=1", "-F", "pe-i386", "--output=a.o", "--input=/a.rc"},
			[]string{"/x", "/:auto-includes", "gnu", "/:target", "x86", "/:input-format", "rc", "/:output-format", "coff",
				"/i", "core", "/d", "A=1", "/fo", "a.o", "--", "/a.rc"}},
		{"positional, default target", []string{"--preprocessor=clang -E", "a.res", "a.o"},
			[]string{"/x", "/:auto-includes", "gnu", "/:target", "aarch64", "/:input-format", "res", "/:output-format", "coff",
				"/fo", "a.o", "--", "a.res"}},
	} {
		got, err := windres(nil, test.args, config)
		if err != nil {
			t.Errorf("%s: %v", test.name, err)
			continue
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s:\n got %q\nwant %q", test.name, got, test.want)
		}
	}
	for _, args := range [][]string{{"-i", "a.rc"}, {"--unknown", "a.rc", "a.o"}, {"-O", "rc", "a.res", "a.rc"}} {
		if _, err := windres(nil, args, config); err == nil {
			t.Errorf("%q: expected an error", args)
		}
	}
	for windres, zig := range map[string]string{"pe-x86-64": "x86_64", "pe-i386": "x86", "pe-aarch64-little": "aarch64",
		"aarch64-w64-mingw32": "aarch64", "armv7-w64-mingw32": "arm", "pe-arm-little": "arm", "": "x86_64"} {
		if got := resourceTarget(windres); got != zig {
			t.Errorf("resourceTarget(%q) = %q, want %q", windres, got, zig)
		}
	}
}

func TestLinking(t *testing.T) {
	for _, test := range []struct {
		args   []string
		output string
	}{
		{[]string{"-o", "bin/godot", "-arch", "arm64", "main.o", "-framework", "Cocoa", "libcore.a"}, "bin/godot"},
		{[]string{"-o", "main.o", "-c", "main.mm"}, ""},
		{[]string{"-E", "main.o", "-o", "out"}, ""},
		{[]string{"--version"}, ""},
		{[]string{"-o", "conftest", "conftest.c"}, ""},
	} {
		if output, ok := linking(test.args); output != test.output || ok != (test.output != "") {
			t.Errorf("linking(%q) = %q, %v", test.args, output, ok)
		}
	}
}
