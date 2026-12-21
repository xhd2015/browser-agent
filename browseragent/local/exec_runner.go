package local

import (
	"context"
	"os/exec"
)

// OSExecRunner executes external commands only when methods are called.
type OSExecRunner struct{}

func (OSExecRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (OSExecRunner) Start(ctx context.Context, name string, args []string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func (OSExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}
