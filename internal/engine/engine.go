package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// EngineOption configures optional dependencies on Engine.
type EngineOption func(*Engine)

// WithAllower sets the Allower used to execute `devvm network allow`.
func WithAllower(a Allower) EngineOption {
	return func(e *Engine) {
		e.allower = a
	}
}

// WithAllowedRuleManager sets the AllowedRuleManager used to list and remove per-VM Allowed Rules.
func WithAllowedRuleManager(m AllowedRuleManager) EngineOption {
	return func(e *Engine) {
		e.ruleManager = m
	}
}

// WithVMLifecycle sets the VMLifecycle used to start and stop devvms.
func WithVMLifecycle(l VMLifecycle) EngineOption {
	return func(e *Engine) {
		if l != nil {
			e.lifecycle = l
		}
	}
}

// WithSSHConfigCheck overrides the check for whether ~/.ssh/config includes devvm's ssh_config.
func WithSSHConfigCheck(fn func() bool) EngineOption {
	return func(e *Engine) {
		if fn != nil {
			e.sshConfigCheck = fn
		}
	}
}

// WithStateStore sets the StateStore used for atomic persistence.
func WithStateStore(s StateStore) EngineOption {
	return func(e *Engine) {
		e.stateStore = s
	}
}

// WithClock overrides the clock used for timestamps (e.g. mutedAt).
func WithClock(now func() time.Time) EngineOption {
	return func(e *Engine) {
		if now != nil {
			e.now = now
		}
	}
}

type stdinCommand struct {
	Cmd     string `json:"cmd"`
	VM      string `json:"vm"`
	Target  string `json:"target"`
	Ignored bool   `json:"ignored"`
}

// Engine coordinates VM discovery, log tailing, PendingRequest coalescing,
// desktop notifications, action handling, state persistence, and NDJSON snapshot emission.
type Engine struct {
	discoverer     VMDiscoverer
	notifier       Notifier
	allower        Allower
	ruleManager    AllowedRuleManager
	lifecycle      VMLifecycle
	stateStore     StateStore
	out            io.Writer
	now            func() time.Time
	sshConfigCheck func() bool

	mu                sync.Mutex
	rulesMu           sync.Mutex
	reconcileMu       sync.Mutex
	asyncMu           sync.Mutex
	asyncClosed       bool
	asyncWG           sync.WaitGroup
	vmsByPath         map[string]VMInfo
	vms               []VMInfo
	tailer            *LogTailer
	pending           map[string]*PendingRequest
	muted             map[string]MutedEntry
	ignoredVMs        map[string]bool
	allowedRules      []AllowedRule
	lifecycleInFlight map[string]string
	sshConfigReady    bool
	lastEmitOk        bool
}

