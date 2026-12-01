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

type stubAllowedRuleManager struct {
	rulesByVM   map[string][]string
	listErrByVM map[string]error
	removeErr   error
	listCalls   []VMInfo
	removeCalls []struct {
		dir    string
		target string
	}
}

func (s *stubAllowedRuleManager) ListAllowedRules(ctx context.Context, vm VMInfo) ([]string, error) {
	s.listCalls = append(s.listCalls, vm)
	if s.listErrByVM != nil {
		if err := s.listErrByVM[vm.Name]; err != nil {
			return nil, err
		}
	}
	if s.rulesByVM == nil {
		return nil, nil
	}
	return append([]string(nil), s.rulesByVM[vm.Name]...), nil
}

func (s *stubAllowedRuleManager) RemoveAllowedRule(ctx context.Context, vmDir string, target string) error {
	s.removeCalls = append(s.removeCalls, struct {
		dir    string
		target string
	}{dir: vmDir, target: target})
	if s.removeErr != nil {
		return s.removeErr
	}
	return nil
}

func TestParseAllowedRulesFiltersToPerVMPolicyOnly(t *testing.T) {
	raw := []byte(`{
		"version": 1,
		"policy": "allowlist",
		"allowlist": [
			{
				"builtin": "package-registries",
				"rules": ["registry.npmjs.org", "pypi.org"]
			},
			{
				"file": "/home/user/.config/devvm/layers/agents.policy",
				"rules": ["api.anthropic.com", "api.openai.com"]
			},
			{
				"file": "/home/user/.local/share/devvm/vms/otherhash/policy",
				"rules": ["wrong-vm.example.com"]
			},
			{
				"file": "/home/user/.local/share/devvm/vms/abc123/policy",
				"rules": ["api.github.com", "example.org:8443", "api.github.com", ""]
			}
		]
	}`)

	vm := VMInfo{
		Name:        "vm-alpha",
		DisplayName: "alpha",
		Folder:      "/work/alpha",
		StateDir:    "/home/user/.local/share/devvm/vms/abc123",
		LogPath:     "/home/user/.local/share/devvm/vms/abc123/logs/network.jsonl",
	}

	rules, err := ParseAllowedRules(raw, vm)
	if err != nil {
		t.Fatalf("ParseAllowedRules failed: %v", err)
	}

	want := []string{"api.github.com", "example.org:8443"}
	if !slices.Equal(rules, want) {
		t.Fatalf("ParseAllowedRules() = %v, want %v", rules, want)
	}
}

func TestDevvmRuleManagerListAndRemoveCommandArgs(t *testing.T) {
	type call struct {
		dir  string
		name string
		args []string
	}
	var calls []call

	mgr := NewDevvmRuleManager(func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
		calls = append(calls, call{dir: dir, name: name, args: append([]string(nil), args...)})
		if len(args) >= 2 && args[1] == "--json" {
			return []byte(`{
				"version": 1,
				"policy": "allowlist",
				"allowlist": [
					{"builtin": "defaults", "rules": ["github.com"]},
					{"file": "/home/user/.local/share/devvm/vms/vmhash1/policy", "rules": ["custom.example.com"]}
				]
			}`), nil
		}
		return nil, nil
	})

	vm := VMInfo{
		Name:     "vm1",
		Folder:   "/work/project-a",
		StateDir: "/home/user/.local/share/devvm/vms/vmhash1",
	}

	rules, err := mgr.ListAllowedRules(context.Background(), vm)
	if err != nil {
		t.Fatalf("ListAllowedRules failed: %v", err)
	}
	if !slices.Equal(rules, []string{"custom.example.com"}) {
		t.Fatalf("ListAllowedRules() = %v, want [custom.example.com]", rules)
	}

	if err := mgr.RemoveAllowedRule(context.Background(), "/work/project-a", "custom.example.com"); err != nil {
		t.Fatalf("RemoveAllowedRule failed: %v", err)
	}

	if len(calls) != 2 {
		t.Fatalf("expected 2 CLI calls, got %d", len(calls))
	}

	if calls[0].dir != "/work/project-a" || calls[0].name != "devvm" || !slices.Equal(calls[0].args, []string{"network", "--json", "--no-input"}) {
		t.Fatalf("unexpected list call: %+v", calls[0])
	}
	if calls[1].dir != "/work/project-a" || calls[1].name != "devvm" || !slices.Equal(calls[1].args, []string{"network", "rm", "custom.example.com", "--no-input"}) {
		t.Fatalf("unexpected remove call: %+v", calls[1])
	}
	if slices.Contains(calls[1].args, "-g") {
		t.Fatalf("remove call must never pass -g: %v", calls[1].args)
	}
}

