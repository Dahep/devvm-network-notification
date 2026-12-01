package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultStatePath returns $XDG_STATE_HOME/devvm-network-notification/state.json
// or ~/.local/state/devvm-network-notification/state.json as fallback.
func DefaultStatePath() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "devvm-network-notification", "state.json"), nil
}

// FileStateStore persists plugin state atomically to a JSON file on disk.
type FileStateStore struct {
	path string
}

// NewFileStateStore constructs a FileStateStore at path.
func NewFileStateStore(path string) *FileStateStore {
	return &FileStateStore{path: path}
}

// Load reads persisted state from disk, returning an empty state if the file does not exist.
func (s *FileStateStore) Load() (PersistedState, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return PersistedState{Version: 1}, nil
		}
		return PersistedState{}, fmt.Errorf("read state %s: %w", s.path, err)
	}
	var st PersistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return PersistedState{}, fmt.Errorf("parse state %s: %w", s.path, err)
	}
	if st.Version == 0 {
		st.Version = 1
	}
	return st, nil
}

// Save writes state atomically via a temporary file in the same directory and rename.
func (s *FileStateStore) Save(state PersistedState) error {
	state.Version = 1
	if state.PendingRequests == nil {
		state.PendingRequests = []PendingRequest{}
	}
	if state.Muted == nil {
		state.Muted = []MutedEntry{}
	}
	if state.IgnoredVMs == nil {
		state.IgnoredVMs = []string{}
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "state-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename state file: %w", err)
	}
	return nil
}