// NewEngine constructs an Engine with injected discovery, notification, and snapshot output.
func NewEngine(discoverer VMDiscoverer, notifier Notifier, out io.Writer, opts ...EngineOption) *Engine {
	e := &Engine{
		discoverer:        discoverer,
		notifier:          notifier,
		allower:           NewDevvmAllower(nil),
		ruleManager:       NewDevvmRuleManager(nil),
		lifecycle:         NewDevvmLifecycle(nil),
		out:               out,
		now:               time.Now,
		sshConfigCheck:    DefaultSSHConfigReady,
		vmsByPath:         make(map[string]VMInfo),
		tailer:            NewLogTailer(),
		pending:           make(map[string]*PendingRequest),
		muted:             make(map[string]MutedEntry),
		ignoredVMs:        make(map[string]bool),
		lifecycleInFlight: make(map[string]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	e.sshConfigReady = e.sshConfigCheck()
	if e.stateStore != nil {
		if err := e.loadState(); err != nil {
			fmt.Fprintf(os.Stderr, "load state: %v\n", err)
		}
	}
	return e
}

const tierAllowlist = "allowlist"

func targetKey(vmName, target string) string {
	return vmName + "\x00" + target
}

func (e *Engine) isWatchedVMLocked(vm VMInfo) bool {
	return vm.Net == tierAllowlist && vm.LogPath != "" && !e.ignoredVMs[vm.Name]
}

func (e *Engine) loadState() error {
	st, err := e.stateStore.Load()
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, req := range st.PendingRequests {
		r := req
		if r.Key == "" {
			r.Key = targetKey(r.VMName, r.Target)
		}
		e.pending[r.Key] = &r
	}
	for _, m := range st.Muted {
		entry := m
		if entry.Key == "" {
			entry.Key = targetKey(entry.VMName, entry.Target)
		}
		e.muted[entry.Key] = entry
	}
	for _, vmName := range st.IgnoredVMs {
		if vmName != "" {
			e.ignoredVMs[vmName] = true
		}
	}
	return nil
}

// ReconcileVMs discovers all devvms, attaches tailers to non-ignored allowlist VMs,
// detaches removed/non-allowlist/ignored VMs, and emits a snapshot if changed.
func (e *Engine) ReconcileVMs(ctx context.Context) error {
	e.reconcileMu.Lock()
	defer e.reconcileMu.Unlock()

	vms, err := e.discoverer.Discover(ctx)
	if err != nil {
		return err
	}
	sshReady := e.sshConfigCheck()

	e.mu.Lock()
	defer e.mu.Unlock()

	oldByName := make(map[string]VMInfo, len(e.vms))
	for _, vm := range e.vms {
		oldByName[vm.Name] = vm
	}

	newByPath := make(map[string]VMInfo, len(vms))
	changed := len(vms) != len(e.vms) || sshReady != e.sshConfigReady
	e.sshConfigReady = sshReady
	for i, vm := range vms {
		old, ok := oldByName[vm.Name]
		if !ok || old.Status != vm.Status || old.DisplayName != vm.DisplayName || old.Folder != vm.Folder || old.Net != vm.Net || old.LogPath != vm.LogPath {
			changed = true
		} else if i < len(e.vms) && e.vms[i].Name != vm.Name {
			changed = true
		}

		if e.isWatchedVMLocked(vm) {
			newByPath[vm.LogPath] = vm
			if _, wasWatched := e.vmsByPath[vm.LogPath]; !wasWatched {
				changed = true
			}
			_ = e.tailer.Attach(vm.LogPath)
		}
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

// WatchedLogPaths returns the log file paths of all actively Watched VMs.
func (e *Engine) WatchedLogPaths() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	paths := make([]string, 0, len(e.vmsByPath))
	for _, vm := range e.vms {
		if e.isWatchedVMLocked(vm) {
			paths = append(paths, vm.LogPath)
		}
	}
	return paths
}

// PollOnce reads all newly appended log lines across Watched VMs and processes them.
func (e *Engine) PollOnce(ctx context.Context) {
	e.mu.Lock()
	vms := slices.Clone(e.vms)
	e.mu.Unlock()
	e.processVMs(ctx, vms)
}

// ProcessPath reads newly appended lines for a specific log path (e.g., on fsnotify event).
func (e *Engine) ProcessPath(ctx context.Context, path string) {
	e.mu.Lock()
	vm, ok := e.vmsByPath[path]
	e.mu.Unlock()
	if !ok {
		return
	}
	e.processVMs(ctx, []VMInfo{vm})
}

func (e *Engine) processVMs(ctx context.Context, vms []VMInfo) {
	e.mu.Lock()
	var toNotify []PendingRequest
	anyUpdated := false
	for _, vm := range vms {
		for _, line := range e.tailer.ReadNewLines(vm.LogPath) {
			updated, notifyReq := e.processLineLocked(vm, line)
			if updated {
				anyUpdated = true
			}
			if notifyReq != nil {
				toNotify = append(toNotify, *notifyReq)
			}
		}
	}
	if anyUpdated {
		e.persistLocked()
		e.emitSnapshotLocked()
	}
	e.mu.Unlock()

	e.sendNotifications(ctx, toNotify)
}

// HandleCommandLine parses and executes a single NDJSON command from stdin.
func (e *Engine) HandleCommandLine(ctx context.Context, line string) {
	cmd, ok := parseCommandLine(line)
	if !ok {
		return
	}
	e.executeCommand(ctx, cmd)
}

// HandleCommandLineAsync handles a stdin command, running slow VM lifecycle
// commands in the background so other commands are not blocked.
func (e *Engine) HandleCommandLineAsync(ctx context.Context, line string) {
	cmd, ok := parseCommandLine(line)
	if !ok {
		return
	}
	switch cmd.Cmd {
	case "start_vm", "startVm", "stop_vm", "stopVm":
		e.asyncMu.Lock()
		if e.asyncClosed {
			e.asyncMu.Unlock()
			return
		}
		e.asyncWG.Add(1)
		e.asyncMu.Unlock()
		go func() {
			defer e.asyncWG.Done()
			e.executeCommand(ctx, cmd)
		}()
	default:
		e.executeCommand(ctx, cmd)
	}
}

// Wait prevents new async commands from starting and blocks until all
// background commands launched via HandleCommandLineAsync finish.
func (e *Engine) Wait() {
	e.asyncMu.Lock()
	e.asyncClosed = true
	e.asyncMu.Unlock()
	e.asyncWG.Wait()
}

func parseCommandLine(line string) (stdinCommand, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return stdinCommand{}, false
	}
	var cmd stdinCommand
	if err := json.Unmarshal([]byte(trimmed), &cmd); err != nil {
		fmt.Fprintf(os.Stderr, "invalid stdin command: %v\n", err)
		return stdinCommand{}, false
	}
	return cmd, true
}

func (e *Engine) executeCommand(ctx context.Context, cmd stdinCommand) {
	switch cmd.Cmd {
	case "allow":
		_ = e.Allow(ctx, cmd.VM, cmd.Target)
	case "mute":
		e.Mute(cmd.VM, cmd.Target)
	case "unmute":
		e.Unmute(cmd.VM, cmd.Target)
	case "remove_allowed":
		_ = e.RemoveAllowedRule(ctx, cmd.VM, cmd.Target)
	case "refresh_allowed":
		_ = e.RefreshAllowedRules(ctx)
	case "set_vm_ignored", "setVmIgnored":
		e.SetVMIgnored(cmd.VM, cmd.Ignored)
	case "start_vm", "startVm":
		_ = e.StartVM(ctx, cmd.VM)
	case "stop_vm", "stopVm":
		_ = e.StopVM(ctx, cmd.VM)
	default:
		fmt.Fprintf(os.Stderr, "unknown stdin command: %q\n", cmd.Cmd)
	}
}

// Allow runs `devvm network allow <target> --no-input` in the VM's folder and clears its PendingRequest on success.
// On failure, the PendingRequest is retained and an error notification is sent.
func (e *Engine) Allow(ctx context.Context, vmName, target string) error {
	vmName = strings.TrimSpace(vmName)
	target = strings.TrimSpace(target)
	if vmName == "" || target == "" {
		return fmt.Errorf("allow requires vm and target")
	}

	e.mu.Lock()
	vmDir, displayName := e.resolveVMDirLocked(vmName)
	key := targetKey(vmName, target)
	if req, ok := e.pending[key]; ok && req.VMDisplayName != "" {
		displayName = req.VMDisplayName
	}
	e.mu.Unlock()

	err := e.allower.Allow(ctx, vmDir, target)
	if err != nil {
		e.notifyError(ctx, fmt.Sprintf("Allow failed: %s", displayName), fmt.Sprintf("Could not allow %s: %v", target, err))
		return err
	}

	e.mu.Lock()
	delete(e.pending, key)
	e.persistLocked()
	e.mu.Unlock()

	if e.ruleManager != nil {
		_, _ = e.collectAllowedRules(ctx)
	}

	e.mu.Lock()
	e.emitSnapshotLocked()
	e.mu.Unlock()
	return nil
}

// StartVM starts a devvm in its project folder and refreshes discovered statuses.
func (e *Engine) StartVM(ctx context.Context, vmName string) error {
	return e.runVMLifecycle(ctx, vmName, e.lifecycle.Start, "Start", "starting")
}

// StopVM stops a devvm in its project folder and refreshes discovered statuses.
func (e *Engine) StopVM(ctx context.Context, vmName string) error {
	return e.runVMLifecycle(ctx, vmName, e.lifecycle.Stop, "Stop", "stopping")
}

func (e *Engine) runVMLifecycle(ctx context.Context, vmName string, action func(context.Context, string) error, verb, inFlightState string) error {
	vmName = strings.TrimSpace(vmName)
	if vmName == "" {
		return fmt.Errorf("vm lifecycle requires vm name")
	}
	e.mu.Lock()
	if e.lifecycleInFlight[vmName] != "" {
		e.mu.Unlock()
		return nil
	}
	vmDir, displayName := e.resolveVMDirLocked(vmName)
	if vmDir == "" {
		e.mu.Unlock()
		err := fmt.Errorf("unknown VM directory for %s", vmName)
		e.notifyError(ctx, fmt.Sprintf("%s failed: %s", verb, displayName), fmt.Sprintf("Could not %s %s: %v", strings.ToLower(verb), displayName, err))
		return err
	}
	e.lifecycleInFlight[vmName] = inFlightState
	e.emitSnapshotLocked()
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.lifecycleInFlight, vmName)
		e.emitSnapshotLocked()
		e.mu.Unlock()
	}()

	if err := action(ctx, vmDir); err != nil {
		e.notifyError(ctx, fmt.Sprintf("%s failed: %s", verb, displayName), fmt.Sprintf("Could not %s %s: %v", strings.ToLower(verb), displayName, err))
		return err
	}
	if err := e.ReconcileVMs(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile vms: %v\n", err)
		return err
	}
	return nil
}

