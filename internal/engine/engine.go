package engine

import (
	"context"
	"encoding/json"
	"io"
	"sort"
	"sync"
)

// Engine coordinates VM discovery, log tailing, PendingRequest coalescing,
// desktop notifications, and NDJSON snapshot emission.
type Engine struct {
	discoverer VMDiscoverer
	notifier   Notifier
	out        io.Writer

	mu         sync.Mutex
	vmsByPath  map[string]VMInfo
	vms        []VMInfo
	tailer     *LogTailer
	pending    map[string]*PendingRequest
	lastEmitOk bool
}

// NewEngine constructs an Engine with injected discovery, notification, and snapshot output.
func NewEngine(discoverer VMDiscoverer, notifier Notifier, out io.Writer) *Engine {
	return &Engine{
		discoverer: discoverer,
		notifier:   notifier,
		out:        out,
		vmsByPath:  make(map[string]VMInfo),
		tailer:     NewLogTailer(),
		pending:    make(map[string]*PendingRequest),
	}
}

// RefreshVMs discovers allowlist VMs, attaches tailers to new logs, and emits a snapshot if changed.
func (e *Engine) RefreshVMs(ctx context.Context) error {
	vms, err := e.discoverer.Discover(ctx)
	if err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	newByPath := make(map[string]VMInfo, len(vms))
	changed := len(vms) != len(e.vms)
	for _, vm := range vms {
		newByPath[vm.LogPath] = vm
		if old, ok := e.vmsByPath[vm.LogPath]; !ok || old.Status != vm.Status || old.DisplayName != vm.DisplayName {
			changed = true
		}
		_ = e.tailer.Attach(vm.LogPath)
	}
	for oldPath := range e.vmsByPath {
		if _, ok := newByPath[oldPath]; !ok {
			e.tailer.Detach(oldPath)
			changed = true
		}
	}
	e.vmsByPath = newByPath
	e.vms = vms

	if changed || !e.lastEmitOk {
		e.emitSnapshotLocked()
	}
	return nil
}

// WatchedLogDirs returns the unique parent directories of all Watched VM logs.
func (e *Engine) WatchedLogPaths() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	paths := make([]string, 0, len(e.vms))
	for _, vm := range e.vms {
		paths = append(paths, vm.LogPath)
	}
	return paths
}

// PollOnce reads all newly appended log lines across Watched VMs and processes them.
func (e *Engine) PollOnce(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()

	anyUpdated := false
	for _, vm := range e.vms {
		lines := e.tailer.ReadNewLines(vm.LogPath)
		for _, line := range lines {
			if e.processLineLocked(ctx, vm, line) {
				anyUpdated = true
			}
		}
	}
	if anyUpdated {
		e.emitSnapshotLocked()
	}
}

// ProcessPath reads newly appended lines for a specific log path (e.g., on fsnotify event).
func (e *Engine) ProcessPath(ctx context.Context, path string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	vm, ok := e.vmsByPath[path]
	if !ok {
		return
	}
	anyUpdated := false
	for _, line := range e.tailer.ReadNewLines(path) {
		if e.processLineLocked(ctx, vm, line) {
			anyUpdated = true
		}
	}
	if anyUpdated {
		e.emitSnapshotLocked()
	}
}

// PendingCount returns the current number of unacted Pending Requests.
func (e *Engine) PendingCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.pending)
}

func (e *Engine) processLineLocked(ctx context.Context, vm VMInfo, line string) bool {
	var ev LogEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		return false
	}
	if ev.Event != "blocked" {
		return false
	}
	target := NormalizeTarget(NeutralizeMarkup(ev.Host), ev.Port)
	if target == "" {
		return false
	}

	key := vm.Name + "\x00" + target
	ts := NeutralizeMarkup(ev.Time)

	req, exists := e.pending[key]
	if !exists {
		req = &PendingRequest{
			Key:           key,
			VMName:        vm.Name,
			VMDisplayName: vm.DisplayName,
			Target:        target,
			HitCount:      1,
			FirstSeen:     ts,
			LastSeen:      ts,
		}
		e.pending[key] = req
	} else {
		req.HitCount++
		if ts != "" {
			req.LastSeen = ts
		}
	}

	if e.notifier != nil {
		if id, err := e.notifier.Send(ctx, *req); err == nil && id > 0 {
			req.NotifyID = id
		}
	}
	return true
}

func (e *Engine) emitSnapshotLocked() {
	if e.out == nil {
		return
	}
	reqs := make([]PendingRequest, 0, len(e.pending))
	for _, req := range e.pending {
		reqs = append(reqs, *req)
	}
	sort.Slice(reqs, func(i, j int) bool {
		if reqs[i].LastSeen != reqs[j].LastSeen {
			return reqs[i].LastSeen > reqs[j].LastSeen
		}
		return reqs[i].Key < reqs[j].Key
	})

	vmViews := make([]WatchedVMView, 0, len(e.vms))
	for _, vm := range e.vms {
		vmViews = append(vmViews, WatchedVMView{
			Name:        vm.Name,
			DisplayName: vm.DisplayName,
			Status:      vm.Status,
		})
	}

	snap := Snapshot{
		Type:            "snapshot",
		PendingCount:    len(reqs),
		PendingRequests: reqs,
		WatchedVMs:      vmViews,
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	_, err = e.out.Write(append(data, '\n'))
	e.lastEmitOk = (err == nil)
}
