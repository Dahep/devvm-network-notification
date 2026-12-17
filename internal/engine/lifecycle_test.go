package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type lifecycleCall struct {
	dir  string
	args []string
}

func TestDevvmLifecycleRunsDevvmInVMFolder(t *testing.T) {
	var calls []lifecycleCall
	lifecycle := NewDevvmLifecycle(func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		if name != "devvm" {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		calls = append(calls, lifecycleCall{dir: dir, args: slices.Clone(args)})
		return nil, nil
	})

	ctx := context.Background()
	if err := lifecycle.Start(ctx, "/work/personal"); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if err := lifecycle.Stop(ctx, "/work/personal"); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	want := []lifecycleCall{
		{dir: "/work/personal", args: []string{"host", "--no-input", "--here"}},
		{dir: "/work/personal", args: []string{"stop", "--no-input", "--here"}},
	}
	if !slices.EqualFunc(calls, want, func(a, b lifecycleCall) bool {
		return a.dir == b.dir && slices.Equal(a.args, b.args)
	}) {
		t.Fatalf("unexpected lifecycle calls:\n got: %+v\nwant: %+v", calls, want)
	}

	if err := lifecycle.Start(ctx, ""); err == nil {
		t.Fatal("expected error for missing VM directory")
	}
}

type stubLifecycle struct {
	calls    []lifecycleCall
	onStart  func()
	onStop   func()
	startErr error
	stopErr  error
}

func (s *stubLifecycle) Start(ctx context.Context, vmDir string) error {
	s.calls = append(s.calls, lifecycleCall{dir: vmDir, args: []string{"start"}})
	if s.startErr != nil {
		return s.startErr
	}
	if s.onStart != nil {
		s.onStart()
	}
	return nil
}

func (s *stubLifecycle) Stop(ctx context.Context, vmDir string) error {
	s.calls = append(s.calls, lifecycleCall{dir: vmDir, args: []string{"stop"}})
	if s.stopErr != nil {
		return s.stopErr
	}
	if s.onStop != nil {
		s.onStop()
	}
	return nil
}

type errorNotifier struct {
	errors []string
}

func (n *errorNotifier) Send(ctx context.Context, req PendingRequest) (uint32, error) {
	return 0, nil
}

func (n *errorNotifier) SendError(ctx context.Context, title, body string) error {
	n.errors = append(n.errors, title+" | "+body)
	return nil
}

func TestEngineStartStopVMReconcilesStatus(t *testing.T) {
	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", Status: "Stopped"},
			{Name: "vm2", DisplayName: "bridge", Net: "open", Folder: "/work/bridge", Status: "Running"},
		},
	}
	lifecycle := &stubLifecycle{
		onStart: func() { disc.vms[0].Status = "Running" },
		onStop:  func() { disc.vms[1].Status = "Stopped" },
	}
	notifier := &stubNotifier{}
	var out bytes.Buffer
	eng := NewEngine(disc, notifier, &out, WithVMLifecycle(lifecycle))
	ctx := context.Background()
	if err := eng.ReconcileVMs(ctx); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	eng.HandleCommandLine(ctx, `{"cmd":"start_vm","vm":"vm1"}`)
	if len(lifecycle.calls) != 1 || lifecycle.calls[0].dir != "/work/personal" || lifecycle.calls[0].args[0] != "start" {
		t.Fatalf("unexpected start calls: %+v", lifecycle.calls)
	}
	if got := lastSnapshotStatus(t, out.String(), "vm1"); got != "Running" {
		t.Fatalf("expected vm1 Running after start, got %q", got)
	}

	eng.HandleCommandLine(ctx, `{"cmd":"stop_vm","vm":"vm2"}`)
	if len(lifecycle.calls) != 2 || lifecycle.calls[1].dir != "/work/bridge" || lifecycle.calls[1].args[0] != "stop" {
		t.Fatalf("unexpected stop calls: %+v", lifecycle.calls)
	}
	if got := lastSnapshotStatus(t, out.String(), "vm2"); got != "Stopped" {
		t.Fatalf("expected vm2 Stopped after stop, got %q", got)
	}

	if err := eng.StartVM(ctx, "missing"); err == nil {
		t.Fatal("expected error for unknown VM")
	}
	if len(lifecycle.calls) != 2 {
		t.Fatalf("unknown VM must not run lifecycle command: %+v", lifecycle.calls)
	}
}