// RefreshAllowedRules queries per-VM custom Allowed Rules across all discovered VMs and emits a snapshot if changed.
func (e *Engine) RefreshAllowedRules(ctx context.Context) error {
	changed, err := e.collectAllowedRules(ctx)
	if changed {
		e.mu.Lock()
		e.emitSnapshotLocked()
		e.mu.Unlock()
	}
	return err
}

func (e *Engine) collectAllowedRules(ctx context.Context) (bool, error) {
	if e.ruleManager == nil {
		return false, nil
	}
	e.rulesMu.Lock()
	defer e.rulesMu.Unlock()

	e.mu.Lock()
	vms := append([]VMInfo(nil), e.vms...)
	prevByVM := make(map[string][]AllowedRule)
	for _, r := range e.allowedRules {
		prevByVM[r.VMName] = append(prevByVM[r.VMName], r)
	}
	e.mu.Unlock()

	var firstErr error
	var collected []AllowedRule
	for _, vm := range vms {
		displayName := vm.DisplayName
		if displayName == "" {
			displayName = vm.Name
		}
		targets, err := e.ruleManager.ListAllowedRules(ctx, vm)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			collected = append(collected, prevByVM[vm.Name]...)
			continue
		}
		for _, target := range targets {
			collected = append(collected, AllowedRule{
				Key:           targetKey(vm.Name, target),
				VMName:        vm.Name,
				VMDisplayName: displayName,
				Target:        target,
			})
		}
	}

	sort.Slice(collected, func(i, j int) bool {
		if collected[i].VMDisplayName != collected[j].VMDisplayName {
			return collected[i].VMDisplayName < collected[j].VMDisplayName
		}
		if collected[i].VMName != collected[j].VMName {
			return collected[i].VMName < collected[j].VMName
		}
		return collected[i].Target < collected[j].Target
	})

	e.mu.Lock()
	changed := !slices.Equal(e.allowedRules, collected)
	if changed {
		e.allowedRules = collected
	}
	e.mu.Unlock()
	return changed, firstErr
}

