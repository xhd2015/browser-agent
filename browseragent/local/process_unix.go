//go:build !windows

package local

import (
	"fmt"
	"os"
	"syscall"
)

type osProcessOps struct{}

func (osProcessOps) IsAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func (osProcessOps) Kill(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid %d", pid)
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := p.Kill(); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
