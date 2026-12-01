package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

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

func defaultDirCommandRunner(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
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

// Allow adds target to the VM's per-VM allowlist using --no-input in vmDir.
func (a *DevvmAllower) Allow(ctx context.Context, vmDir string, target string) error {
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
	out, err := a.run(ctx, vmDir, "devvm", "network", "allow", target, "--no-input")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