func TestEngineRefreshAllowedRulesAndAutoRefreshAfterAllow(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "alpha", Net: "allowlist", Folder: "/work/alpha", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	allower := &stubAllower{}
	mgr := &stubAllowedRuleManager{
		rulesByVM: map[string][]string{
			"vm1": {"existing.example.com"},
		},
	}
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out, WithAllower(allower), WithAllowedRuleManager(mgr))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Explicit refresh_allowed command populates allowedRules in snapshot.
	eng.HandleCommandLine(context.Background(), `{"cmd":"refresh_allowed"}`)

	snap := lastSnapshot(t, &out)
	if len(snap.AllowedRules) != 1 || snap.AllowedRules[0].VMName != "vm1" || snap.AllowedRules[0].VMDisplayName != "alpha" || snap.AllowedRules[0].Target != "existing.example.com" {
		t.Fatalf("unexpected allowedRules after refresh_allowed: %+v", snap.AllowedRules)
	}

	// Simulate Allow adding a new rule and verify snapshot auto-refreshes allowedRules.
	mgr.rulesByVM["vm1"] = []string{"existing.example.com", "new.example.com"}
	eng.HandleCommandLine(context.Background(), `{"cmd":"allow","vm":"vm1","target":"new.example.com"}`)

	snap = lastSnapshot(t, &out)
	if len(snap.AllowedRules) != 2 {
		t.Fatalf("expected 2 allowedRules after allow, got %+v", snap.AllowedRules)
	}
	if snap.AllowedRules[1].Target != "new.example.com" {
		t.Fatalf("expected new.example.com in allowedRules, got %+v", snap.AllowedRules)
	}
}

func TestEngineRemoveAllowedRuleSuccessAndFailure(t *testing.T) {
	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "network.jsonl")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	disc := &stubDiscoverer{
		vms: []VMInfo{
			{Name: "vm1", DisplayName: "alpha", Net: "allowlist", Folder: "/work/alpha", LogPath: logPath},
		},
	}
	notifier := &recordingNotifier{}
	mgr := &stubAllowedRuleManager{
		rulesByVM: map[string][]string{
			"vm1": {"keep.example.com", "drop.example.com"},
		},
	}
	var out bytes.Buffer

	eng := NewEngine(disc, notifier, &out, WithAllowedRuleManager(mgr))
	if err := eng.ReconcileVMs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.RefreshAllowedRules(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Failure: rule must stay in snapshot and error notification must be sent.
	mgr.removeErr = errors.New("exit status 1")
	eng.HandleCommandLine(context.Background(), `{"cmd":"remove_allowed","vm":"vm1","target":"drop.example.com"}`)

	if len(notifier.errors) != 1 {
		t.Fatalf("expected 1 error notification on remove failure, got %d", len(notifier.errors))
	}
	snap := lastSnapshot(t, &out)
	if len(snap.AllowedRules) != 2 {
		t.Fatalf("expected rule to remain visible on remove failure, got %+v", snap.AllowedRules)
	}

	// Success: rule is removed from devvm and snapshot refreshes.
	mgr.removeErr = nil
	mgr.rulesByVM["vm1"] = []string{"keep.example.com"}
	eng.HandleCommandLine(context.Background(), `{"cmd":"remove_allowed","vm":"vm1","target":"drop.example.com"}`)

	if len(mgr.removeCalls) != 2 {
		t.Fatalf("expected 2 remove calls, got %d", len(mgr.removeCalls))
	}
	if mgr.removeCalls[1].dir != "/work/alpha" || mgr.removeCalls[1].target != "drop.example.com" {
		t.Fatalf("unexpected remove call: %+v", mgr.removeCalls[1])
	}
	snap = lastSnapshot(t, &out)
	if len(snap.AllowedRules) != 1 || snap.AllowedRules[0].Target != "keep.example.com" {
		t.Fatalf("expected only keep.example.com after remove success, got %+v", snap.AllowedRules)
	}
}

func lastSnapshot(t *testing.T, buf *bytes.Buffer) Snapshot {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 || lines[len(lines)-1] == "" {
		t.Fatalf("expected at least one snapshot line")
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &snap); err != nil {
		t.Fatalf("invalid snapshot JSON: %v", err)
	}
	return snap
}
