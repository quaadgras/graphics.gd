// Command gendex compiles the Java half of the Android browser into
// ../../../browser.dex, which the Go half embeds and loads with an
// in-memory class loader, so that a Godot export needs no plugin.
//
//	go run ./nativeui/Browser/internal/android/gendex
//
// The source is java/graphics/gd/browser/Browser.java. javac compiles it
// against stubs/, signature-only declarations of the platform classes it
// uses (a dex file refers to them by name, and the device supplies the real
// ones), and d8, from Google's open source R8, converts it. javac and java
// come from JAVA_HOME or PATH; d8 needs Java 11 or later and is fetched from
// maven.google.com.
package main

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const r8 = "https://maven.google.com/com/android/tools/r8/8.13.23/r8-8.13.23.jar"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gendex:", err)
		os.Exit(1)
	}
}

func run() error {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(filepath.Dir(file)) // internal/android
	out := filepath.Join(dir, "..", "..", "browser.dex")
	work, err := os.MkdirTemp("", "gendex")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	var sources []string
	for _, root := range []string{"java", "stubs"} {
		filepath.WalkDir(filepath.Join(dir, root), func(path string, d fs.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(path, ".java") {
				sources = append(sources, path)
			}
			return err
		})
	}
	javac, java := "javac", "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		javac, java = filepath.Join(home, "bin", "javac"), filepath.Join(home, "bin", "java")
	}
	classes := filepath.Join(work, "classes")
	if err := os.MkdirAll(classes, 0755); err != nil { // javac 8 does not make it
		return err
	}
	fmt.Println("gendex: compiling")
	if err := command(javac, append([]string{"-source", "8", "-target", "8", "-Xlint:-options", "-encoding", "UTF-8", "-d", classes}, sources...)...); err != nil {
		return fmt.Errorf("javac: %w", err)
	}
	jar := filepath.Join(work, "r8.jar")
	if err := download(r8, jar); err != nil {
		return err
	}
	inputs, _ := filepath.Glob(filepath.Join(classes, "graphics", "gd", "browser", "*.class"))
	dexed := filepath.Join(work, "dex")
	if err := os.MkdirAll(dexed, 0755); err != nil {
		return err
	}
	fmt.Println("gendex: converting to dex")
	// InMemoryDexClassLoader is in Android 8 (API 26) and later.
	if err := command(java, append([]string{"-cp", jar, "com.android.tools.r8.D8", "--release", "--min-api", "26", "--output", dexed}, inputs...)...); err != nil {
		return fmt.Errorf("d8: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(dexed, "classes.dex"))
	if err != nil {
		return err
	}
	return os.WriteFile(out, data, 0644)
}

func command(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func download(url, path string) error {
	fmt.Println("gendex: downloading", url)
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}
