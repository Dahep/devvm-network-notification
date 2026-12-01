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
	"testing"
	"time"
)

type stubAllower struct {
	calls []struct {
		dir    string
		target string
	}
	err error
}

func (s *stubAllower) Allow(ctx context.Context, vmDir string, target string) error {
	s.calls = append(s.calls, struct {
		dir    string
		target string
	}{dir: vmDir, target: target})
	return s.err
}

type errorRecord struct {
	title string
	body  string
}

type recordingNotifier struct {
	stubNotifier
	errors []errorRecord
}

func (r *recordingNotifier) SendError(ctx context.Context, title, body string) error {
	r.errors = append(r.errors, errorRecord{title: title, body: body})
	return nil
}

func TestOmarchyNotifierIncludesAllowAndMuteActions(t *testing.T) {
	var recorded [][]string
	notifier := NewOmarchyNotifier(func(ctx context.Context, name string, args ...string) ([]byte, error) {
		recorded = append(recorded, append([]string{name}, args...))
		return []byte("99\n"), nil
	})

	id, err := notifier.Send(context.Background(), PendingRequest{
		VMName:        "devvm-personal-1",
		VMDisplayName: "personal",
		Target:        "api.example.com",
		HitCount:      1,
		LastSeen:      "2026-12-01T03:31:31Z",
	})
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	if id != 99 {
		t.Fatalf("expected id 99, got %d", id)
	}
	if len(recorded) != 1 {
		t.Fatalf("expected 1 call, got %d", len(recorded))
	}

	args := recorded[0]
	joined := strings.Join(args, " ")
	wantAllow := "--action Allow omarchy-shell io.github.dahep.devvm-network allow"
	wantMute := "--action Mute omarchy-shell io.github.dahep.devvm-network mute"
	wantWith := "--with devvm-personal-1 api.example.com"

	if !strings.Contains(joined, wantAllow) {
		t.Errorf("missing Allow action in argv: %v", args)
	}
	if !strings.Contains(joined, wantMute) {
		t.Errorf("missing Mute action in argv: %v", args)
	}
	if !strings.Contains(joined, wantWith) {
		t.Errorf("missing --with args in argv: %v", args)
	}

	// Verify SendError neutralizes markup and uses normal urgency.
	if err := notifier.SendError(context.Background(), "<b>Allow failed</b>", "bad <host>"); err != nil {
		t.Fatalf("SendError failed: %v", err)
	}
	if len(recorded) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(recorded))
	}
	errCall := recorded[1]
	errJoined := strings.Join(errCall, " ")
	if strings.ContainsAny(errJoined, "<>") {
		t.Errorf("SendError did not neutralize markup: %v", errCall)
	}
	if !slices.Contains(errCall, "normal") {
		t.Errorf("expected -u normal in SendError: %v", errCall)
	}
}

func TestDevvmAllowerRunsInVMDirWithNoInput(t *testing.T) {
	var gotDir, gotName string
	var gotArgs []string
	allower := NewDevvmAllower(func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		gotDir = dir
		gotName = name
		gotArgs = args
		return nil, nil
	})

	if err := allower.Allow(context.Background(), "/work/personal", "api.github.com"); err != nil {
		t.Fatalf("Allow failed: %v", err)
	}
	if gotDir != "/work/personal" {
		t.Errorf("expected dir /work/personal, got %q", gotDir)
	}
	if gotName != "devvm" {
		t.Errorf("expected binary devvm, got %q", gotName)
	}
	wantArgs := []string{"network", "allow", "api.github.com", "--no-input"}
	if !slices.Equal(gotArgs, wantArgs) {
		t.Errorf("expected args %v, got %v", wantArgs, gotArgs)
	}
	if slices.Contains(gotArgs, "-g") {
		t.Errorf("must never pass -g: %v", gotArgs)
	}
}

