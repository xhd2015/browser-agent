//go:build windows

package local

import "os/exec"

func detachProcess(cmd *exec.Cmd) {
	// Windows CreateProcess with new process group is handled by the default
	// detached process behavior; no Setsid equivalent.
}
