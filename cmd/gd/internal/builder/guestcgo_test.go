package builder

import (
	"os"
	"path/filepath"
	"testing"
)

// writeModule writes a module of the given path in a temporary directory,
// whose main package either imports a package that has cgo files with a
// non-cgo stub beside them (the shape go-sqlite3 has) or not. It returns
// the module's directory.
func writeModule(t *testing.T, modPath string, importCgo bool) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module "+modPath+"\n\ngo 1.27\n")
	write("cdep/real.go", "//go:build cgo\n\npackage cdep\n\nimport \"C\"\n\nfunc F() {}\n")
	write("cdep/stub.go", "//go:build !cgo\n\npackage cdep\n\nfunc F() {}\n")
	main := "package main\n\nfunc main() {}\n"
	if importCgo {
		main = "package main\n\nimport \"" + modPath + "/cdep\"\n\nfunc main() { cdep.F() }\n"
	}
	write("main.go", main)
	return dir
}

func TestCgoPackagesFlagsCgoDep(t *testing.T) {
	t.Setenv("GOWORK", "off")
	pkgs, err := CgoPackages(writeModule(t, "example.com/m", true))
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || pkgs[0] != "example.com/m/cdep" {
		t.Errorf("CgoPackages = %v, want [example.com/m/cdep]", pkgs)
	}
}

func TestCgoPackagesPlain(t *testing.T) {
	t.Setenv("GOWORK", "off")
	pkgs, err := CgoPackages(writeModule(t, "example.com/m", false))
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 0 {
		t.Errorf("CgoPackages = %v, want none", pkgs)
	}
}

func TestCgoPackagesIgnoresGraphicsGD(t *testing.T) {
	t.Setenv("GOWORK", "off")
	// graphics.gd's own packages have cgo files that the guest builds
	// replace with wasip1 implementations, so they must not count.
	pkgs, err := CgoPackages(writeModule(t, "graphics.gd/fake", true))
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 0 {
		t.Errorf("CgoPackages = %v, want none", pkgs)
	}
}

func TestCgoPackagesIgnoresCgoGuardedImport(t *testing.T) {
	t.Setenv("GOWORK", "off")
	// the cgo package is imported only by a file the guest's
	// CGO_ENABLED=0 build leaves out, so the guest never builds it.
	dir := writeModule(t, "example.com/m", false)
	guarded := "//go:build cgo\n\npackage main\n\nimport _ \"example.com/m/cdep\"\n"
	if err := os.WriteFile(filepath.Join(dir, "use_cgo.go"), []byte(guarded), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgs, err := CgoPackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 0 {
		t.Errorf("CgoPackages = %v, want none", pkgs)
	}
}