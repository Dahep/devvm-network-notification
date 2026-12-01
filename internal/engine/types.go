package engine

import "context"

// CommandRunner executes an external command with explicit argv and returns stdout.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// VMInfo describes a discovered devvm instance.
type VMInfo struct {
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	DisplayName string `json:"displayName"`
	Net         string `json:"net"`
	Folder      string `json:"folder"`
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
	WatchedVMs      []WatchedVMView  `json:"watchedVMs"`
}

// VMDiscoverer discovers Watched VMs (allowlist-tier devvms).
type VMDiscoverer interface {
	Discover(ctx context.Context) ([]VMInfo, error)
}

// Notifier sends or updates a desktop notification for a PendingRequest.
type Notifier interface {
	Send(ctx context.Context, req PendingRequest) (uint32, error)
}
