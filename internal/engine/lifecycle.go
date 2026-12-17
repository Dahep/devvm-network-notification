package engine

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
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

// DefaultSSHConfigReady reports whether ~/.ssh/config includes devvm's ssh_config.
func DefaultSSHConfigReady() bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	return HasDevvmSSHConfigInclude(
		filepath.Join(home, ".ssh", "config"),
		filepath.Join(home, ".local", "share", "devvm", "ssh_config"),
		home,
	)
}

// HasDevvmSSHConfigInclude checks whether sshConfigPath contains an active
// OpenSSH Include directive referencing devvmSSHConfigPath.
func HasDevvmSSHConfigInclude(sshConfigPath, devvmSSHConfigPath, homeDir string) bool {
	f, err := os.Open(sshConfigPath)
	if err != nil {
		return false
	}
	defer f.Close()

	want := filepath.Clean(devvmSSHConfigPath)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "include") {
			continue
		}
		for _, tok := range fields[1:] {
			if strings.HasPrefix(tok, "#") {
				break
			}
			p := strings.Trim(tok, `"`)
			if strings.HasPrefix(p, "~/") && homeDir != "" {
				p = filepath.Join(homeDir, p[2:])
			}
			if filepath.Clean(p) == want {
				return true
			}
		}
	}
	return false
}
