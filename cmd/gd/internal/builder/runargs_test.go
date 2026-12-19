package builder

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSplitRunArgs(t *testing.T) {
	for _, test := range []struct {
		args, build, engine string
	}{
		{args: ""},
		{
			args:   "--quit-after 5",
			engine: "--quit-after 5",
		},
		{
			args:   "-gcflags=graphics.gd/classdb/...=-N -tags debug --write-movie out.avi --fixed-fps 60",
			build:  "-gcflags=graphics.gd/classdb/...=-N -tags=debug",
			engine: "--write-movie out.avi --fixed-fps 60",
		},
		{
			// go takes its flags with two dashes as well.
			args:   "--tags=debug --race --headless",
			build:  "-tags=debug -race",
			engine: "--headless",
		},
		{
			// the value of a go flag is never mistaken for an engine one.
			args:   "-ldflags -w -d main.tscn",
			build:  "-ldflags=-w",
			engine: "-d main.tscn",
		},
		{
			args:   "-v -x",
			build:  "-v -x",
			engine: "--verbose",
		},
		{
			args:   "--verbose",
			build:  "-v",
			engine: "--verbose",
		},
		{
			// arguments for the project are never taken for go flags.
			args:   "-race --quit -- -tags mine -x",
			build:  "-race",
			engine: "--quit -- -tags mine -x",
		},
		{
			args:   "res://main.tscn ++ -a",
			engine: "res://main.tscn ++ -a",
		},
		{
			args:  "-tags",
			build: "-tags",
		},
		{
			args:  "../project",
			build: "../project",
		},
		{
			args:  ".",
			build: ".",
		},
		{
			args:   "-tags debug ../project --quit-after 100",
			build:  "-tags=debug ../project",
			engine: "--quit-after 100",
		},
		{
			// a path that does not exist yet is an engine flag's value,
			// not a package.
			args:   "./does-not-exist",
			engine: "./does-not-exist",
		},
		{
			args:   "--write-movie ./out.avi",
			engine: "--write-movie ./out.avi",
		},
		{
			args:   "--write-movie /tmp/x.avi",
			engine: "--write-movie /tmp/x.avi",
		},
		{
			args:   "./runargs.go",
			engine: "./runargs.go",
		},
		{
			args:   "../project -- ../x",
			build:  "../project",
			engine: "-- ../x",
		},
	} {
		build, engine := SplitRunArgs(strings.Fields(test.args))
		wantBuild := strings.Fields(test.build)
		for i, arg := range wantBuild {
			if isPackagePath(arg) {
				wantBuild[i] = mustAbs(t, arg)
			}
		}
		if !slices.Equal(build, wantBuild) {
			t.Errorf("SplitRunArgs(%q) build = %q, want %q", test.args, build, test.build)
		}
		if !slices.Equal(engine, strings.Fields(test.engine)) {
			t.Errorf("SplitRunArgs(%q) engine = %q, want %q", test.args, engine, test.engine)
		}
	}
}

func TestMainPackage(t *testing.T) {
	if got, want := MainPackage([]string{"-tags", "x", "../project"}), mustAbs(t, "../project"); got != want {
		t.Errorf("MainPackage(-tags x ../project) = %q, want %q", got, want)
	}
	if got := MainPackage(nil); got != "" {
		t.Errorf("MainPackage(nil) = %q, want \"\"", got)
	}
	if got := MainPackage([]string{"--quit-after", "1"}); got != "" {
		t.Errorf("MainPackage(--quit-after 1) = %q, want \"\"", got)
	}
}

