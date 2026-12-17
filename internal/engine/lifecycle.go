package engine

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const lifecycleCommandTimeout = 2 * time.Minute

// VMLifecycle starts and stops a devvm in its project folder.
type VMLifecycle interface {
	Start(ctx context.Context, vmDir string) error
	Stop(ctx context.Context, vmDir string) error
}

// DevvmLifecycle runs `devvm host` / `devvm stop` inside a specific VM's folder.
type DevvmLifecycle struct {
	run DirCommandRunner
}

// NewDevvmLifecycle constructs a DevvmLifecycle. If run is nil, exec.CommandContext is used.
func NewDevvmLifecycle(run DirCommandRunner) *DevvmLifecycle {
	if run == nil {
		run = runCommandWithTimeout(lifecycleCommandTimeout)
	}
	return &DevvmLifecycle{run: run}
}

func runDevvmLifecycleCmd(ctx context.Context, run DirCommandRunner, vmDir, subcmd string) error {
	if strings.TrimSpace(vmDir) == "" {
		return fmt.Errorf("missing VM directory")
	}
	out, err := run(ctx, vmDir, "devvm", subcmd, "--no-input", "--here")
	if err != nil {
		return wrapCmdOutputErr(out, err)
	}
	return nil
}

// Start brings the VM up without opening an interactive shell.
func (l *DevvmLifecycle) Start(ctx context.Context, vmDir string) error {
	return runDevvmLifecycleCmd(ctx, l.run, vmDir, "host")
}

// Stop stops the VM and its proxy.
func (l *DevvmLifecycle) Stop(ctx context.Context, vmDir string) error {
	return runDevvmLifecycleCmd(ctx, l.run, vmDir, "stop")
}