// RemoveAllowedRule runs `devvm network rm <target> --no-input` in the VM's folder and refreshes Allowed Rules on success.
// On failure, the rule stays visible and an error notification is sent.
func (e *Engine) RemoveAllowedRule(ctx context.Context, vmName, target string) error {
	vmName = strings.TrimSpace(vmName)
	target = strings.TrimSpace(target)
	if vmName == "" || target == "" {
		return fmt.Errorf("remove_allowed requires vm and target")
	}

	e.mu.Lock()
	vmDir, displayName := e.resolveVMDirLocked(vmName)
	e.mu.Unlock()

	if err := e.ruleManager.RemoveAllowedRule(ctx, vmDir, target); err != nil {
		e.notifyError(ctx, fmt.Sprintf("Remove rule failed: %s", displayName), fmt.Sprintf("Could not remove %s: %v", target, err))
		return err
	}

	if err := e.RefreshAllowedRules(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "refresh allowed rules: %v\n", err)
	}
	return nil
}

func (e *Engine) notifyError(ctx context.Context, title, body string) {
	if e.notifier != nil {
		_ = e.notifier.SendError(ctx, title, body)
	}
}

func (e *Engine) resolveVMDirLocked(vmName string) (string, string) {
	displayName := vmName
	for _, vm := range e.vms {
		if vm.Name == vmName {
			if vm.DisplayName != "" {
				displayName = vm.DisplayName
			}
			return vm.Folder, displayName
		}
	}
	return "", displayName
}

