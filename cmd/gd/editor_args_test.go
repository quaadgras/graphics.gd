package main

import "testing"

func TestOpensEditor(t *testing.T) {
	for _, test := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"--rendering-method", "gl_compatibility"}, true},
		{[]string{"--headless"}, true},
		{[]string{"--headless", "--export-release", "Linux"}, false},
		{[]string{"--quit-after", "10"}, false},
		{[]string{"-h"}, false},
		{[]string{"run"}, false},
	} {
		if got := opensEditor(test.args); got != test.want {
			t.Errorf("opensEditor(%q) = %v", test.args, got)
		}
	}
}