func TestEngineAllowSuccessAndFailure(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	allower := &stubAllower{err: errors.New("exit status 1")}
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out, WithAllower(allower))
	if err := eng.RefreshVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Trigger a blocked request.
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"api.github.com","port":443}` + "\n")
	_ = f.Close()
	eng.PollOnce(context.Background())

	if eng.PendingCount() != 1 {
		t.Fatalf("expected 1 pending, got %d", eng.PendingCount())
	}

	// Failure: PendingRequest must stay and error notification must be sent.
	eng.HandleCommandLine(context.Background(), `{"cmd":"allow","vm":"vm1","target":"api.github.com"}`)
	if eng.PendingCount() != 1 {
		t.Fatalf("expected pending to remain 1 on allow failure, got %d", eng.PendingCount())
	}
	if len(notifier.errors) != 1 {
		t.Fatalf("expected 1 error notification on allow failure, got %d", len(notifier.errors))
	}
	if len(allower.calls) != 1 || allower.calls[0].dir != "/work/personal" || allower.calls[0].target != "api.github.com" {
		t.Fatalf("unexpected allower calls: %+v", allower.calls)
	}

	// Success: PendingRequest must be removed and snapshot emitted.
	allower.err = nil
	eng.HandleCommandLine(context.Background(), `{"cmd":"allow","vm":"vm1","target":"api.github.com"}`)
	if eng.PendingCount() != 0 {
		t.Fatalf("expected 0 pending after allow success, got %d", eng.PendingCount())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("invalid snapshot: %v", err)
	}
	if snap.PendingCount != 0 {
		t.Fatalf("expected snapshot pendingCount 0, got %d", snap.PendingCount)
	}
}

func TestEngineMuteSuppressesWithoutDeny(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", Folder: "/work/personal", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	allower := &stubAllower{}
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out, WithAllower(allower), WithClock(func() time.Time {
		return time.Date(2026, 12, 1, 4, 10, 0, 0, time.UTC)
	}))
	if err := eng.RefreshVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"telemetry.example.com","port":443}` + "\n")
	_ = f.Close()
	eng.PollOnce(context.Background())

	if len(notifier.calls) != 1 || eng.PendingCount() != 1 {
		t.Fatalf("expected 1 notify and 1 pending, got %d / %d", len(notifier.calls), eng.PendingCount())
	}

	// Mute via stdin command.
	eng.HandleCommandLine(context.Background(), `{"cmd":"mute","vm":"vm1","target":"telemetry.example.com"}`)
	if eng.PendingCount() != 0 {
		t.Fatalf("expected 0 pending after mute, got %d", eng.PendingCount())
	}
	if len(allower.calls) != 0 {
		t.Fatalf("mute must not invoke devvm CLI, got %+v", allower.calls)
	}

	// Verify snapshot includes muted entry.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Muted) != 1 || snap.Muted[0].Target != "telemetry.example.com" || snap.Muted[0].VMName != "vm1" {
		t.Fatalf("unexpected muted list in snapshot: %+v", snap.Muted)
	}

	// Subsequent blocked requests for the muted pair must be suppressed.
	f, err = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:05:00Z","vm":"vm1","event":"blocked","host":"telemetry.example.com","port":443}` + "\n")
	_ = f.Close()
	eng.PollOnce(context.Background())

	if eng.PendingCount() != 0 {
		t.Fatalf("expected muted target to remain suppressed, got %d pending", eng.PendingCount())
	}
	if len(notifier.calls) != 1 {
		t.Fatalf("expected no new notifications for muted target, got %d", len(notifier.calls))
	}
}

func TestEnginePersistenceRoundTripWithoutRetoast(t *testing.T) {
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

	// Run 1: create a pending request and a muted entry.
	notifier1 := &recordingNotifier{}
	store1 := NewFileStateStore(statePath)
	eng1 := NewEngine(disc, notifier1, &bytes.Buffer{}, WithStateStore(store1))
	if err := eng1.RefreshVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"api.openai.com","port":443}` + "\n")
	_, _ = f.WriteString(`{"time":"2026-12-01T04:00:01Z","vm":"vm1","event":"blocked","host":"noise.example.com","port":443}` + "\n")
	_ = f.Close()
	eng1.PollOnce(context.Background())
	eng1.HandleCommandLine(context.Background(), `{"cmd":"mute","vm":"vm1","target":"noise.example.com"}`)

	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("expected state.json to exist: %v", err)
	}

	// Run 2: restart engine with same statePath; must restore Pending & Muted without re-toasting.
	notifier2 := &recordingNotifier{}
	var out2 bytes.Buffer
	store2 := NewFileStateStore(statePath)
	eng2 := NewEngine(disc, notifier2, &out2, WithStateStore(store2))
	if err := eng2.RefreshVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	if eng2.PendingCount() != 1 {
		t.Fatalf("expected 1 restored pending request, got %d", eng2.PendingCount())
	}
	if len(notifier2.calls) != 0 {
		t.Fatalf("restored pending requests must not re-toast, got %d calls", len(notifier2.calls))
	}

	// Verify restored snapshot contains pending and muted.
	lines := strings.Split(strings.TrimSpace(out2.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.PendingCount != 1 || len(snap.Muted) != 1 {
		t.Fatalf("unexpected restored snapshot: %+v", snap)
	}

	// Muted item must still be suppressed after restart.
	f, err = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:05:00Z","vm":"vm1","event":"blocked","host":"noise.example.com","port":443}` + "\n")
	_ = f.Close()
	eng2.PollOnce(context.Background())
	if eng2.PendingCount() != 1 || len(notifier2.calls) != 0 {
		t.Fatalf("expected muted target to remain suppressed after restart")
	}
}