func TestEngineStartVMFailureNotifies(t *testing.T) {
	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", Status: "Stopped"},
		},
	}
	lifecycle := &stubLifecycle{startErr: errors.New("boom")}
	notifier := &errorNotifier{}
	var out bytes.Buffer
	eng := NewEngine(disc, notifier, &out, WithVMLifecycle(lifecycle))
	ctx := context.Background()
	if err := eng.ReconcileVMs(ctx); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	if err := eng.StartVM(ctx, "vm1"); err == nil {
		t.Fatal("expected StartVM error")
	}
	if len(notifier.errors) != 1 {
		t.Fatalf("expected 1 error notification, got %v", notifier.errors)
	}
	msg := notifier.errors[0]
	if !strings.Contains(msg, "Start failed: personal") || !strings.Contains(msg, "Could not start personal: boom") {
		t.Fatalf("unexpected error notification: %q", msg)
	}
	if got := lastSnapshotVM(t, out.String(), "vm1"); got.LifecycleAction != "" {
		t.Fatalf("expected lifecycleAction cleared after failure, got %+v", got)
	}

	// Failure must release the in-flight slot so a subsequent retry can run.
	lifecycle.startErr = nil
	if err := eng.StartVM(ctx, "vm1"); err != nil {
		t.Fatalf("expected retry after failure to succeed, got: %v", err)
	}
	if len(lifecycle.calls) != 2 {
		t.Fatalf("expected 2 start attempts, got %d", len(lifecycle.calls))
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type syncDiscoverer struct {
	mu  sync.Mutex
	vms []VMInfo
}

func (s *syncDiscoverer) Discover(ctx context.Context) ([]VMInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.vms), nil
}

func (s *syncDiscoverer) setStatus(vmName, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.vms {
		if s.vms[i].Name == vmName {
			s.vms[i].Status = status
		}
	}
}

type blockingLifecycle struct {
	mu          sync.Mutex
	calls       []lifecycleCall
	startGate   chan struct{}
	stopGate    chan struct{}
	startedVM1  chan struct{}
	stoppedVM2  chan struct{}
	onStartDone func(vmDir string)
	onStopDone  func(vmDir string)
}

func (b *blockingLifecycle) Start(ctx context.Context, vmDir string) error {
	b.mu.Lock()
	b.calls = append(b.calls, lifecycleCall{dir: vmDir, args: []string{"start"}})
	b.mu.Unlock()
	if b.startedVM1 != nil {
		select {
		case b.startedVM1 <- struct{}{}:
		default:
		}
	}
	<-b.startGate
	if b.onStartDone != nil {
		b.onStartDone(vmDir)
	}
	return nil
}

func (b *blockingLifecycle) Stop(ctx context.Context, vmDir string) error {
	b.mu.Lock()
	b.calls = append(b.calls, lifecycleCall{dir: vmDir, args: []string{"stop"}})
	b.mu.Unlock()
	if b.stoppedVM2 != nil {
		select {
		case b.stoppedVM2 <- struct{}{}:
		default:
		}
	}
	<-b.stopGate
	if b.onStopDone != nil {
		b.onStopDone(vmDir)
	}
	return nil
}

func TestEngineHandleCommandLineAsyncDedupAndBusySnapshot(t *testing.T) {
	disc := &syncDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", Status: "Stopped"},
			{Name: "vm2", DisplayName: "bridge", Net: "open", Folder: "/work/bridge", Status: "Running"},
		},
	}
	lifecycle := &blockingLifecycle{
		startGate:  make(chan struct{}),
		stopGate:   make(chan struct{}),
		startedVM1: make(chan struct{}, 1),
		stoppedVM2: make(chan struct{}, 1),
		onStartDone: func(vmDir string) {
			if vmDir == "/work/personal" {
				disc.setStatus("vm1", "Running")
			}
		},
		onStopDone: func(vmDir string) {
			if vmDir == "/work/bridge" {
				disc.setStatus("vm2", "Stopped")
			}
		},
	}
	var out syncBuffer
	eng := NewEngine(disc, &stubNotifier{}, &out, WithVMLifecycle(lifecycle))
	ctx := context.Background()
	if err := eng.ReconcileVMs(ctx); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	eng.HandleCommandLineAsync(ctx, `{"cmd":"start_vm","vm":"vm1"}`)
	select {
	case <-lifecycle.startedVM1:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for vm1 start to begin")
	}

	// While vm1 is starting, snapshot must advertise lifecycleAction="starting".
	if got := lastSnapshotVM(t, out.String(), "vm1"); got.LifecycleAction != "starting" {
		t.Fatalf("expected vm1 lifecycleAction=starting while in flight, got %+v", got)
	}

	// Duplicate start/stop for the same VM must return immediately and be dropped while in flight.
	if err := eng.StartVM(ctx, "vm1"); err != nil {
		t.Fatalf("duplicate StartVM returned error: %v", err)
	}
	if err := eng.StopVM(ctx, "vm1"); err != nil {
		t.Fatalf("duplicate StopVM returned error: %v", err)
	}

	// A lifecycle command for a different VM must run concurrently.
	eng.HandleCommandLineAsync(ctx, `{"cmd":"stop_vm","vm":"vm2"}`)
	select {
	case <-lifecycle.stoppedVM2:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for vm2 stop to begin concurrently")
	}
	if got := lastSnapshotVM(t, out.String(), "vm2"); got.LifecycleAction != "stopping" {
		t.Fatalf("expected vm2 lifecycleAction=stopping while in flight, got %+v", got)
	}

	// Non-lifecycle commands must not be blocked while lifecycle commands are in flight.
	eng.HandleCommandLineAsync(ctx, `{"cmd":"set_vm_ignored","vm":"vm1","ignored":true}`)
	if got := lastSnapshotVM(t, out.String(), "vm1"); !got.Ignored {
		t.Fatalf("expected set_vm_ignored to apply while lifecycle is in flight, got %+v", got)
	}

	close(lifecycle.startGate)
	close(lifecycle.stopGate)
	eng.Wait()

	lifecycle.mu.Lock()
	gotCalls := slices.Clone(lifecycle.calls)
	lifecycle.mu.Unlock()
	if len(gotCalls) != 2 {
		t.Fatalf("expected exactly 2 lifecycle calls (duplicates dropped), got %+v", gotCalls)
	}

	vm1 := lastSnapshotVM(t, out.String(), "vm1")
	if vm1.Status != "Running" || vm1.LifecycleAction != "" {
		t.Fatalf("expected vm1 Running with cleared lifecycleAction, got %+v", vm1)
	}
	vm2 := lastSnapshotVM(t, out.String(), "vm2")
	if vm2.Status != "Stopped" || vm2.LifecycleAction != "" {
		t.Fatalf("expected vm2 Stopped with cleared lifecycleAction, got %+v", vm2)
	}
}

