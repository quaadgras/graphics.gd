//go:build linux && !android && cgo

package Browser

import (
	"slices"
	"testing"
)

func TestBrowserEnv(t *testing.T) {
	old := compositor
	compositor = &wlServer{path: "socket"}
	t.Cleanup(func() { compositor = old })
	t.Setenv("XDG_CONFIG_HOME", "/real/.config")
	t.Setenv("XDG_DATA_HOME", "/real/.local/share")
	t.Setenv("KEPT", "yes")
	env := browserEnv("/fake")
	for _, kv := range env {
		if kv != "HOME=/fake" && (len(kv) > 5 && kv[:5] == "HOME=" || slices.Contains([]string{"XDG_CONFIG_HOME=/real/.config", "XDG_DATA_HOME=/real/.local/share"}, kv)) {
			t.Errorf("%s is the user's", kv)
		}
	}
	if env[0] != "HOME=/fake" || !slices.Contains(env, "KEPT=yes") {
		t.Fatal(env)
	}
}
