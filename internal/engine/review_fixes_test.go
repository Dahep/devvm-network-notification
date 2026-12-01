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
)

func TestRejectLeadingDashTargets(t *testing.T) {
	for _, host := range []string{"-flag", "--no-input", "  -x  "} {
		if got := NormalizeTarget(host, 443); got != "" {
			t.Errorf("NormalizeTarget(%q, 443) = %q, want empty", host, got)
		}
	}

	called := false
	allower := NewDevvmAllower(func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		called = true
		return nil, nil
	})
	if err := allower.Allow(context.Background(), "/work/vm", "--help"); err == nil {
		t.Fatal("expected DevvmAllower.Allow to reject leading '-' target")
	}
	if called {
		t.Fatal("DevvmAllower.Allow invoked runner for leading '-' target")
	}

	called = false
	mgr := NewDevvmRuleManager(func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		called = true
		return nil, nil
	})
	if err := mgr.RemoveAllowedRule(context.Background(), "/work/vm", "-rf"); err == nil {
		t.Fatal("expected DevvmRuleManager.RemoveAllowedRule to reject leading '-' target")
	}
	if called {
		t.Fatal("DevvmRuleManager.RemoveAllowedRule invoked runner for leading '-' target")
	}
}

func TestIsPerVMPolicyFileFailsClosedWhenEmpty(t *testing.T) {
	vm := VMInfo{Name: "vm1"}
	if isPerVMPolicyFile("/home/user/.local/share/devvm/vms/abc/policy", vm) {
		t.Fatal("expected isPerVMPolicyFile to return false when StateDir and LogPath are empty")
	}
	if isPerVMPolicyFile("", VMInfo{StateDir: "/home/user/.local/share/devvm/vms/abc"}) {
		t.Fatal("expected isPerVMPolicyFile to return false for empty filePath")
	}
}

func TestDefaultDirCommandRunnerStdoutOnlyAndStderrError(t *testing.T) {
	dir := t.TempDir()
	out, err := defaultDirCommandRunner(context.Background(), dir, "sh", "-c", "printf 'stderr noise\\n' >&2; printf '{\"ok\":true}\\n'")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "{\"ok\":true}\n" {
		t.Fatalf("expected stdout only, got %q", string(out))
	}

	_, err = defaultDirCommandRunner(context.Background(), dir, "sh", "-c", "printf 'bad flag\\n' >&2; exit 2")
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(err.Error(), "bad flag") {
		t.Fatalf("expected stderr in error, got %v", err)
	}
}

func TestRefreshAllowedRulesSkipsUnchangedSnapshot(t *testing.T) {
	var out bytes.Buffer
	vm := VMInfo{Name: "vm1", DisplayName: "vm1", Net: "allowlist", Folder: "/work/vm1"}
	mgr := &stubAllowedRuleManager{
		rulesByVM: map[string][]string{"vm1": {"api.github.com"}},
	}
	eng := NewEngine(&stubDiscoverer{vms: []VMInfo{vm}}, &stubNotifier{}, &out, WithAllowedRuleManager(mgr))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	if err := eng.RefreshAllowedRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("expected snapshot on first RefreshAllowedRules when rules changed")
	}

	out.Reset()
	if err := eng.RefreshAllowedRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no snapshot when allowed rules unchanged, got %s", out.String())
	}
}