func TestRunCommandTimeoutAllowsWaitDelayOnCleanExit(t *testing.T) {
	out, err := runCommandTimeout(context.Background(), 10*time.Second, "", "sh", "-c", "printf ok; sleep 3 &")
	if err != nil {
		t.Fatalf("expected clean exit with inherited pipe to succeed, got error: %v", err)
	}
	if string(out) != "ok" {
		t.Fatalf("expected stdout %q, got %q", "ok", string(out))
	}
}

func TestHasDevvmSSHConfigInclude(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	devvmCfg := filepath.Join(home, ".local", "share", "devvm", "ssh_config")
	sshCfg := filepath.Join(home, ".ssh", "config")
	if err := os.MkdirAll(filepath.Dir(sshCfg), 0o700); err != nil {
		t.Fatal(err)
	}

	if HasDevvmSSHConfigInclude(sshCfg, devvmCfg, home) {
		t.Fatal("expected false when ~/.ssh/config does not exist")
	}

	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "commented include",
			content: "# Include " + devvmCfg + "\nHost *\n  AddKeysToAgent yes\n",
			want:    false,
		},
		{
			name:    "unrelated include",
			content: "Include ~/.ssh/config.d/*\n",
			want:    false,
		},
		{
			name:    "exact absolute include",
			content: "Include " + devvmCfg + "\n",
			want:    true,
		},
		{
			name:    "tilde include",
			content: "include ~/.local/share/devvm/ssh_config\n",
			want:    true,
		},
		{
			name:    "quoted include with other token",
			content: "Include ~/.ssh/other \"" + devvmCfg + "\"\n",
			want:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(sshCfg, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := HasDevvmSSHConfigInclude(sshCfg, devvmCfg, home); got != tc.want {
				t.Fatalf("HasDevvmSSHConfigInclude() = %v, want %v (content=%q)", got, tc.want, tc.content)
			}
		})
	}
}

func TestEngineSnapshotTracksSSHConfigReadyTransition(t *testing.T) {
	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", Status: "Stopped"},
		},
	}
	ready := false
	var out bytes.Buffer
	eng := NewEngine(disc, &stubNotifier{}, &out, WithSSHConfigCheck(func() bool { return ready }))
	ctx := context.Background()

	if err := eng.ReconcileVMs(ctx); err != nil {
		t.Fatalf("initial ReconcileVMs failed: %v", err)
	}
	if snap := lastSnapshotFromNDJSON(t, out.String()); snap.SSHConfigReady {
		t.Fatalf("expected sshConfigReady=false initially, got %+v", snap)
	}

	ready = true
	if err := eng.ReconcileVMs(ctx); err != nil {
		t.Fatalf("second ReconcileVMs failed: %v", err)
	}
	if snap := lastSnapshotFromNDJSON(t, out.String()); !snap.SSHConfigReady {
		t.Fatalf("expected sshConfigReady=true after transition, got %+v", snap)
	}
}

func lastSnapshotFromNDJSON(t *testing.T, ndjson string) Snapshot {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(ndjson), "\n")
	if len(lines) == 0 {
		t.Fatal("no snapshots emitted")
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("invalid snapshot: %v", err)
	}
	return snap
}

func lastSnapshotVM(t *testing.T, ndjson, vmName string) VMView {
	t.Helper()
	snap := lastSnapshotFromNDJSON(t, ndjson)
	for _, vm := range snap.VMs {
		if vm.Name == vmName {
			return vm
		}
	}
	t.Fatalf("vm %q not found in snapshot: %+v", vmName, snap.VMs)
	return VMView{}
}

func lastSnapshotStatus(t *testing.T, ndjson, vmName string) string {
	t.Helper()
	return lastSnapshotVM(t, ndjson, vmName).Status
}
