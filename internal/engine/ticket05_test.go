package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEngineUnmuteCommandAndReNotification(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(tmp, "state", "state.json")

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	allower := &stubAllower{}
	store := NewFileStateStore(statePath)
	var out bytes.Buffer

	eng := NewEngine(
		disc,
		notifier,
		&out,
		WithAllower(allower),
		WithStateStore(store),
		WithClock(func() time.Time {
			return time.Date(2026, 12, 1, 4, 10, 0, 0, time.UTC)
		}),
	)
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	appendLog := func(line string) {
		t.Helper()
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(line + "\n"); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}

	// 1. Blocked request creates PendingRequest and notifies.
	appendLog(`{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"telemetry.example.com","port":443}`)
	eng.PollOnce(context.Background())
	if eng.PendingCount() != 1 || len(notifier.calls) != 1 {
		t.Fatalf("expected 1 pending and 1 notify, got %d / %d", eng.PendingCount(), len(notifier.calls))
	}

	// 2. Mute via stdin command.
	eng.HandleCommandLine(context.Background(), `{"cmd":"mute","vm":"vm1","target":"telemetry.example.com"}`)
	if eng.PendingCount() != 0 {
		t.Fatalf("expected 0 pending after mute, got %d", eng.PendingCount())
	}

	// 3. Subsequent blocked request while muted is suppressed.
	appendLog(`{"time":"2026-12-01T04:01:00Z","vm":"vm1","event":"blocked","host":"telemetry.example.com","port":443}`)
	eng.PollOnce(context.Background())
	if eng.PendingCount() != 0 || len(notifier.calls) != 1 {
		t.Fatalf("expected muted target to remain suppressed, got %d pending / %d calls", eng.PendingCount(), len(notifier.calls))
	}

	// 4. Unmute via stdin JSON command.
	eng.HandleCommandLine(context.Background(), `{"cmd":"unmute","vm":"vm1","target":"telemetry.example.com"}`)

	if len(allower.calls) != 0 {
		t.Fatalf("unmute must not invoke devvm CLI, got %+v", allower.calls)
	}

	// Verify emitted snapshot has empty muted list.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Muted) != 0 {
		t.Fatalf("expected empty muted list in snapshot after unmute, got %+v", snap.Muted)
	}

	// Verify persisted state has empty muted list.
	persisted, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted.Muted) != 0 {
		t.Fatalf("expected empty muted list in persisted state after unmute, got %+v", persisted.Muted)
	}

	// 5. Subsequent blocked request for unmuted (VM, Target) creates PendingRequest and notifies again.
	appendLog(`{"time":"2026-12-01T04:02:00Z","vm":"vm1","event":"blocked","host":"telemetry.example.com","port":443}`)
	eng.PollOnce(context.Background())

	if eng.PendingCount() != 1 {
		t.Fatalf("expected 1 pending after unmute + blocked request, got %d", eng.PendingCount())
	}
	if len(notifier.calls) != 2 {
		t.Fatalf("expected 2nd desktop notification after unmute, got %d", len(notifier.calls))
	}
}

func TestEngineUnmutePersistenceAcrossRestart(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(tmp, "state", "state.json")

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", LogPath: logPath},
		},
	}

	notifier1 := &recordingNotifier{}
	store1 := NewFileStateStore(statePath)
	eng1 := NewEngine(disc, notifier1, &bytes.Buffer{}, WithStateStore(store1))
	if err := eng1.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	eng1.Mute("vm1", "a.example.com")
	eng1.Mute("vm1", "b.example.com")
	eng1.Unmute("vm1", "a.example.com")

	// Restart engine from persisted state.
	notifier2 := &recordingNotifier{}
	var out2 bytes.Buffer
	store2 := NewFileStateStore(statePath)
	eng2 := NewEngine(disc, notifier2, &out2, WithStateStore(store2))
	if err := eng2.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(out2.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Muted) != 1 || snap.Muted[0].Target != "b.example.com" {
		t.Fatalf("expected only b.example.com muted after restart, got %+v", snap.Muted)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:05:00Z","vm":"vm1","event":"blocked","host":"a.example.com","port":443}` + "\n")
	_, _ = f.WriteString(`{"time":"2026-12-01T04:05:01Z","vm":"vm1","event":"blocked","host":"b.example.com","port":443}` + "\n")
	_ = f.Close()

	eng2.PollOnce(context.Background())

	if eng2.PendingCount() != 1 {
		t.Fatalf("expected 1 pending (a.example.com), got %d", eng2.PendingCount())
	}
	if len(notifier2.calls) != 1 || notifier2.calls[0].req.Target != "a.example.com" {
		t.Fatalf("expected notification only for unmuted a.example.com, got %+v", notifier2.calls)
	}
}

func TestEngineUnmuteIgnoresEmptyAndMissing(t *testing.T) {
	disc := &stubDiscoverer{}
	notifier := &recordingNotifier{}
	var out bytes.Buffer
	eng := NewEngine(disc, notifier, &out)

	eng.Unmute("", "example.com")
	eng.Unmute("vm1", "")
	eng.Unmute("vm1", "not-muted.example.com")

	if out.Len() != 0 {
		t.Fatalf("expected no snapshot emitted for no-op unmute, got %q", out.String())
	}
}
