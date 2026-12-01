package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type devvmLsOutput struct {
	Version int           `json:"version"`
	VMs     []devvmLsItem `json:"vms"`
}

type devvmLsItem struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Net    string `json:"net"`
	Folder string `json:"folder"`
}

type vmJSONFile struct {
	Name  string `json:"name"`
	Alias string `json:"alias"`
	Dir   string `json:"dir"`
}

// DevvmDiscoverer discovers allowlist-tier devvms using `devvm ls --json` and vm.json metadata.
type DevvmDiscoverer struct {
	vmsDir string
	run    CommandRunner
}

// NewDevvmDiscoverer constructs a DevvmDiscoverer. If run is nil, exec.CommandContext is used.
func NewDevvmDiscoverer(vmsDir string, run CommandRunner) *DevvmDiscoverer {
	if run == nil {
		run = defaultCommandRunner
	}
	return &DevvmDiscoverer{
		vmsDir: vmsDir,
		run:    run,
	}
}

func defaultCommandRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}

// Discover lists all local devvms across all network tiers and resolves each VM's metadata and log path.
func (d *DevvmDiscoverer) Discover(ctx context.Context) ([]VMInfo, error) {
	raw, err := d.run(ctx, "devvm", "ls", "--json", "--no-input")
	if err != nil {
		return nil, fmt.Errorf("devvm ls --json: %w", err)
	}

	var parsed devvmLsOutput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse devvm ls --json: %w", err)
	}

	metaByName := d.loadVMMetadata()
	result := make([]VMInfo, 0, len(parsed.VMs))
	for _, item := range parsed.VMs {
		name := NeutralizeMarkup(item.Name)
		meta := metaByName[item.Name]
		folder := item.Folder
		if folder == "" {
			folder = meta.dir
		}
		result = append(result, VMInfo{
			Name:        name,
			Alias:       NeutralizeMarkup(meta.alias),
			DisplayName: ResolveDisplayName(meta.alias, folder, name),
			Net:         NeutralizeMarkup(item.Net),
			Folder:      folder,
			StateDir:    meta.stateDir,
			LogPath:     meta.logPath,
			Status:      NeutralizeMarkup(item.Status),
		})
	}
	return result, nil
}

type vmMeta struct {
	alias    string
	dir      string
	stateDir string
	logPath  string
}

func (d *DevvmDiscoverer) loadVMMetadata() map[string]vmMeta {
	out := make(map[string]vmMeta)
	entries, err := os.ReadDir(d.vmsDir)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		vmDir := filepath.Join(d.vmsDir, entry.Name())
		data, err := os.ReadFile(filepath.Join(vmDir, "vm.json"))
		if err != nil {
			continue
		}
		var parsed vmJSONFile
		if err := json.Unmarshal(data, &parsed); err != nil || parsed.Name == "" {
			continue
		}
		out[parsed.Name] = vmMeta{
			alias:    parsed.Alias,
			dir:      parsed.Dir,
			stateDir: vmDir,
			logPath:  filepath.Join(vmDir, "logs", "network.jsonl"),
		}
	}
	return out
}
