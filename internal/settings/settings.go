// Package settings persists user preferences.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const file = "settings.json"

// Favorite is a bookmarked phone folder.
type Favorite struct {
	Dev     string `json:"dev"`
	Storage uint32 `json:"storage"`
	Path    string `json:"path"`
	Name    string `json:"name"`
}

// Settings are the user's preferences.
type Settings struct {
	Theme           string     `json:"theme"` // system | light | dark
	DownloadDir     string     `json:"downloadDir"`
	Conflict        string     `json:"conflict"` // keepBoth | replace | skip
	MaxActive       int        `json:"maxActive"`
	ChunkMiB        int        `json:"chunkMiB"`
	ReleaseClaimers bool       `json:"releaseClaimers"`
	Notify          bool       `json:"notify"`
	ShowHidden      bool       `json:"showHidden"`
	View            string     `json:"view"` // list | grid
	Favorites       []Favorite `json:"favorites"`
}

// Defaults returns the default settings for a home directory.
func Defaults(home string) Settings {
	return Settings{Theme: "system", DownloadDir: filepath.Join(home, "Downloads", "TriDroid"), Conflict: "keepBoth",
		MaxActive: 3, ChunkMiB: 32, ReleaseClaimers: true, Notify: true, View: "list", Favorites: []Favorite{}}
}

// Clamped returns s with out-of-range values corrected.
func (s Settings) Clamped() Settings {
	s.MaxActive = max(1, min(8, s.MaxActive))
	s.ChunkMiB = max(4, min(128, s.ChunkMiB))
	switch s.Theme {
	case "system", "light", "dark":
	default:
		s.Theme = "system"
	}
	switch s.Conflict {
	case "keepBoth", "replace", "skip":
	default:
		s.Conflict = "keepBoth"
	}
	if s.View != "grid" {
		s.View = "list"
	}
	if s.Favorites == nil {
		s.Favorites = []Favorite{}
	}
	return s
}

// Load reads settings from dir, filling missing fields with defaults.
func Load(dir, home string) (Settings, error) {
	s := Defaults(home)
	b, err := os.ReadFile(filepath.Join(dir, file))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return Defaults(home), nil // a corrupt file falls back to defaults
	}
	if s.DownloadDir == "" {
		s.DownloadDir = Defaults(home).DownloadDir
	}
	return s.Clamped(), nil
}

// Save writes settings atomically.
func Save(dir string, s Settings) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.Clamped(), "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, file+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, file))
}
