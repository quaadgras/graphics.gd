package main

import (
	"os"
	"testing"
)

func TestTrimTarget(t *testing.T) {
	t.Setenv("GOOS", "web ") // as cmd sets it: set GOOS=web && gd run
	t.Setenv("GOARCH", "arm64")
	trimTarget()
	if got := os.Getenv("GOOS"); got != "web" {
		t.Errorf("GOOS is %q", got)
	}
	if got := os.Getenv("GOARCH"); got != "arm64" {
		t.Errorf("GOARCH is %q", got)
	}
}
