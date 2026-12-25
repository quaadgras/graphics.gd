//go:build reloads

package startup

import "syscall"

const reloadsNoReserve = syscall.MAP_NORESERVE
