package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func lastSnapshotFromBuffer(t *testing.T, buf *bytes.Buffer) Snapshot {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 || lines[len(lines)-1] == "" {
		t.Fatalf("expected at least one snapshot line in buffer")
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v\nraw: %s", err, lines[len(lines)-1])
	}
	return snap
}

func appendLogLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open log %s: %v", path, err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatalf("write log %s: %v", path, err)
	}
}

func TestTicket04DiscoverAllVMTiersAndSnapshot(t *testing.T) {
	tmp := t.TempDir()
	vmsDir := filepath.Join(tmp, "vms")

	makeVM := func(hash, name, alias, dir string) string {
		vmDir := filepath.Join(vmsDir, hash)
		if err := os.MkdirAll(filepath.Join(vmDir, "logs"), 0o755); err != nil {
			t.Fatal(err)
		}
		meta := map[string]string{"name": name, "alias": alias, "dir": dir}
		raw, _ := json.Marshal(meta)
		if err := os.WriteFile(filepath.Join(vmDir, "vm.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		logPath := filepath.Join(vmDir, "logs", "network.jsonl")
		if err := os.WriteFile(logPath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return logPath
	}

	logAllow := makeVM("h1", "devvm-allow-h1", "personal", "/work/personal")
	_ = makeVM("h2", "devvm-open-h2", "openbox", "/work/openbox")
	_ = makeVM("h3", "devvm-inet-h3", "inetbox", "/work/inetbox")
	_ = makeVM("h4", "devvm-none-h4", "offline", "/work/offline")
	_ = makeVM("h5", "devvm-ignored-h5", "ignored-vm", "/work/ignored")

	lsJSON := `{
		"version": 1,
		"vms": [
			{"name": "devvm-allow-h1", "net": "allowlist", "folder": "/work/personal", "status": "Running"},
			{"name": "devvm-open-h2", "net": "open", "folder": "/work/openbox", "status": "Running"},
			{"name": "devvm-inet-h3", "net": "internet", "folder": "/work/inetbox", "status": "Stopped"},
			{"name": "devvm-none-h4", "net": "none", "folder": "/work/offline", "status": "Stopped"},
			{"name": "devvm-ignored-h5", "net": "allowlist", "folder": "/work/ignored", "status": "Running"}
		]
	}`

	disc := NewDevvmDiscoverer(vmsDir, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte(lsJSON), nil
	})

	discovered, err := disc.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	if len(discovered) != 5 {
		t.Fatalf("expected 5 discovered VMs across all tiers, got %d: %+v", len(discovered), discovered)
	}

	statePath := filepath.Join(tmp, "state.json")
	store := NewFileStateStore(statePath)
	if err := store.Save(PersistedState{
		Version:    1,
		IgnoredVMs: []string{"devvm-ignored-h5"},
	}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	eng := NewEngine(disc, &stubNotifier{}, &out, WithStateStore(store))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	watched := eng.WatchedLogPaths()
	if len(watched) != 1 || watched[0] != logAllow {
		t.Fatalf("expected only non-ignored allowlist VM log %q to be watched, got %v", logAllow, watched)
	}

	snap := lastSnapshotFromBuffer(t, &out)
	if len(snap.VMs) != 5 {
		t.Fatalf("expected 5 VMs in snapshot.vms, got %d: %+v", len(snap.VMs), snap.VMs)
	}

	byName := make(map[string]VMView, len(snap.VMs))
	for _, vm := range snap.VMs {
		byName[vm.Name] = vm
	}
	if byName["devvm-open-h2"].Net != "open" || byName["devvm-open-h2"].Ignored {
		t.Errorf("unexpected open VM view: %+v", byName["devvm-open-h2"])
	}
	if byName["devvm-inet-h3"].Net != "internet" {
		t.Errorf("unexpected internet VM view: %+v", byName["devvm-inet-h3"])
	}
	if byName["devvm-none-h4"].Net != "none" {
		t.Errorf("unexpected none VM view: %+v", byName["devvm-none-h4"])
	}
	if !byName["devvm-ignored-h5"].Ignored {
		t.Errorf("expected devvm-ignored-h5 to have Ignored=true in snapshot")
	}
	if byName["devvm-allow-h1"].Ignored {
		t.Errorf("expected devvm-allow-h1 to have Ignored=false in snapshot")
	}
}

func TestTicket04SetVMIgnoredToggleAndPersistence(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", LogPath: logPath, Status: "Running"},
		},
	}
	notifier := &stubNotifier{}
	store := NewFileStateStore(filepath.Join(tmp, "state.json"))
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out, WithStateStore(store))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	// 1. Blocked request while watched produces notification & pending request.
	appendLogLine(t, logPath, `{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"api.github.com","port":443}`)
	eng.PollOnce(context.Background())
	if eng.PendingCount() != 1 || len(notifier.calls) != 1 {
		t.Fatalf("expected 1 pending and 1 notify, got pending=%d notify=%d", eng.PendingCount(), len(notifier.calls))
	}

	// 2. Toggle ignored=true via stdin command.
	eng.HandleCommandLine(context.Background(), `{"cmd":"set_vm_ignored","vm":"vm1","ignored":true}`)

	snap := lastSnapshotFromBuffer(t, &out)
	if len(snap.VMs) != 1 || !snap.VMs[0].Ignored {
		t.Fatalf("expected vm1 ignored=true in snapshot, got %+v", snap.VMs)
	}
	if !slices.Contains(snap.IgnoredVMs, "vm1") {
		t.Fatalf("expected vm1 in snapshot.ignoredVms, got %v", snap.IgnoredVMs)
	}
	if len(eng.WatchedLogPaths()) != 0 {
		t.Fatalf("expected 0 watched log paths when ignored, got %v", eng.WatchedLogPaths())
	}

	persisted, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load failed: %v", err)
	}
	if !slices.Contains(persisted.IgnoredVMs, "vm1") {
		t.Fatalf("expected vm1 persisted in IgnoredVMs, got %v", persisted.IgnoredVMs)
	}

	// 3. Blocked request while ignored must be suppressed.
	appendLogLine(t, logPath, `{"time":"2026-12-01T04:01:00Z","vm":"vm1","event":"blocked","host":"ignored.example.com","port":443}`)
	eng.PollOnce(context.Background())
	eng.ProcessPath(context.Background(), logPath)
	if eng.PendingCount() != 1 || len(notifier.calls) != 1 {
		t.Fatalf("expected no new pending/notify while ignored, got pending=%d notify=%d", eng.PendingCount(), len(notifier.calls))
	}

	// 4. Restart engine from persisted state: vm1 stays ignored.
	var out2 bytes.Buffer
	notifier2 := &stubNotifier{}
	eng2 := NewEngine(disc, notifier2, &out2, WithStateStore(store))
	if err := eng2.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("eng2 ReconcileVMs failed: %v", err)
	}
	if len(eng2.WatchedLogPaths()) != 0 {
		t.Fatalf("expected 0 watched paths after restart for ignored VM, got %v", eng2.WatchedLogPaths())
	}
	snap2 := lastSnapshotFromBuffer(t, &out2)
	if len(snap2.VMs) != 1 || !snap2.VMs[0].Ignored {
		t.Fatalf("expected vm1 ignored=true after restart, got %+v", snap2.VMs)
	}

	// 5. Toggle ignored=false: persists change and resumes tailing from EOF.
	eng2.HandleCommandLine(context.Background(), `{"cmd":"set_vm_ignored","vm":"vm1","ignored":false}`)

	snap3 := lastSnapshotFromBuffer(t, &out2)
	if len(snap3.VMs) != 1 || snap3.VMs[0].Ignored {
		t.Fatalf("expected vm1 ignored=false after un-ignore, got %+v", snap3.VMs)
	}
	if slices.Contains(snap3.IgnoredVMs, "vm1") {
		t.Fatalf("expected vm1 removed from ignoredVMs, got %v", snap3.IgnoredVMs)
	}
	if len(eng2.WatchedLogPaths()) != 1 || eng2.WatchedLogPaths()[0] != logPath {
		t.Fatalf("expected vm1 log path to resume watching, got %v", eng2.WatchedLogPaths())
	}
	persisted2, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load after un-ignore failed: %v", err)
	}
	if slices.Contains(persisted2.IgnoredVMs, "vm1") {
		t.Fatalf("expected vm1 removed from persisted IgnoredVMs, got %v", persisted2.IgnoredVMs)
	}

	// Poll right after un-ignoring must NOT replay ignored.example.com (resumed from EOF).
	eng2.PollOnce(context.Background())
	if len(notifier2.calls) != 0 {
		t.Fatalf("expected 0 notifications for lines written while ignored, got %d", len(notifier2.calls))
	}

	// New blocked request after un-ignoring IS tailed and notified.
	appendLogLine(t, logPath, `{"time":"2026-12-01T04:02:00Z","vm":"vm1","event":"blocked","host":"resumed.example.com","port":443}`)
	eng2.PollOnce(context.Background())
	if len(notifier2.calls) != 1 || notifier2.calls[0].req.Target != "resumed.example.com" {
		t.Fatalf("expected notification for resumed.example.com, got %+v", notifier2.calls)
	}
}

