package engine

import (
	"strings"
	"time"
)

// Mute adds (vmName, target) to the plugin-local mute list and clears any matching PendingRequest.
func (e *Engine) Mute(vmName, target string) {
	vmName = NeutralizeMarkup(vmName)
	target = NeutralizeMarkup(target)
	if vmName == "" || target == "" {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	key := targetKey(vmName, target)
	displayName := vmName
	if req, ok := e.pending[key]; ok && req.VMDisplayName != "" {
		displayName = req.VMDisplayName
	} else {
		for _, vm := range e.vms {
			if vm.Name == vmName && vm.DisplayName != "" {
				displayName = vm.DisplayName
				break
			}
		}
	}

	e.muted[key] = MutedEntry{
		Key:           key,
		VMName:        vmName,
		VMDisplayName: displayName,
		Target:        target,
		MutedAt:       e.now().UTC().Format(time.RFC3339),
	}
	delete(e.pending, key)
	e.persistLocked()
	e.emitSnapshotLocked()
}

// Unmute removes (vmName, target) from the plugin-local mute list without
// modifying devvm policy files, persists state, and emits an updated snapshot.
func (e *Engine) Unmute(vmName, target string) {
	vmName = strings.TrimSpace(vmName)
	target = strings.TrimSpace(target)
	if vmName == "" || target == "" {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	key := targetKey(vmName, target)
	if _, exists := e.muted[key]; !exists {
		return
	}
	delete(e.muted, key)
	e.persistLocked()
	e.emitSnapshotLocked()
}