func TestEngineProcessPathActiveAndUnknown(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "logs", "network.jsonl")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	notifier := &stubNotifier{}
	vm := VMInfo{Name: "vm1", DisplayName: "vm1", Net: "allowlist", LogPath: logPath}
	eng := NewEngine(&stubDiscoverer{vms: []VMInfo{vm}}, notifier, &out)
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	// Unknown path should be a no-op.
	eng.ProcessPath(context.Background(), filepath.Join(tmp, "other.jsonl"))
	if eng.PendingCount() != 0 || out.Len() != 0 {
		t.Fatalf("expected unknown path to be ignored, pending=%d out=%q", eng.PendingCount(), out.String())
	}

	// Active watched VM receiving a blocked line.
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"time":"2026-01-01T00:00:00Z","vm":"vm1","event":"blocked","host":"api.example.com","port":443}` + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	eng.ProcessPath(context.Background(), logPath)
	if eng.PendingCount() != 1 {
		t.Fatalf("expected PendingCount=1, got %d", eng.PendingCount())
	}
	if len(notifier.calls) != 1 || notifier.calls[0].req.Target != "api.example.com" {
		t.Fatalf("unexpected notifier calls: %+v", notifier.calls)
	}
	if out.Len() == 0 {
		t.Fatal("expected snapshot emission after ProcessPath")
	}
}

func TestCollectAllowedRulesPreservesPriorOnFailure(t *testing.T) {
	vm := VMInfo{Name: "vm1", DisplayName: "vm1", Net: "allowlist", Folder: "/work/vm1"}
	mgr := &stubAllowedRuleManager{
		rulesByVM: map[string][]string{"vm1": {"api.github.com"}},
	}
	eng := NewEngine(&stubDiscoverer{vms: []VMInfo{vm}}, &stubNotifier{}, &bytes.Buffer{}, WithAllowedRuleManager(mgr))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.RefreshAllowedRules(context.Background()); err != nil {
		t.Fatal(err)
	}

	mgr.listErrByVM = map[string]error{"vm1": errors.New("devvm failed")}
	err := eng.RefreshAllowedRules(context.Background())
	if err == nil {
		t.Fatal("expected error when ListAllowedRules fails")
	}

	eng.mu.Lock()
	got := append([]AllowedRule(nil), eng.allowedRules...)
	eng.mu.Unlock()
	if len(got) != 1 || got[0].Target != "api.github.com" {
		t.Fatalf("expected prior rule to be preserved, got %+v", got)
	}
}

func TestHandleCommandLineEdgeCases(t *testing.T) {
	var out bytes.Buffer
	vm := VMInfo{Name: "vm1", DisplayName: "vm1", Net: "allowlist", LogPath: "/tmp/nonexistent/network.jsonl"}
	eng := NewEngine(&stubDiscoverer{vms: []VMInfo{vm}}, &stubNotifier{}, &out)
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	out.Reset()

	eng.HandleCommandLine(context.Background(), "")
	eng.HandleCommandLine(context.Background(), "   ")
	eng.HandleCommandLine(context.Background(), "{not-json")
	eng.HandleCommandLine(context.Background(), `{"cmd":"no_such_cmd"}`)
	if out.Len() != 0 {
		t.Fatalf("expected no snapshot for blank/invalid/unknown commands, got %q", out.String())
	}

	eng.HandleCommandLine(context.Background(), `{"cmd":"setVmIgnored","vm":"vm1","ignored":true}`)
	var snap Snapshot
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if !slices.Equal(snap.IgnoredVMs, []string{"vm1"}) {
		t.Fatalf("expected IgnoredVMs=[vm1], got %v", snap.IgnoredVMs)
	}
}

func TestLogTailerEdgeCases(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	tailer := NewLogTailer()

	// Attach before file exists.
	if err := tailer.Attach(logPath); err != nil {
		t.Fatal(err)
	}
	if lines := tailer.ReadNewLines(logPath); len(lines) != 0 {
		t.Fatalf("expected no lines before file creation, got %v", lines)
	}

	// Partial line across reads + \r\n trimming.
	if err := os.WriteFile(logPath, []byte(`{"event":"blocked",`), 0o600); err != nil {
		t.Fatal(err)
	}
	if lines := tailer.ReadNewLines(logPath); len(lines) != 0 {
		t.Fatalf("expected no complete lines yet, got %v", lines)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\"host\":\"a.com\"}\r\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	lines := tailer.ReadNewLines(logPath)
	want := []string{`{"event":"blocked","host":"a.com"}`}
	if !slices.Equal(lines, want) {
		t.Fatalf("ReadNewLines() = %v, want %v", lines, want)
	}

	// Oversized partial line without newline is bounded/discarded.
	oversized := bytes.Repeat([]byte("a"), maxPartialLineBytes+100)
	if err := os.WriteFile(logPath, oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	if lines := tailer.ReadNewLines(logPath); len(lines) != 0 {
		t.Fatalf("expected no lines for oversized partial, got %v", lines)
	}
	if len(tailer.files[logPath].partial) > maxPartialLineBytes {
		t.Fatalf("partial buffer exceeded bound: %d", len(tailer.files[logPath].partial))
	}

	// Detach stops tracking.
	tailer.Detach(logPath)
	if lines := tailer.ReadNewLines(logPath); lines != nil {
		t.Fatalf("expected nil after Detach, got %v", lines)
	}
}

func TestDevvmDiscovererErrorsAndCorruptVMJSON(t *testing.T) {
	tmp := t.TempDir()
	vmsDir := filepath.Join(tmp, "vms")
	badVMDir := filepath.Join(vmsDir, "badhash")
	if err := os.MkdirAll(badVMDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badVMDir, "vm.json"), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Runner error path.
	discErr := NewDevvmDiscoverer(vmsDir, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, errors.New("boom")
	})
	if _, err := discErr.Discover(context.Background()); err == nil {
		t.Fatal("expected error from Discover when runner fails")
	}

	// Invalid JSON from devvm ls.
	discBadJSON := NewDevvmDiscoverer(vmsDir, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("{bad"), nil
	})
	if _, err := discBadJSON.Discover(context.Background()); err == nil {
		t.Fatal("expected error from Discover on invalid JSON")
	}

	// Corrupt vm.json falls back cleanly and neutralizes item.Name.
	disc := NewDevvmDiscoverer(vmsDir, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte(`{"version":1,"vms":[{"name":"<b>vm1</b>","net":"allowlist","folder":"/work/proj","status":"Running"}]}`), nil
	})
	vms, err := disc.Discover(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(vms) != 1 {
		t.Fatalf("expected 1 VM, got %d", len(vms))
	}
	if strings.ContainsAny(vms[0].Name, "<>") {
		t.Fatalf("expected neutralized Name, got %q", vms[0].Name)
	}
	if vms[0].DisplayName != "proj" {
		t.Fatalf("expected fallback DisplayName 'proj', got %q", vms[0].DisplayName)
	}
}

func TestOmarchyNotifierEdgeCases(t *testing.T) {
	// Failure returns existing NotifyID and error.
	nFail := NewOmarchyNotifier(func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, errors.New("send failed")
	})
	id, err := nFail.Send(context.Background(), PendingRequest{NotifyID: 7, HitCount: 1})
	if err == nil || id != 7 {
		t.Fatalf("expected (7, err), got (%d, %v)", id, err)
	}

	// Non-numeric stdout falls back to req.NotifyID; HitCount > 1 pluralizes "hits".
	var captured []string
	nPlural := NewOmarchyNotifier(func(ctx context.Context, name string, args ...string) ([]byte, error) {
		captured = append([]string(nil), args...)
		return []byte("not-a-number\n"), nil
	})
	id, err = nPlural.Send(context.Background(), PendingRequest{
		VMName:        "vm1",
		VMDisplayName: "vm1",
		Target:        "api.github.com",
		HitCount:      3,
		LastSeen:      "2026-01-01T00:00:00Z",
		NotifyID:      9,
	})
	if err != nil || id != 9 {
		t.Fatalf("expected (9, nil), got (%d, %v)", id, err)
	}
	joined := strings.Join(captured, " ")
	if !strings.Contains(joined, "Blocked 3 hits") {
		t.Fatalf("expected pluralized 'Blocked 3 hits' in args, got %v", captured)
	}
}

func TestStateStoreLoadAndNormalizeFallbacks(t *testing.T) {
	tmp := t.TempDir()
	missing := NewFileStateStore(filepath.Join(tmp, "missing.json"))
	st, err := missing.Load()
	if err != nil || st.Version != 1 {
		t.Fatalf("missing Load() = (%+v, %v), want Version=1", st, err)
	}

	corruptPath := filepath.Join(tmp, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStateStore(corruptPath).Load(); err == nil {
		t.Fatal("expected error loading corrupt state file")
	}

	zeroVerPath := filepath.Join(tmp, "zero.json")
	if err := os.WriteFile(zeroVerPath, []byte(`{"version":0,"ignoredVms":["vm1"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err = NewFileStateStore(zeroVerPath).Load()
	if err != nil || st.Version != 1 || !slices.Equal(st.IgnoredVMs, []string{"vm1"}) {
		t.Fatalf("zero version Load() = (%+v, %v)", st, err)
	}

	longInput := strings.Repeat("x", maxDisplayLen+50) + "\x00\x1b"
	got := NeutralizeMarkup(longInput)
	if len([]rune(got)) != maxDisplayLen {
		t.Fatalf("expected NeutralizeMarkup truncation to %d runes, got %d", maxDisplayLen, len([]rune(got)))
	}

	if got := ResolveDisplayName("", "/work/my-proj", "vm-raw"); got != "my-proj" {
		t.Fatalf("ResolveDisplayName folder fallback = %q, want my-proj", got)
	}
	if got := ResolveDisplayName("", "", "vm-raw"); got != "vm-raw" {
		t.Fatalf("ResolveDisplayName name fallback = %q, want vm-raw", got)
	}
	if got := ResolveDisplayName("", "/", "vm-raw"); got != "vm-raw" {
		t.Fatalf("ResolveDisplayName root folder fallback = %q, want vm-raw", got)
	}
}

func TestEngineDoesNotHoldLockAcrossNotifierSend(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var eng *Engine
	notifier := &callbackNotifier{
		send: func(ctx context.Context, req PendingRequest) (uint32, error) {
			// Calling Mute acquires e.mu; this would deadlock if e.mu were held across Send.
			eng.Mute(req.VMName, req.Target)
			return 99, nil
		},
	}
	vm := VMInfo{Name: "vm1", DisplayName: "vm1", Net: "allowlist", LogPath: logPath}
	eng = NewEngine(&stubDiscoverer{vms: []VMInfo{vm}}, notifier, &bytes.Buffer{})
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"time":"2026-01-01T00:00:00Z","vm":"vm1","event":"blocked","host":"api.example.com","port":443}` + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	eng.PollOnce(context.Background())
	if eng.PendingCount() != 0 {
		t.Fatalf("expected PendingCount=0 after concurrent Mute during Send, got %d", eng.PendingCount())
	}
}

type callbackNotifier struct {
	send func(ctx context.Context, req PendingRequest) (uint32, error)
}

func (c *callbackNotifier) Send(ctx context.Context, req PendingRequest) (uint32, error) {
	return c.send(ctx, req)
}

func (c *callbackNotifier) SendError(ctx context.Context, title, body string) error {
	return nil
}

func TestMarkupNeutralizationInAllowedRulesAndMute(t *testing.T) {
	raw := []byte(`{
		"version": 1,
		"allowlist": [{
			"file": "/home/user/.local/share/devvm/vms/abc/policy",
			"rules": ["<b>evil.example.com</b>"]
		}]
	}`)
	vm := VMInfo{StateDir: "/home/user/.local/share/devvm/vms/abc"}
	rules, err := ParseAllowedRules(raw, vm)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || strings.ContainsAny(rules[0], "<>") {
		t.Fatalf("expected neutralized rule, got %v", rules)
	}

	var out bytes.Buffer
	eng := NewEngine(&stubDiscoverer{}, &stubNotifier{}, &out)
	eng.Mute("<b>vm1</b>", "<script>bad.com</script>")
	var snap Snapshot
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Muted) != 1 || strings.ContainsAny(snap.Muted[0].VMName+snap.Muted[0].Target, "<>") {
		t.Fatalf("expected neutralized Muted entry, got %+v", snap.Muted)
	}
}

func TestLogTailerCapsReadAtMaxTailChunkBytes(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	tailer := NewLogTailer()
	if err := tailer.Attach(logPath); err != nil {
		t.Fatal(err)
	}

	line := strings.Repeat("a", 1023) + "\n"
	totalLines := (maxTailChunkBytes / len(line)) + 200
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	for range totalLines {
		if _, err := f.WriteString(line); err != nil {
			f.Close()
			t.Fatal(err)
		}
	}
	f.Close()

	first := tailer.ReadNewLines(logPath)
	if len(first) == 0 || len(first) >= totalLines {
		t.Fatalf("expected first ReadNewLines to cap at 1 MiB chunk (< %d lines), got %d", totalLines, len(first))
	}
	second := tailer.ReadNewLines(logPath)
	if len(first)+len(second) != totalLines {
		t.Fatalf("expected total %d lines across two reads, got %d + %d", totalLines, len(first), len(second))
	}
}

type stubRuleManager struct {
	removeErr error
	listFn    func(vm VMInfo) ([]string, error)
}

func (s *stubRuleManager) ListAllowedRules(ctx context.Context, vm VMInfo) ([]string, error) {
	return s.listFn(vm)
}

func (s *stubRuleManager) RemoveAllowedRule(ctx context.Context, vmDir string, target string) error {
	return s.removeErr
}

func TestRemoveAllowedRuleSucceedsEvenIfUnrelatedVMListFails(t *testing.T) {
	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "vm1", Net: "allowlist", Folder: "/tmp/vm1"},
			{Name: "vm2", DisplayName: "vm2", Net: "allowlist", Folder: "/tmp/vm2"},
		},
	}
	rm := &stubRuleManager{
		listFn: func(vm VMInfo) ([]string, error) {
			if vm.Name == "vm2" {
				return nil, errors.New("vm2 offline")
			}
			return nil, nil
		},
	}
	var out bytes.Buffer
	eng := NewEngine(disc, &stubNotifier{}, &out, WithAllowedRuleManager(rm))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.RemoveAllowedRule(context.Background(), "vm1", "api.example.com"); err != nil {
		t.Fatalf("expected RemoveAllowedRule to succeed despite unrelated ListAllowedRules error, got %v", err)
	}
}
