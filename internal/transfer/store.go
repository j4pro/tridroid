package transfer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	queueFile   = "queue.json"
	historyFile = "history.json"
	maxHistory  = 500
)

type queueDoc struct {
	Version int   `json:"version"`
	Jobs    []Job `json:"jobs"`
}

// writeJSON writes v to path atomically (temp file + rename).
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func loadState(dir string) ([]Job, []Snapshot, error) {
	var q queueDoc
	if err := readJSON(filepath.Join(dir, queueFile), &q); err != nil {
		return nil, nil, err
	}
	var h []Snapshot
	if err := readJSON(filepath.Join(dir, historyFile), &h); err != nil {
		return nil, nil, err
	}
	return q.Jobs, h, nil
}

func mkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }
