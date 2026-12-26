package tooling

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// linkDirectory makes link a junction, which unlike a symbolic link needs no
// rights that a user does not have.
func linkDirectory(target, link string) error {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	cmd := exec.Command(shell)
	// (cmd has quotes of its own, which are not those of other programs.)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "mklink /J "` + link + `" "` + target + `""`}
	return cmd.Run()
}
