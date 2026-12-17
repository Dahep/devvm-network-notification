package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const defaultCommandTimeout = 15 * time.Second

// DevvmAllower runs `devvm network allow` inside a specific VM's directory.
type DevvmAllower struct {
	run DirCommandRunner
}

// NewDevvmAllower constructs a DevvmAllower. If run is nil, exec.CommandContext is used.
func NewDevvmAllower(run DirCommandRunner) *DevvmAllower {
	if run == nil {
		run = defaultDirCommandRunner
	}
	return &DevvmAllower{run: run}
}

func runCommandTimeout(ctx context.Context, timeout time.Duration, dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrWaitDelay) && ctx.Err() == nil && cmd.ProcessState != nil && cmd.ProcessState.Success() {
			return out, nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			if stderr := strings.TrimSpace(string(exitErr.Stderr)); stderr != "" {
				return out, fmt.Errorf("%w: %s", err, stderr)
			}
		}
		return out, err
	}
	return out, nil
}

func runCommandWithTimeout(timeout time.Duration) DirCommandRunner {
	return func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		return runCommandTimeout(ctx, timeout, dir, name, args...)
	}
}

func defaultDirCommandRunner(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	return runCommandTimeout(ctx, defaultCommandTimeout, dir, name, args...)
}

func wrapCmdOutputErr(out []byte, err error) error {
	msg := strings.TrimSpace(string(out))
	if msg != "" {
		return fmt.Errorf("%w: %s", err, msg)
	}
	return err
}

func runDevvmNetworkTargetCmd(ctx context.Context, run DirCommandRunner, vmDir, subcmd, target string) error {
	if strings.TrimSpace(vmDir) == "" {
		return fmt.Errorf("missing VM directory for target %s", target)
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("missing target")
	}
	if strings.HasPrefix(target, "-") {
		return fmt.Errorf("invalid target %q: must not start with '-'", target)
	}
	out, err := run(ctx, vmDir, "devvm", "network", subcmd, target, "--no-input")
	if err != nil {
		return wrapCmdOutputErr(out, err)
	}
	return nil
}

// Allow adds target to the VM's per-VM allowlist using --no-input in vmDir.
func (a *DevvmAllower) Allow(ctx context.Context, vmDir string, target string) error {
	return runDevvmNetworkTargetCmd(ctx, a.run, vmDir, "allow", target)
}
