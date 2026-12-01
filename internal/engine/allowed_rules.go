package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

type devvmNetworkJSON struct {
	Version   int                   `json:"version"`
	Policy    string                `json:"policy"`
	Allowlist []devvmAllowlistEntry `json:"allowlist"`
}

type devvmAllowlistEntry struct {
	Builtin string   `json:"builtin"`
	File    string   `json:"file"`
	Rules   []string `json:"rules"`
}

// DevvmRuleManager reads and removes per-VM custom Allowed Rules via the devvm CLI.
type DevvmRuleManager struct {
	run DirCommandRunner
}

// NewDevvmRuleManager constructs a DevvmRuleManager. If run is nil, exec.CommandContext is used.
func NewDevvmRuleManager(run DirCommandRunner) *DevvmRuleManager {
	if run == nil {
		run = defaultDirCommandRunner
	}
	return &DevvmRuleManager{run: run}
}

// ListAllowedRules runs `devvm network --json --no-input` in vm.Folder and returns per-VM custom Allowed Rules.
func (m *DevvmRuleManager) ListAllowedRules(ctx context.Context, vm VMInfo) ([]string, error) {
	if strings.TrimSpace(vm.Folder) == "" {
		return nil, fmt.Errorf("missing VM directory for %s", vm.Name)
	}
	out, err := m.run(ctx, vm.Folder, "devvm", "network", "--json", "--no-input")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	return ParseAllowedRules(out, vm)
}

// RemoveAllowedRule runs `devvm network rm <target> --no-input` in vmDir.
func (m *DevvmRuleManager) RemoveAllowedRule(ctx context.Context, vmDir string, target string) error {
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
	out, err := m.run(ctx, vmDir, "devvm", "network", "rm", target, "--no-input")
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

// ParseAllowedRules extracts per-VM custom Allowed Rules from `devvm network --json` output,
// strictly excluding built-in and shared-layer policies.
func ParseAllowedRules(raw []byte, vm VMInfo) ([]string, error) {
	var parsed devvmNetworkJSON
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse devvm network --json: %w", err)
	}

	seen := make(map[string]bool)
	var rules []string
	for _, entry := range parsed.Allowlist {
		if strings.TrimSpace(entry.Builtin) != "" || strings.TrimSpace(entry.File) == "" {
			continue
		}
		if !isPerVMPolicyFile(entry.File, vm) {
			continue
		}
		for _, r := range entry.Rules {
			target := NeutralizeMarkup(r)
			if target == "" || seen[target] {
				continue
			}
			seen[target] = true
			rules = append(rules, target)
		}
	}
	return rules, nil
}

func isPerVMPolicyFile(filePath string, vm VMInfo) bool {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return false
	}
	cleanFile := filepath.Clean(trimmed)

	if strings.TrimSpace(vm.StateDir) != "" {
		expected := filepath.Clean(filepath.Join(vm.StateDir, "policy"))
		return cleanFile == expected
	}
	if strings.TrimSpace(vm.LogPath) != "" &&
		filepath.Base(vm.LogPath) == "network.jsonl" &&
		filepath.Base(filepath.Dir(vm.LogPath)) == "logs" {
		expected := filepath.Clean(filepath.Join(filepath.Dir(filepath.Dir(vm.LogPath)), "policy"))
		return cleanFile == expected
	}
	return false
}
