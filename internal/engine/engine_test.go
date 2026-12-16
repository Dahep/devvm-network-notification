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

type stubDiscoverer struct {
	vms []VMInfo
	err error
}

func (s *stubDiscoverer) Discover(ctx context.Context) ([]VMInfo, error) {
	return slices.Clone(s.vms), s.err
}

type notifyCall struct {
	req PendingRequest
}

type stubNotifier struct {
	calls  []notifyCall
	nextID uint32
}

func (s *stubNotifier) Send(ctx context.Context, req PendingRequest) (uint32, error) {
	s.calls = append(s.calls, notifyCall{req: req})
	if req.NotifyID != 0 {
		return req.NotifyID, nil
	}
	if s.nextID == 0 {
		s.nextID = 42
	} else {
		s.nextID++
	}
	return s.nextID, nil
}

func (s *stubNotifier) SendError(ctx context.Context, title, body string) error {
	return nil
}

func TestNormalizeTarget(t *testing.T) {
	cases := []struct {
		host string
		port int
		want string
	}{
		{"api.github.com", 443, "api.github.com"},
		{"example.com", 80, "example.com"},
		{"Api.GitHub.COM ", 443, "api.github.com"},
		{"registry.npmjs.org", 8443, "registry.npmjs.org:8443"},
		{"127.0.0.1", 8080, "127.0.0.1:8080"},
	}

	for _, tc := range cases {
		got := NormalizeTarget(tc.host, tc.port)
		if got != tc.want {
			t.Errorf("NormalizeTarget(%q, %d) = %q, want %q", tc.host, tc.port, got, tc.want)
		}
	}
}

func TestNeutralizeMarkup(t *testing.T) {
	in := "<img src=\"https://example.invalid/tracker\">alert\x00\n"
	got := NeutralizeMarkup(in)
	if strings.ContainsAny(got, "<>\x00\n") {
		t.Fatalf("NeutralizeMarkup(%q) left unsafe chars: %q", in, got)
	}
	if !strings.Contains(got, "img src=") {
		t.Fatalf("NeutralizeMarkup(%q) unexpectedly stripped text: %q", in, got)
	}
}