func mustAbs(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestPackageLast(t *testing.T) {
	got := packageLast([]string{"-tags", "debug", "/tmp/scratch/cmd/app"}, "-buildmode=c-archive", "-o", "/tmp/x.a")
	want := []string{"-tags", "debug", "-buildmode=c-archive", "-o", "/tmp/x.a", "/tmp/scratch/cmd/app"}
	if !slices.Equal(got, want) {
		t.Errorf("packageLast = %q, want %q", got, want)
	}
	if got := packageLast([]string{"-v"}, "-o", "/tmp/x.a"); !slices.Equal(got, []string{"-v", "-o", "/tmp/x.a"}) {
		t.Errorf("packageLast without package = %q", got)
	}
}

func TestAbsolutizePackage(t *testing.T) {
	got := AbsolutizePackage([]string{"-tags", "debug", "../project", "--quit-after", "5"})
	want := []string{"-tags", "debug", mustAbs(t, "../project"), "--quit-after", "5"}
	if !slices.Equal(got, want) {
		t.Errorf("AbsolutizePackage = %q, want %q", got, want)
	}
	// a flag value that looks like a path is not a package.
	if got := AbsolutizePackage([]string{"-ldflags", "../project"}); !slices.Equal(got, []string{"-ldflags", "../project"}) {
		t.Errorf("AbsolutizePackage flag value = %q", got)
	}
}

func TestPackageLastTagsExtra(t *testing.T) {
	got := packageLast([]string{"/tmp/scratch/cmd/app"}, "-tags", "musl", "-buildmode=c-archive", "-o", "/tmp/x.a")
	want := []string{"-tags", "musl", "-buildmode=c-archive", "-o", "/tmp/x.a", "/tmp/scratch/cmd/app"}
	if !slices.Equal(got, want) {
		t.Errorf("packageLast with two-element -tags extra = %q, want %q", got, want)
	}
}

func TestUserTags(t *testing.T) {
	for _, test := range []struct {
		args, rest, tags string
	}{
		{args: "", tags: "musl"},
		{args: "-v -trimpath", rest: "-v -trimpath", tags: "musl"},
		{args: "-tags=debug -v", rest: "-v", tags: "musl,debug"},
		{args: "-v --tags a,b", rest: "-v", tags: "musl,a,b"},
		{args: "-tags=a -x -tags=b", rest: "-x", tags: "musl,b"},
		{args: "-test.run Tags -tags", rest: "-test.run Tags", tags: "musl"},
	} {
		rest, tags := userTags("musl", strings.Fields(test.args))
		if !slices.Equal(rest, strings.Fields(test.rest)) || tags != test.tags {
			t.Errorf("userTags(%q) = %q, %q, want %q, %q", test.args, rest, tags, test.rest, test.tags)
		}
	}
	// one argument holding a space-separated list, the way go still takes it.
	if _, tags := userTags("musl", []string{"-tags=a b"}); tags != "musl,a,b" {
		t.Errorf("userTags of a space-separated list = %q", tags)
	}
	// without base tags (the web build, unless the engine options add some).
	if _, tags := userTags("", []string{"-tags=a"}); tags != "a" {
		t.Errorf("userTags without base tags = %q", tags)
	}
	if _, tags := userTags("", nil); tags != "" {
		t.Errorf("userTags without any tags = %q", tags)
	}
}

func TestWithLinkerFlag(t *testing.T) {
	for _, test := range []struct {
		args, want []string
	}{
		{nil, []string{"-ldflags=-extar=ar"}},
		{[]string{"-v"}, []string{"-v", "-ldflags=-extar=ar"}},
		{[]string{"-ldflags=-s -w"}, []string{"-ldflags=-s -w -extar=ar"}},
		// the user's flags come after gd's, and are the ones that go takes.
		{[]string{"-ldflags=-s -w", "-ldflags=-X main.v=1"}, []string{"-ldflags=-s -w", "-ldflags=-X main.v=1 -extar=ar"}},
		{[]string{"-ldflags=-s -w", "--ldflags", "-X main.v=1", "-v"}, []string{"-ldflags=-s -w", "--ldflags", "-X main.v=1 -extar=ar", "-v"}},
	} {
		if got := withLinkerFlag(test.args, "-extar=ar"); !slices.Equal(got, test.want) {
			t.Errorf("withLinkerFlag(%q) = %q, want %q", test.args, got, test.want)
		}
	}
}

func TestOptimizeTags(t *testing.T) {
	for options, want := range map[string]string{
		"":                               "",
		"lto=full":                       "",
		"optimize=speed":                 "",
		"optimize=size":                  "gd_omit_deprecated",
		"optimize=size_extra lto=full":   "gd_omit_deprecated",
		"optimize=size deprecated=yes":   "",
		"deprecated=true optimize=size":  "",
		"deprecated=no":                  "gd_omit_deprecated",
		"optimize=speed deprecated=no":   "gd_omit_deprecated",
		"optimize=size deprecated=False": "gd_omit_deprecated",
	} {
		if got := optimizeTagsFor(options); got != want {
			t.Errorf("optimizeTagsFor(%q) = %q, want %q", options, got, want)
		}
	}
}