func TestEngineAutoClearsOnAllowedLogEvents(t *testing.T) {
	for _, evType := range []string{"tunnel", "intercept", "forward"} {
		t.Run(evType, func(t *testing.T) {
			tmp := t.TempDir()
			logPath := filepath.Join(tmp, "network.jsonl")
			if err := os.WriteFile(logPath, nil, 0o600); err != nil {
				t.Fatal(err)
			}

			disc := &stubDiscoverer{
				vms: []VMInfo{
					{Name: "vm1", DisplayName: "personal", Net: "allowlist", LogPath: logPath},
				},
			}
			notifier := &recordingNotifier{}
			var out bytes.Buffer
			eng := NewEngine(disc, notifier, &out)
			if err := eng.RefreshVMs(context.Background()); err != nil {
				t.Fatal(err)
			}

			f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString(`{"time":"2026-12-01T04:00:00Z","vm":"vm1","event":"blocked","host":"registry.npmjs.org","port":8443}` + "\n")
			_ = f.Close()
			eng.PollOnce(context.Background())
			if eng.PendingCount() != 1 {
				t.Fatalf("expected 1 pending, got %d", eng.PendingCount())
			}

			// Emit allowed event for same target.
			f, err = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = f.WriteString(`{"time":"2026-12-01T04:01:00Z","vm":"vm1","event":"` + evType + `","host":"registry.npmjs.org","port":8443}` + "\n")
			_ = f.Close()
			eng.PollOnce(context.Background())

			if eng.PendingCount() != 0 {
				t.Fatalf("expected 0 pending after %s event, got %d", evType, eng.PendingCount())
			}

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			var snap Snapshot
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
				t.Fatal(err)
			}
			if snap.PendingCount != 0 {
				t.Fatalf("expected snapshot pendingCount 0 after %s, got %d", evType, snap.PendingCount)
			}
		})
	}
}

func TestDefaultStatePathAndIgnoredVMsPersistence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", tmp)

	gotPath, err := DefaultStatePath()
	if err != nil {
		t.Fatalf("DefaultStatePath failed: %v", err)
	}
	wantPath := filepath.Join(tmp, "devvm-network-notification", "state.json")
	if gotPath != wantPath {
		t.Fatalf("DefaultStatePath() = %q, want %q", gotPath, wantPath)
	}

	store := NewFileStateStore(gotPath)
	if err := store.Save(PersistedState{
		IgnoredVMs: []string{"vm-ignored"},
	}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm-ignored", DisplayName: "ignored", Net: "allowlist", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	var out bytes.Buffer
	eng := NewEngine(disc, notifier, &out, WithStateStore(store))
	if err := eng.RefreshVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T04:00:00Z","vm":"vm-ignored","event":"blocked","host":"example.com","port":443}` + "\n")
	_ = f.Close()
	eng.PollOnce(context.Background())

	if eng.PendingCount() != 0 || len(notifier.calls) != 0 {
		t.Fatalf("expected ignored VM to suppress notifications and pending requests")
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(snap.IgnoredVMs, []string{"vm-ignored"}) {
		t.Fatalf("expected ignoredVms [vm-ignored], got %v", snap.IgnoredVMs)
	}
}