func TestDevvmDiscovererFiltersAllowlistAndResolvesMetadata(t *testing.T) {
	tmp := t.TempDir()
	vmsDir := filepath.Join(tmp, "vms")

	// VM 1: allowlist with vm.json alias
	vm1Dir := filepath.Join(vmsDir, "hash1")
	if err := os.MkdirAll(filepath.Join(vm1Dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm1Dir, "vm.json"), []byte(`{"name":"devvm-personal-hash1","alias":"personal","dir":"/work/personal"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// VM 2: open tier (should be skipped)
	vm2Dir := filepath.Join(vmsDir, "hash2")
	if err := os.MkdirAll(filepath.Join(vm2Dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm2Dir, "vm.json"), []byte(`{"name":"devvm-bridge-hash2","alias":"bridge","dir":"/work/bridge"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// VM 3: allowlist with markup in alias (must be neutralized)
	vm3Dir := filepath.Join(vmsDir, "hash3")
	if err := os.MkdirAll(filepath.Join(vm3Dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vm3Dir, "vm.json"), []byte(`{"name":"devvm-evil-hash3","alias":"<b>evil</b>","dir":"/work/evil"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	lsJSON := `{
		"version": 1,
		"vms": [
			{"name": "devvm-personal-hash1", "net": "allowlist", "folder": "/work/personal", "status": "Running"},
			{"name": "devvm-bridge-hash2", "net": "open", "folder": "/work/bridge", "status": "Running"},
			{"name": "devvm-evil-hash3", "net": "allowlist", "folder": "/work/evil", "status": "Stopped"}
		]
	}`

	disc := NewDevvmDiscoverer(vmsDir, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "devvm" || len(args) != 3 || args[0] != "ls" || args[1] != "--json" || args[2] != "--no-input" {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		return []byte(lsJSON), nil
	})

	vms, err := disc.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	if len(vms) != 3 {
		t.Fatalf("expected 3 VMs across tiers, got %d: %+v", len(vms), vms)
	}
	if vms[0].DisplayName != "personal" || vms[0].Net != "allowlist" {
		t.Errorf("expected allowlist VM 'personal', got %+v", vms[0])
	}
	if vms[0].LogPath != filepath.Join(vm1Dir, "logs", "network.jsonl") {
		t.Errorf("unexpected LogPath: %q", vms[0].LogPath)
	}
	if vms[1].Net != "open" || vms[1].DisplayName != "bridge" {
		t.Errorf("expected open VM 'bridge', got %+v", vms[1])
	}
	if strings.ContainsAny(vms[2].DisplayName, "<>") {
		t.Errorf("expected neutralized displayName, got %q", vms[2].DisplayName)
	}
}

func TestOmarchyNotifierPassesArgvAndReplaceID(t *testing.T) {
	var recorded [][]string
	notifier := NewOmarchyNotifier(func(ctx context.Context, name string, args ...string) ([]byte, error) {
		call := append([]string{name}, args...)
		recorded = append(recorded, call)
		return []byte("77\n"), nil
	})

	id, err := notifier.Send(context.Background(), PendingRequest{
		VMName:        "devvm-personal-1",
		VMDisplayName: "personal",
		Target:        "api.example.com",
		HitCount:      1,
		LastSeen:      "2026-12-01T03:31:31Z",
	})
	if err != nil {
		t.Fatalf("Send 1 failed: %v", err)
	}
	if id != 77 {
		t.Fatalf("expected notify ID 77, got %d", id)
	}

	id2, err := notifier.Send(context.Background(), PendingRequest{
		VMName:        "devvm-personal-1",
		VMDisplayName: "personal",
		Target:        "api.example.com",
		HitCount:      3,
		LastSeen:      "2026-12-01T03:32:00Z",
		NotifyID:      id,
	})
	if err != nil {
		t.Fatalf("Send 2 failed: %v", err)
	}
	if id2 != 77 {
		t.Fatalf("expected notify ID 77 on replace, got %d", id2)
	}

	if len(recorded) != 2 {
		t.Fatalf("expected 2 command calls, got %d", len(recorded))
	}
	want1 := []string{
		"omarchy-notification-send",
		"--app-name", "DevVM Network",
		"-g", notificationGlyph,
		"-u", "normal",
		"-p",
		"personal: api.example.com",
		"Blocked 1 hit (last 2026-12-01T03:31:31Z)",
		"--action", "Allow", "omarchy-shell", pluginID, "allow",
		"--action", "Mute", "omarchy-shell", pluginID, "mute",
		"--with", "devvm-personal-1", "api.example.com",
	}
	if !slices.Equal(recorded[0], want1) {
		t.Errorf("first notification argv mismatch:\n got: %q\nwant: %q", recorded[0], want1)
	}

	want2 := []string{
		"omarchy-notification-send",
		"--app-name", "DevVM Network",
		"-g", notificationGlyph,
		"-u", "normal",
		"-p",
		"-r", "77",
		"personal: api.example.com",
		"Blocked 3 hits (last 2026-12-01T03:32:00Z)",
		"--action", "Allow", "omarchy-shell", pluginID, "allow",
		"--action", "Mute", "omarchy-shell", pluginID, "mute",
		"--with", "devvm-personal-1", "api.example.com",
	}
	if !slices.Equal(recorded[1], want2) {
		t.Errorf("second notification argv mismatch:\n got: %q\nwant: %q", recorded[1], want2)
	}
}

func TestEngineCoalescingAndNDJSONSnapshot(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	// Pre-existing line before startup must NOT be replayed (tail from EOF).
	if err := os.WriteFile(logPath, []byte(`{"time":"2026-12-01T01:00:00Z","vm":"vm1","event":"blocked","host":"old.example.com","port":443}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "personal", Net: "allowlist", LogPath: logPath},
			{Name: "vm2", DisplayName: "work", Net: "allowlist", LogPath: filepath.Join(tmp, "vm2.jsonl")},
		},
	}
	notifier := &stubNotifier{}
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out)
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatalf("ReconcileVMs failed: %v", err)
	}

	// Poll once right after startup: should have 0 pending (old line ignored).
	eng.PollOnce(context.Background())
	if eng.PendingCount() != 0 {
		t.Fatalf("expected 0 pending after EOF attach, got %d", eng.PendingCount())
	}

	// Append two blocked requests for same target (443) + one allowed/non-blocked + one custom port on vm1.
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-01T03:31:31Z","vm":"vm1","event":"blocked","host":"us-east-1.aws.edge.axiom.co","port":443}` + "\n")
	_, _ = f.WriteString(`{"time":"2026-12-01T03:31:35Z","vm":"vm1","event":"allowed","host":"github.com","port":443}` + "\n")
	_, _ = f.WriteString(`{"time":"2026-12-01T03:31:40Z","vm":"vm1","event":"blocked","host":"us-east-1.aws.edge.axiom.co","port":443}` + "\n")
	_, _ = f.WriteString(`{"time":"2026-12-01T03:31:45Z","vm":"vm1","event":"blocked","host":"<img src=x>evil.test","port":8443}` + "\n")
	_ = f.Close()

	eng.PollOnce(context.Background())

	if eng.PendingCount() != 2 {
		t.Fatalf("expected 2 pending requests, got %d", eng.PendingCount())
	}

	// Check coalescing and replace-id on notifier calls:
	// Call 0: axiom.co hit 1 (NotifyID 0 -> returns 42)
	// Call 1: axiom.co hit 2 (NotifyID 42)
	// Call 2: evil.test:8443 hit 1 (NotifyID 0 -> returns 43)
	if len(notifier.calls) != 3 {
		t.Fatalf("expected 3 notifier calls, got %d", len(notifier.calls))
	}
	if notifier.calls[0].req.NotifyID != 0 || notifier.calls[0].req.HitCount != 1 {
		t.Errorf("unexpected call 0: %+v", notifier.calls[0].req)
	}
	if notifier.calls[1].req.NotifyID != 42 || notifier.calls[1].req.HitCount != 2 {
		t.Errorf("unexpected call 1 (expected replace-id 42, hitCount 2): %+v", notifier.calls[1].req)
	}
	if strings.ContainsAny(notifier.calls[2].req.Target, "<>") {
		t.Errorf("expected neutralized target, got %q", notifier.calls[2].req.Target)
	}

	// Verify last NDJSON line in out is a valid Snapshot
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("invalid NDJSON snapshot: %v", err)
	}
	if snap.Type != "snapshot" || snap.PendingCount != 2 || len(snap.PendingRequests) != 2 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}

func TestLogTailerTruncationAndRotation(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, []byte("old-line-1\nold-line-2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tailer := NewLogTailer()
	if err := tailer.Attach(logPath); err != nil {
		t.Fatal(err)
	}
	// Initial read at EOF: nothing new
	if lines := tailer.ReadNewLines(logPath); len(lines) != 0 {
		t.Fatalf("expected 0 lines at EOF, got %v", lines)
	}

	// Truncate file and write shorter content
	if err := os.WriteFile(logPath, []byte("trunc-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := tailer.ReadNewLines(logPath)
	if len(lines) != 1 || lines[0] != "trunc-1" {
		t.Fatalf("expected [trunc-1] after truncation, got %v", lines)
	}

	// Rotate file (rename old, create new with different inode)
	if err := os.Rename(logPath, logPath+".1"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("rotated-1\nrotated-2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines = tailer.ReadNewLines(logPath)
	if len(lines) != 2 || lines[0] != "rotated-1" || lines[1] != "rotated-2" {
		t.Fatalf("expected [rotated-1 rotated-2] after rotation, got %v", lines)
	}
}
