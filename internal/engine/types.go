package engine

import "context"

// CommandRunner executes an external command with explicit argv and returns stdout.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// DirCommandRunner executes an external command in a specific working directory.
type DirCommandRunner func(ctx context.Context, dir string, name string, args ...string) ([]byte, error)

// VMInfo describes a discovered devvm instance.
type VMInfo struct {
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	DisplayName string `json:"displayName"`
	Net         string `json:"net"`
	Folder      string `json:"folder"`
	StateDir    string `json:"stateDir,omitempty"`
	LogPath     string `json:"logPath"`
	Status      string `json:"status"`
}

// LogEvent represents one line from a devvm logs/network.jsonl file.
type LogEvent struct {
	Time   string `json:"time"`
	VM     string `json:"vm"`
	Event  string `json:"event"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Method string `json:"method"`
	Reason string `json:"reason"`
}

// PendingRequest represents an unacted (Watched VM, Target) pair.
type PendingRequest struct {
	Key           string `json:"key"`
	VMName        string `json:"vmName"`
	VMDisplayName string `json:"vmDisplayName"`
	Target        string `json:"target"`
	HitCount      int    `json:"hitCount"`
	FirstSeen     string `json:"firstSeen"`
	LastSeen      string `json:"lastSeen"`
	NotifyID      uint32 `json:"notifyId"`
}

// MutedEntry represents a plugin-local muted (Watched VM, Target) pair.
type MutedEntry struct {
	Key           string `json:"key"`
	VMName        string `json:"vmName"`
	VMDisplayName string `json:"vmDisplayName"`
	Target        string `json:"target"`
	MutedAt       string `json:"mutedAt"`
}

// AllowedRule represents a per-VM custom allowlist rule from a VM's devvm policy file.
type AllowedRule struct {
	Key           string `json:"key"`
	VMName        string `json:"vmName"`
	VMDisplayName string `json:"vmDisplayName"`
	Target        string `json:"target"`
}

// VMView is the serialized view of a discovered devvm in a Snapshot.
type VMView struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Net         string `json:"net"`
	Status      string `json:"status"`
	Ignored     bool   `json:"ignored"`
}

// WatchedVMView is the serialized view of a Watched VM in a Snapshot.
type WatchedVMView struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Status      string `json:"status"`
}

// Snapshot is emitted as NDJSON on stdout whenever engine state changes or on startup.
type Snapshot struct {
	Type            string           `json:"type"`
	PendingCount    int              `json:"pendingCount"`
	PendingRequests []PendingRequest `json:"pendingRequests"`
	VMs             []VMView         `json:"vms"`
	WatchedVMs      []WatchedVMView  `json:"watchedVMs"`
	Muted           []MutedEntry     `json:"muted"`
	IgnoredVMs      []string         `json:"ignoredVms"`
	AllowedRules    []AllowedRule    `json:"allowedRules"`
}

// PersistedState is the on-disk schema for plugin-local state.
type PersistedState struct {
	Version         int              `json:"version"`
	PendingRequests []PendingRequest `json:"pendingRequests"`
	Muted           []MutedEntry     `json:"muted"`
	IgnoredVMs      []string         `json:"ignoredVms"`
}

// VMDiscoverer discovers Watched VMs (allowlist-tier devvms).
type VMDiscoverer interface {
	Discover(ctx context.Context) ([]VMInfo, error)
}

// Notifier sends or updates a desktop notification for a PendingRequest.
type Notifier interface {
	Send(ctx context.Context, req PendingRequest) (uint32, error)
	SendError(ctx context.Context, title, body string) error
}

// Allower adds a Target to a VM's per-VM devvm allowlist.
type Allower interface {
	Allow(ctx context.Context, vmDir string, target string) error
}

// AllowedRuleManager reads and removes per-VM custom Allowed Rules via devvm.
type AllowedRuleManager interface {
	ListAllowedRules(ctx context.Context, vm VMInfo) ([]string, error)
	RemoveAllowedRule(ctx context.Context, vmDir string, target string) error
}

// StateStore loads and atomically persists plugin-local state.
type StateStore interface {
	Load() (PersistedState, error)
	Save(state PersistedState) error
}