// SetVMIgnored marks or unmarks a VM as an Ignored VM, persists the state,
// detaches or resumes EOF log tailing, and emits an updated snapshot.
func (e *Engine) SetVMIgnored(vmName string, ignored bool) {
	vmName = strings.TrimSpace(vmName)
	if vmName == "" {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if ignored {
		e.ignoredVMs[vmName] = true
		for _, vm := range e.vms {
			if vm.Name == vmName && vm.LogPath != "" {
				e.tailer.Detach(vm.LogPath)
				delete(e.vmsByPath, vm.LogPath)
			}
		}
	} else {
		delete(e.ignoredVMs, vmName)
		for _, vm := range e.vms {
			if vm.Name == vmName && e.isWatchedVMLocked(vm) {
				e.vmsByPath[vm.LogPath] = vm
				_ = e.tailer.Attach(vm.LogPath)
			}
		}
	}

	e.persistLocked()
	e.emitSnapshotLocked()
}

// PendingCount returns the current number of unacted Pending Requests.
func (e *Engine) PendingCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.pending)
}

func (e *Engine) processLineLocked(vm VMInfo, line string) (bool, *PendingRequest) {
	if e.ignoredVMs[vm.Name] {
		return false, nil
	}

	var ev LogEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		return false, nil
	}

	target := NormalizeTarget(NeutralizeMarkup(ev.Host), ev.Port)
	if target == "" {
		return false, nil
	}
	key := targetKey(vm.Name, target)

	switch ev.Event {
	case "tunnel", "intercept", "forward":
		if _, exists := e.pending[key]; exists {
			delete(e.pending, key)
			return true, nil
		}
		return false, nil
	case "blocked":
		if _, isMuted := e.muted[key]; isMuted {
			return false, nil
		}
	default:
		return false, nil
	}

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

	reqCopy := *req
	return true, &reqCopy
}

func (e *Engine) sendNotifications(ctx context.Context, toNotify []PendingRequest) {
	if e.notifier == nil || len(toNotify) == 0 {
		return
	}
	latestIDs := make(map[string]uint32)
	for _, reqCopy := range toNotify {
		if reqCopy.NotifyID == 0 {
			if id, ok := latestIDs[reqCopy.Key]; ok {
				reqCopy.NotifyID = id
			}
		}
		notifyCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		id, err := e.notifier.Send(notifyCtx, reqCopy)
		cancel()
		if err != nil || id == 0 {
			continue
		}
		latestIDs[reqCopy.Key] = id
		e.mu.Lock()
		if req, ok := e.pending[reqCopy.Key]; ok && req.NotifyID != id {
			req.NotifyID = id
			e.persistLocked()
		}
		e.mu.Unlock()
	}
}

func (e *Engine) snapshotDataLocked() ([]PendingRequest, []MutedEntry, []string) {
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

	muted := make([]MutedEntry, 0, len(e.muted))
	for _, m := range e.muted {
		muted = append(muted, m)
	}
	sort.Slice(muted, func(i, j int) bool {
		return muted[i].Key < muted[j].Key
	})

	ignored := make([]string, 0, len(e.ignoredVMs))
	for vmName := range e.ignoredVMs {
		ignored = append(ignored, vmName)
	}
	sort.Strings(ignored)

	return reqs, muted, ignored
}

func (e *Engine) persistLocked() {
	if e.stateStore == nil {
		return
	}
	reqs, muted, ignored := e.snapshotDataLocked()
	if err := e.stateStore.Save(PersistedState{
		Version:         1,
		PendingRequests: reqs,
		Muted:           muted,
		IgnoredVMs:      ignored,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "persist state: %v\n", err)
	}
}

func (e *Engine) emitSnapshotLocked() {
	if e.out == nil {
		return
	}
	reqs, muted, ignored := e.snapshotDataLocked()

	allVMs := make([]VMView, 0, len(e.vms))
	for _, vm := range e.vms {
		allVMs = append(allVMs, VMView{
			Name:            vm.Name,
			DisplayName:     vm.DisplayName,
			Net:             vm.Net,
			Status:          vm.Status,
			Ignored:         e.ignoredVMs[vm.Name],
			LifecycleAction: e.lifecycleInFlight[vm.Name],
		})
	}

	allowed := make([]AllowedRule, len(e.allowedRules))
	copy(allowed, e.allowedRules)

	snap := Snapshot{
		Type:            "snapshot",
		PendingCount:    len(reqs),
		PendingRequests: reqs,
		VMs:             allVMs,
		Muted:           muted,
		IgnoredVMs:      ignored,
		AllowedRules:    allowed,
		SSHConfigReady:  e.sshConfigReady,
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	_, err = e.out.Write(append(data, '\n'))
	e.lastEmitOk = (err == nil)
}
