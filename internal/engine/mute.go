package engine

import "strings"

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

	key := vmName + "\x00" + target
	if _, exists := e.muted[key]; !exists {
		return
	}
	delete(e.muted, key)
	e.persistLocked()
	e.emitSnapshotLocked()
}
