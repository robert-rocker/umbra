package stages

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

const stateVersion = 1

// state is the state file: each stage's status in the last run.
type state struct {
	Version int                                   `json:"version"`
	Key     string                                `json:"key,omitempty"`
	Stages  map[umbra.StageName]umbra.StageStatus `json:"stages"`
}

func newState() state {
	return state{Version: stateVersion, Stages: map[umbra.StageName]umbra.StageStatus{}}
}

// readState reads the state file; a missing file is an empty state.
func readState(path string) (state, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newState(), nil
	}
	if err != nil {
		return state{}, fmt.Errorf("read setup state %s: %w", path, err)
	}
	st := newState()
	if err := json.Unmarshal(raw, &st); err != nil {
		return state{}, fmt.Errorf("read setup state %s: %w (delete it to start over)", path, err)
	}
	if st.Version != stateVersion {
		return state{}, fmt.Errorf("setup state %s has version %d, want %d (delete it to start over)", path, st.Version, stateVersion)
	}
	if st.Stages == nil {
		st.Stages = map[umbra.StageName]umbra.StageStatus{}
	}
	return st, nil
}

// writeState writes the state file atomically: a temp file, then a rename.
func writeState(path string, st state) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create setup state dir: %w", err)
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal setup state: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write setup state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit setup state: %w", err)
	}
	return nil
}