func TestTicket04LiveReconcileVMs(t *testing.T) {
	tmp := t.TempDir()
	log1 := filepath.Join(tmp, "vm1.jsonl")
	log2 := filepath.Join(tmp, "vm2.jsonl")
	log3 := filepath.Join(tmp, "vm3.jsonl")

	if err := os.WriteFile(log1, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log2, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Pre-existing line in vm3 before it is discovered: must not be replayed when vm3 is attached.
	if err := os.WriteFile(log3, []byte(`{"time":"2026-12-01T01:00:00Z","vm":"vm3","event":"blocked","host":"old.example.com","port":443}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "one", Net: "allowlist", LogPath: log1, Status: "Running"},
			{Name: "vm2", DisplayName: "two", Net: "open", LogPath: log2, Status: "Running"},
		},
	}
	notifier := &stubNotifier{}
	var out bytes.Buffer
	eng := NewEngine(disc, notifier, &out)

	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("initial ReconcileVMs failed: %v", err)
	}
	if got := eng.WatchedLogPaths(); len(got) != 1 || got[0] != log1 {
		t.Fatalf("expected [log1], got %v", got)
	}

	// 1. Newly created allowlist VM (vm3) + vm2 transitions open -> allowlist.
	disc.vms = []VMInfo{
		{Name: "vm1", DisplayName: "one", Net: "allowlist", LogPath: log1, Status: "Running"},
		{Name: "vm2", DisplayName: "two", Net: "allowlist", LogPath: log2, Status: "Running"},
		{Name: "vm3", DisplayName: "three", Net: "allowlist", LogPath: log3, Status: "Running"},
	}
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("reconcile add/upgrade failed: %v", err)
	}
	watched := eng.WatchedLogPaths()
	if len(watched) != 3 {
		t.Fatalf("expected 3 watched paths, got %v", watched)
	}
	snap := lastSnapshotFromBuffer(t, &out)
	if len(snap.VMs) != 3 {
		t.Fatalf("expected 3 VMs in snapshot, got %d", len(snap.VMs))
	}

	// Pre-existing line in vm3 must not trigger on poll.
	eng.PollOnce(context.Background())
	if len(notifier.calls) != 0 {
		t.Fatalf("expected 0 notifications for pre-existing vm3 line, got %d", len(notifier.calls))
	}

	// New blocked line on vm2 and vm3 should trigger.
	appendLogLine(t, log2, `{"time":"2026-12-01T04:10:00Z","vm":"vm2","event":"blocked","host":"two.example.com","port":443}`)
	appendLogLine(t, log3, `{"time":"2026-12-01T04:10:01Z","vm":"vm3","event":"blocked","host":"three.example.com","port":443}`)
	eng.PollOnce(context.Background())
	if len(notifier.calls) != 2 {
		t.Fatalf("expected 2 notifications from vm2 and vm3, got %d", len(notifier.calls))
	}

	// 2. vm1 transitions allowlist -> internet, and vm3 is removed.
	disc.vms = []VMInfo{
		{Name: "vm1", DisplayName: "one", Net: "internet", LogPath: log1, Status: "Running"},
		{Name: "vm2", DisplayName: "two", Net: "allowlist", LogPath: log2, Status: "Running"},
	}
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("reconcile downgrade/remove failed: %v", err)
	}
	watched = eng.WatchedLogPaths()
	if len(watched) != 1 || watched[0] != log2 {
		t.Fatalf("expected only [log2] watched, got %v", watched)
	}
	snap2 := lastSnapshotFromBuffer(t, &out)
	if len(snap2.VMs) != 2 {
		t.Fatalf("expected 2 VMs in snapshot after removal, got %d", len(snap2.VMs))
	}

	// Appending to vm1 (now internet) or vm3 (removed) must not trigger.
	appendLogLine(t, log1, `{"time":"2026-12-01T04:11:00Z","vm":"vm1","event":"blocked","host":"one.example.com","port":443}`)
	appendLogLine(t, log3, `{"time":"2026-12-01T04:11:01Z","vm":"vm3","event":"blocked","host":"gone.example.com","port":443}`)
	eng.PollOnce(context.Background())
	if len(notifier.calls) != 2 {
		t.Fatalf("expected still 2 notifications, got %d", len(notifier.calls))
	}
}
