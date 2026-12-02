package automation

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const maxCheckpointEventIDs = 2048

// Checkpoint persists dedupe state, pause state, and last trigger timestamps
// across daemon restarts.
type Checkpoint struct {
	Paused            bool                 `json:"paused"`
	LastRevision      uint64               `json:"last_revision"`
	ProcessedEventIDs []string             `json:"processed_event_ids,omitempty"`
	LastFiredByRule   map[string]time.Time `json:"last_fired_by_rule,omitempty"`
}

// CheckpointStore atomically persists Checkpoint in the daemon state dir.
type CheckpointStore struct {
	path string
}

// NewCheckpointStore creates a CheckpointStore under stateDir.
func NewCheckpointStore(stateDir string) *CheckpointStore {
	if stateDir == "" {
		return &CheckpointStore{}
	}
	return &CheckpointStore{path: filepath.Join(stateDir, "automation_checkpoint.json")}
}

// Load reads the checkpoint from disk, returning an empty Checkpoint when absent.
func (s *CheckpointStore) Load() (Checkpoint, error) {
	if s == nil || s.path == "" {
		return Checkpoint{LastFiredByRule: map[string]time.Time{}}, nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Checkpoint{LastFiredByRule: map[string]time.Time{}}, nil
		}
		return Checkpoint{}, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return Checkpoint{}, err
	}
	if cp.LastFiredByRule == nil {
		cp.LastFiredByRule = map[string]time.Time{}
	}
	return cp, nil
}

// Save atomically writes the checkpoint to disk.
func (s *CheckpointStore) Save(cp Checkpoint) error {
	if s == nil || s.path == "" {
		return nil
	}
	if len(cp.ProcessedEventIDs) > maxCheckpointEventIDs {
		cp.ProcessedEventIDs = cp.ProcessedEventIDs[len(cp.ProcessedEventIDs)-maxCheckpointEventIDs:]
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
