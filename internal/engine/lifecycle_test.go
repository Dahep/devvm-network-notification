package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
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
	eng := NewEngine(disc, notifier, nil, WithVMLifecycle(lifecycle))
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
}

func lastSnapshotStatus(t *testing.T, ndjson, vmName string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(ndjson), "\n")
	if len(lines) == 0 {
		t.Fatal("no snapshots emitted")
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("invalid snapshot: %v", err)
	}
	for _, vm := range snap.VMs {
		if vm.Name == vmName {
			return vm.Status
		}
	}
	t.Fatalf("vm %q not found in snapshot: %+v", vmName, snap.VMs)
	return ""
}
