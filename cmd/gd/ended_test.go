package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"

	"graphics.gd/cmd/gd/internal/tooling"
	"runtime.link/api/xray"
)

func TestEndedByProject(t *testing.T) {
	if code := os.Getenv("GD_TEST_EXIT"); code != "" {
		n, _ := strconv.Atoi(code)
		os.Exit(n)
	}
	ended := func(code int) error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestEndedByProject$")
		cmd.Env = append(os.Environ(), "GD_TEST_EXIT="+strconv.Itoa(code))
		var status *exec.ExitError
		if !errors.As(cmd.Run(), &status) {
			t.Fatalf("did not exit with %d", code)
		}
		return tooling.Failed{Status: status}
	}
	if !endedByProject(ended(2), time.Second) {
		t.Error("a panic is not the project's")
	}
	if !endedByProject(ended(1), time.Second) {
		t.Error("log.Fatal is not the project's")
	}
	if endedByProject(ended(2), time.Hour) {
		t.Error("an editor that was used for an hour opens again")
	}
	if endedByProject(ended(3), time.Second) || endedByProject(nil, time.Second) || endedByProject(errors.New("x"), time.Second) {
		t.Error("anything is the project's")
	}
	if runtime.GOOS == "windows" {
		return
	}
	// a panic, in an editor that the project is linked into.
	aborted := xray.New(exec.Command("sh", "-c", "kill -ABRT $$").Run())
	if !endedByProject(aborted, time.Second) {
		t.Errorf("a panic that aborts is not the project's: %v", aborted)
	}
	if endedByProject(aborted, time.Minute) {
		t.Error("an editor that crashed as it was used opens again")
	}
}
